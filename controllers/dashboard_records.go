package controllers

import (
	"PrometheusAlert/models"
	"encoding/json"
	"net/http"
	"time"
)

type dailyAlert struct {
	Name, Instance, Severity, Status, Summary, Description string
}

type dailyRecord struct {
	Time, Channel, Status string
	Alerts                []dailyAlert
}

func dashboardRow(r models.AlertRecord) dailyRecord {
	row := dailyRecord{Time: r.CreatedTime.Format("15:04:05"), Channel: models.GetChannelName(r.AlertLevel), Status: r.AlertStatus}
	if r.Alertname == "Prometheus" {
		var payload struct {
			Alerts []struct {
				Labels      struct{ Alertname, Instance, Severity string }
				Annotations struct{ Summary, Description string }
				Status      string
			}
		}
		if json.Unmarshal([]byte(r.Description), &payload) == nil {
			for _, a := range payload.Alerts {
				name := a.Labels.Alertname
				if name == "" {
					name = r.Alertname
				}
				row.Alerts = append(row.Alerts, dailyAlert{name, a.Labels.Instance, a.Labels.Severity, a.Status, a.Annotations.Summary, a.Annotations.Description})
			}
		}
	}
	if len(row.Alerts) == 0 {
		a := dailyAlert{Name: r.Alertname, Summary: r.Summary}
		if r.AlertStatus == "firing" || r.AlertStatus == "resolved" {
			a.Instance, a.Severity, a.Description = r.Instance, r.AlertLevel, r.Description
			row.Channel = "默认或路由分发"
		}
		row.Alerts = []dailyAlert{a}
	}
	return row
}

// DailyRecords is served under /record so Prepare checks record access.
func (c *MainController) DailyRecords() {
	day, err := time.ParseInLocation("2006-01-02", c.GetString("day"), time.Local)
	offset, offsetErr := c.GetInt("offset", 0)
	if err != nil || offsetErr != nil || offset < 0 {
		c.CustomAbort(http.StatusBadRequest, "日期或分页参数无效")
		return
	}
	records, more, err := models.DashboardRecords(day, offset)
	if err != nil {
		c.CustomAbort(http.StatusInternalServerError, "读取告警记录失败")
		return
	}
	rows := make([]dailyRecord, 0, len(records))
	for _, r := range records {
		rows = append(rows, dashboardRow(r))
	}
	c.Data["json"] = map[string]interface{}{"records": rows, "more": more}
	c.ServeJSON()
}
