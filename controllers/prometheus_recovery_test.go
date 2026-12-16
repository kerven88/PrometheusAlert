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
		if r.URL.Path != "/prometheus/api/v1/query" || r.URL.Query().Get("time") != "2026-12-16T06:10:41.322Z" {
			t.Errorf("unexpected query request: %s", r.URL)
		}
		switch r.URL.Query().Get("query") {
		case `memory_usage{instance="node:9100"}`:
			fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[1797401441.322,"81.58"]}]}}`)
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
		{"vector", "resolved", `memory_usage{instance="node:9100"}`, "内存使用率 81.58%", false, true},
		{"scalar zero", "resolved", "zero", "内存使用率 0%", false, true},
		{"empty vector", "resolved", "missing", "恢复值:* 不可用", false, true},
		{"ambiguous vector", "resolved", "multiple", "恢复值:* 不可用", false, true},
		{"API failure", "resolved", "failed", "恢复值:* 不可用", false, true},
		{"disabled", "resolved", "ignored", "恢复值:* 不可用", true, false},
		{"no query", "resolved", "", "触发时详情:* old", false, false},
		{"firing", "firing", "ignored", "告警详情:* old", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alert := map[string]interface{}{
				"status": tc.status,
				"endsAt": "2026-12-16T14:10:41.322+08:00",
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
			if queried := atomic.LoadInt32(&requests) > before; queried != tc.queried {
				t.Fatalf("query sent = %t, want %t", queried, tc.queried)
			}
			err, rendered := TransformAlertMessage(payload, string(template))
			if err != nil || !strings.Contains(rendered, tc.want) {
				t.Fatalf("rendered = %q, err = %v, want %q", rendered, err, tc.want)
			}
			if tc.queried && strings.Contains(rendered, "old") {
				t.Fatalf("recovery notification contains firing description: %q", rendered)
			}
		})
	}
}
