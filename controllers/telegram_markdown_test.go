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
		"status": "firing",
		"labels": map[string]string{"alertname": "RocketMQConsumerRTTooHigh", "node": "node_`special"},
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
			"TPAY\\_ORDER\\_PAYOUT\\_FLOW\\_MATCH\\_TOPIC \\[details] \\`literal\\`",
		}
		if status == "firing" {
			wants = append(wants, "消息\\*耗时\\*过高", "*告警主机:* `node_`\\``special`")
		}
		for _, want := range wants {
			if !strings.Contains(rendered, want) {
				t.Errorf("%s: missing %q in %q", status, want, rendered)
			}
		}
	}
}
