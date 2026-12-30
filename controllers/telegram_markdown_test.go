package controllers

import (
	"os"
	"strings"
	"testing"
)

func TestTelegramPrometheusTemplate(t *testing.T) {
	template, err := os.ReadFile("../example/templates/prometheus-tg.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	alert := map[string]interface{}{
		"status":   "firing",
		"startsAt": "2026-12-16T06:09:41.322Z",
		"labels":   map[string]string{"alertname": "RocketMQConsumerRTTooHigh", "severity": "warning", "node": "node_`special"},
		"annotations": map[string]string{
			"summary":     "消息*耗时*过高",
			"description": "Topic TPAY_ORDER_PAYOUT_FLOW_MATCH_TOPIC [details] `literal`",
		},
	}
	for status, heading := range map[string]string{"firing": "触发", "resolved": "恢复"} {
		alert["status"] = status
		payload := map[string]interface{}{"alerts": []interface{}{alert}}
		err, rendered := TransformAlertMessage(payload, string(template))
		if err != nil {
			t.Fatal(err)
		}
		wants := []string{
			"*Prometheus 告警" + heading + "*",
			"*告警名称:* `RocketMQConsumerRTTooHigh`",
			"*告警实例:* `—`",
			"*告警级别:* `warning`",
			"*告警主机:* `node_`\\``special`",
			"*开始时间:* `2026-12-16T06:09:41.322Z`",
			"*告警摘要:* 消息\\*耗时\\*过高",
			"TPAY\\_ORDER\\_PAYOUT\\_FLOW\\_MATCH\\_TOPIC \\[details] \\`literal\\`",
		}
		for _, want := range wants {
			if !strings.Contains(rendered, want) {
				t.Errorf("%s: missing %q in %q", status, want, rendered)
			}
		}
	}
}

func TestRowLockTelegramRecovery(t *testing.T) {
	tpl, err := os.ReadFile("../example/templates/prometheus-tg.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"MySQLRowLockWait", "MySQLRowLockBlocking", "MySQLRowLockTotalTimeHigh"} {
		alert := map[string]interface{}{
			"labels":      map[string]string{"alertname": name, "instance": "db:3306"},
			"annotations": map[string]string{"recovery_query": "metric", "recovery_unit": " ms"},
			"recovery":    map[string]string{"status": "ok", "triggerValue": "52", "value": "12"},
		}
		for _, status := range []string{"firing", "resolved"} {
			alert["status"] = status
			// Substitute a fixed diagnostic to test the same template without starting a live collector.
			fixture := strings.Replace(string(tpl), "mysqlRowLocks .labels.instance", `"至少 130 ms"`, 1)
			err, msg := TransformAlertMessage(map[string]interface{}{"alerts": []interface{}{alert}}, fixture)
			if err != nil || strings.Contains(msg, "至少 130 ms") != (status == "firing") || strings.Contains(msg, "触发告警值: 52 ms，恢复值: 12 ms") != (status == "resolved") {
				t.Fatalf("%s %v %s", name, err, msg)
			}
		}
	}
}
