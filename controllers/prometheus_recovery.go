package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/astaxie/beego/logs"
)

var prometheusRecoveryClient = &http.Client{
	Timeout: 3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// enrichPrometheusRecoveries adds template data to resolved alerts with a recovery_query.
func enrichPrometheusRecoveries(ctx context.Context, payload map[string]interface{}, baseURL, logsign string) {
	if baseURL == "" {
		return
	}

	alerts, _ := payload["alerts"].([]interface{})
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for _, raw := range alerts {
		alert, _ := raw.(map[string]interface{})
		status, _ := alert["status"].(string)
		annotations, _ := alert["annotations"].(map[string]interface{})
		query, _ := annotations["recovery_query"].(string)
		if status != "resolved" || strings.TrimSpace(query) == "" {
			continue
		}

		details := map[string]string{"status": "unavailable"}
		alert["recovery"] = details

		endsAt, _ := alert["endsAt"].(string)
		value, err := queryPrometheusRecovery(ctx, baseURL, query, endsAt)
		if err != nil {
			logs.Warn(logsign, "[recovery] unable to read recovery value:", err)
		} else {
			details["status"] = "ok"
			details["value"] = value
		}

		startsAt, _ := alert["startsAt"].(string)
		triggerValue, err := queryPrometheusRecovery(ctx, baseURL, query, startsAt)
		if err != nil {
			logs.Warn(logsign, "[recovery] unable to read trigger value:", err)
		} else {
			details["triggerValue"] = triggerValue
		}
	}
}

func queryPrometheusRecovery(ctx context.Context, baseURL, query, timestamp string) (string, error) {
	evaluationTime, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil || evaluationTime.IsZero() {
		return "", errors.New("invalid alert timestamp")
	}
	endpoint, err := url.Parse(baseURL)
	if err != nil || endpoint.Hostname() == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return "", errors.New("invalid prometheus_recovery_url")
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/api/v1/query"
	endpoint.RawQuery = url.Values{
		"query": {query},
		"time":  {evaluationTime.UTC().Format(time.RFC3339Nano)},
	}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", errors.New("unable to create Prometheus query request")
	}
	response, err := prometheusRecoveryClient.Do(request)
	if err != nil {
		return "", errors.New("Prometheus query request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", errors.New("Prometheus query returned HTTP " + strconv.Itoa(response.StatusCode))
	}

	var result struct {
		Status string `json:"status"`
		Data   struct {
			Type   string          `json:"resultType"`
			Result json.RawMessage `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil || result.Status != "success" {
		return "", errors.New("invalid or unsuccessful Prometheus query response")
	}

	sample := result.Data.Result
	switch result.Data.Type {
	case "vector":
		var series []struct {
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(sample, &series); err != nil || len(series) != 1 {
			return "", errors.New("recovery query must return exactly one series")
		}
		sample = series[0].Value
	case "scalar":
	default:
		return "", errors.New("recovery query must return a scalar or instant vector")
	}

	var pair []json.RawMessage
	var value string
	if err := json.Unmarshal(sample, &pair); err != nil || len(pair) != 2 || json.Unmarshal(pair[1], &value) != nil {
		return "", errors.New("recovery query did not return a numeric sample")
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return "", errors.New("recovery query did not return a finite value")
	}
	return strconv.FormatFloat(number, 'g', -1, 64), nil
}
