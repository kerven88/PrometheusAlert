package controllers

import (
	"PrometheusAlert/models"
	"encoding/json"
	"net/http"
	"time"

	"github.com/astaxie/beego/logs"
	"github.com/astaxie/beego/orm"
)

var recordSilenceDurations = []struct {
	Minutes int
	Label   string
}{
	{30, "30 分钟"}, {60, "1 小时"}, {240, "4 小时"}, {1440, "24 小时"},
	{4320, "3 天"}, {10080, "7 天"}, {21600, "15 天"}, {43200, "30 天"},
}

func validRecordSilenceDuration(minutes int) bool {
	if minutes == 0 {
		return true // Revoke an existing silence.
	}
	for _, duration := range recordSilenceDurations {
		if duration.Minutes == minutes {
			return true
		}
	}
	return false
}

type recordSilenceOption struct {
	Index          int
	Labels         interface{}
	StartsAt       string
	CanSilenceOnce bool
	Rules          []models.AlertSilence
}

func recordAlerts(record *models.AlertRecord) (string, []map[string]interface{}) {
	var payload struct {
		ExternalURL string
		Alerts      []map[string]interface{}
	}
	if record.Alertname != "Prometheus" || json.Unmarshal([]byte(record.Description), &payload) != nil {
		return "", nil
	}
	return payload.ExternalURL, payload.Alerts
}

func recordSilenceOptions(record *models.AlertRecord, rules []models.AlertSilence) []recordSilenceOption {
	source, alerts := recordAlerts(record)
	options := make([]recordSilenceOption, 0)
	for index, alert := range alerts {
		labels, _ := alert["labels"].(map[string]interface{})
		if alert["status"] != "firing" || len(labels) == 0 {
			continue
		}
		startsAt, _ := alert["startsAt"].(string)
		option := recordSilenceOption{
			Index: index, Labels: labels, StartsAt: startsAt,
			CanSilenceOnce: models.NormalizeAlertStart(startsAt) != "",
		}
		for _, rule := range rules {
			if rule.Matches(source, labels, startsAt) {
				option.Rules = append(option.Rules, rule)
			}
		}
		options = append(options, option)
	}
	return options
}

func (c *MainController) RecordSilence() {
	if !CheckAccount(c.Ctx) {
		c.CustomAbort(http.StatusUnauthorized, "请先登录")
		return
	}
	if c.Ctx.Input.Header("X-Requested-With") != "XMLHttpRequest" {
		c.CustomAbort(http.StatusForbidden, "请求无效")
		return
	}
	id, idErr := c.GetInt64("id")
	index, indexErr := c.GetInt("index")
	minutes, durationErr := c.GetInt("minutes")
	if idErr != nil || indexErr != nil || durationErr != nil || index < 0 ||
		!validRecordSilenceDuration(minutes) {
		c.CustomAbort(http.StatusBadRequest, "静音参数无效")
		return
	}
	record := models.AlertRecord{Id: id}
	if err := orm.NewOrm().Read(&record); err != nil {
		c.CustomAbort(http.StatusNotFound, "无法读取告警记录")
		return
	}
	source, alerts := recordAlerts(&record)
	if index >= len(alerts) || alerts[index]["status"] != "firing" {
		c.CustomAbort(http.StatusBadRequest, "该记录没有可静音的触发告警")
		return
	}
	labels, _ := alerts[index]["labels"].(map[string]interface{})
	startsAt, _ := alerts[index]["startsAt"].(string)
	var err error
	if minutes == 0 {
		key := c.GetString("key")
		rules, readErr := models.ActiveSilences(time.Now())
		if readErr != nil {
			c.CustomAbort(http.StatusInternalServerError, "读取静音规则失败")
			return
		}
		for _, rule := range rules {
			if rule.Key == key && rule.Matches(source, labels, startsAt) {
				err = models.DeleteAlertSilence(key)
				break
			}
		}
	} else {
		scope := models.SilenceScope{Source: source, Labels: make(map[string]string)}
		var names []string
		switch c.GetString("mode", "labels") {
		case "once":
			scope.StartsAt = models.NormalizeAlertStart(startsAt)
			if scope.StartsAt == "" {
				c.CustomAbort(http.StatusBadRequest, "告警缺少有效的触发时间")
				return
			}
			for name, raw := range labels {
				value, ok := raw.(string)
				if !ok || name == "" {
					c.CustomAbort(http.StatusBadRequest, "告警标签无效")
					return
				}
				scope.Labels[name] = value
			}
		case "labels":
			if json.Unmarshal([]byte(c.GetString("labels")), &names) != nil || len(names) == 0 {
				c.CustomAbort(http.StatusBadRequest, "至少选择一个标签")
				return
			}
			for _, name := range names {
				value, ok := labels[name].(string)
				if !ok || name == "" || value == "" {
					c.CustomAbort(http.StatusBadRequest, "告警标签无效")
					return
				}
				scope.Labels[name] = value
			}
		default:
			c.CustomAbort(http.StatusBadRequest, "静音模式无效")
			return
		}
		if len(scope.Labels) == 0 {
			c.CustomAbort(http.StatusBadRequest, "告警缺少标签")
			return
		}
		started := time.Now().Truncate(time.Second)
		err = models.SetAlertSilence(scope, started, started.Add(time.Duration(minutes)*time.Minute))
	}
	if err != nil {
		logs.Error("save alert silence:", err)
		c.CustomAbort(http.StatusInternalServerError, "保存静音失败")
		return
	}
	c.Data["json"] = map[string]bool{"ok": true}
	c.ServeJSON()
}

// filterSilencedAlerts keeps the remaining alerts in their original order.
func filterSilencedAlerts(payload map[string]interface{}, rules []models.AlertSilence) (kept, muted []interface{}) {
	alerts, _ := payload["alerts"].([]interface{})
	source, _ := payload["externalURL"].(string)
	for _, raw := range alerts {
		alert, _ := raw.(map[string]interface{})
		labels, _ := alert["labels"].(map[string]interface{})
		startsAt, _ := alert["startsAt"].(string)
		matches := false
		if alert["status"] == "firing" || alert["status"] == "resolved" {
			for _, rule := range rules {
				if rule.Matches(source, labels, startsAt) {
					matches = true
					break
				}
			}
		}
		if matches {
			muted = append(muted, raw)
		} else {
			kept = append(kept, raw)
		}
	}
	return kept, muted
}
