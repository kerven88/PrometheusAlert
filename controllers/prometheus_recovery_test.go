package controllers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPrometheusRecoveryTelegram(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		at := r.URL.Query().Get("time")
		if r.URL.Path != "/prometheus/api/v1/query" || (at != "2026-12-16T06:10:41.322Z" && at != "2026-12-16T06:09:41.322Z") {
			t.Errorf("unexpected query request: %s", r.URL)
		}
		switch r.URL.Query().Get("query") {
		case `memory_usage{instance="node:9100"}`:
			value := "81.58"
			if at == "2026-12-16T06:09:41.322Z" {
				value = "87"
			}
			fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[1797401441.322,%q]}]}}`, value)
		case "missing at recovery":
			if at == "2026-12-16T06:10:41.322Z" {
				fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
			} else {
				fmt.Fprint(w, `{"status":"success","data":{"resultType":"scalar","result":[1797401381.322,"87"]}}`)
			}
		case "zero":
			fmt.Fprint(w, `{"status":"success","data":{"resultType":"scalar","result":[1797401441.322,"0"]}}`)
		case "missing":
			fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
		case "multiple":
			fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"1"]},{"value":[0,"2"]}]}}`)
		case "failed":
			http.Error(w, "query failed", http.StatusBadGateway)
		default:
			t.Errorf("unexpected query: %s", r.URL)
		}
	}))
	defer server.Close()

	template, err := os.ReadFile("../example/templates/prometheus-tg.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, status, query, want string
		disabled, queried         bool
	}{
		{"vector", "resolved", `memory_usage{instance="node:9100"}`, "恢复详情:* 内存使用率，触发告警值: 87%，恢复值: 81.58%", false, true},
		{"scalar zero", "resolved", "zero", "触发告警值: 0%，恢复值: 0%", false, true},
		{"empty vector", "resolved", "missing", "恢复值: 不可用", false, true},
		{"ambiguous vector", "resolved", "multiple", "恢复值: 不可用", false, true},
		{"partial result", "resolved", "missing at recovery", "触发告警值: 87%，恢复值: 不可用", false, true},
		{"API failure", "resolved", "failed", "恢复值: 不可用", false, true},
		{"disabled", "resolved", "ignored", "恢复值: 不可用", true, false},
		{"no query", "resolved", "", "告警详情（告警期间）:* old", false, false},
		{"firing", "firing", "ignored", "告警详情:* old", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alert := map[string]interface{}{
				"status":   tc.status,
				"endsAt":   "2026-12-16T14:10:41.322+08:00",
				"startsAt": "2026-12-16T14:09:41.322+08:00",
				"annotations": map[string]interface{}{
					"recovery_query": tc.query, "recovery_name": "内存使用率", "recovery_unit": "%", "description": "old",
				},
			}
			payload := map[string]interface{}{"status": "firing", "alerts": []interface{}{alert}}
			baseURL := server.URL + "/prometheus/"
			if tc.disabled {
				baseURL = ""
			}

			before := atomic.LoadInt32(&requests)
			enrichPrometheusRecoveries(context.Background(), payload, baseURL, "[test]")
			var wantRequests int32
			if tc.queried {
				wantRequests = 2
			}
			if count := atomic.LoadInt32(&requests) - before; count != wantRequests {
				t.Fatalf("queries sent = %d, want %d", count, wantRequests)
			}
			err, rendered := TransformAlertMessage(payload, string(template))
			if err != nil || !strings.Contains(rendered, tc.want) {
				t.Fatalf("rendered = %q, err = %v, want %q", rendered, err, tc.want)
			}
			if tc.status == "resolved" && !strings.Contains(rendered, "*告警详情（告警期间）:* old") {
				t.Fatalf("recovery notification is missing the historical alert description: %q", rendered)
			}
		})
	}
}
