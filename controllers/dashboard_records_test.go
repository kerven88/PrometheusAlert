package controllers

import (
	"PrometheusAlert/models"
	"testing"
)

func TestDashboardRow(t *testing.T) {
	r := models.AlertRecord{Alertname: "Prometheus", AlertStatus: "success", AlertLevel: "tg", Summary: "通知", Description: `{"alerts":[{"labels":{"alertname":"HighLoad","instance":"db1","severity":"warning"},"annotations":{"summary":"负载高","description":"详情"},"status":"firing"},{"labels":{"alertname":"LowMemory"},"status":"resolved"}]}`}
	row := dashboardRow(r)
	if len(row.Alerts) != 2 || row.Alerts[0].Instance != "db1" || row.Alerts[0].Description != "详情" || row.Alerts[1].Status != "resolved" || row.Status != "success" {
		t.Fatal(row)
	}
	r.Description = "invalid"
	if got := dashboardRow(r).Alerts[0].Summary; got != "通知" {
		t.Fatal(got)
	}
}
