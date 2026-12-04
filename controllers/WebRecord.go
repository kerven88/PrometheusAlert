package controllers

import (
	"PrometheusAlert/models"
	"github.com/astaxie/beego/logs"
	"net/http"
	"time"
)

// Record page
func (c *MainController) Record() {
	if !CheckAccount(c.Ctx) {
		c.Redirect("/login", 302)
		return
	}
	c.Data["IsRecord"] = true
	c.Data["IsAlertManageMenu"] = true
	c.TplName = "record.html"
	c.Data["SilenceDurations"] = recordSilenceDurations
	c.Data["IsLogin"] = CheckAccount(c.Ctx)
}

func (c *MainController) RecordFilters() {
	if !CheckAccount(c.Ctx) {
		c.Data["json"] = map[string]interface{}{"error": "unauthorized"}
		c.ServeJSON()
		return
	}
	sources, channels, statuses, _ := models.GetRecordFilters()

	type FilterOption struct {
		Value string `json:"value"`
		Text  string `json:"text"`
	}

	formatOpts := func(items []string, isChannel, isStatus bool) []FilterOption {
		opts := make([]FilterOption, 0)
		for _, item := range items {
			text := item
			if isChannel {
				text = models.GetChannelName(item)
			} else if isStatus {
				switch item {
				case "success":
					text = "成功"
				case "muted":
					text = "已静音"
				case "failed":
					text = "失败"
				case "firing":
					text = "告警"
				case "resolved":
					text = "恢复"
				}
			}
			opts = append(opts, FilterOption{Value: item, Text: text})
		}
		return opts
	}

	c.Data["json"] = map[string]interface{}{
		"sources":  formatOpts(sources, false, false),
		"channels": formatOpts(channels, true, false),
		"statuses": formatOpts(statuses, false, true),
	}
	c.ServeJSON()
}

func (c *MainController) RecordData() {
	if !CheckAccount(c.Ctx) {
		c.Data["json"] = map[string]interface{}{"error": "unauthorized"}
		c.ServeJSON()
		return
	}

	draw, _ := c.GetInt("draw")
	start, _ := c.GetInt("start")
	length, _ := c.GetInt("length")
	searchVal := c.GetString("search[value]")
	source := c.GetString("source")
	channel := c.GetString("channel")
	status := c.GetString("status")

	lifecycle := c.GetString("lifecycle")
	if lifecycle != "" && lifecycle != "firing" && lifecycle != "resolved" {
		c.CustomAbort(http.StatusBadRequest, "无效的告警状态")
	}
	records, total, filtered, err := models.GetRecordPage(start, length, searchVal, source, channel, status, lifecycle)
	if err != nil {
		logs.Error(err)
	}

	type recordRow struct {
		models.DisplayRecord
		Id       int64
		Silences []recordSilenceOption
	}
	rules, err := models.ActiveSilences(time.Now())
	if err != nil {
		logs.Error("read alert silences:", err)
	}
	displayRecords := make([]recordRow, 0)
	for _, r := range records {
		displayRecords = append(displayRecords, recordRow{r.ToDisplay(), r.Id, recordSilenceOptions(r, rules)})
	}

	c.Data["json"] = map[string]interface{}{
		"draw":            draw,
		"recordsTotal":    total,
		"recordsFiltered": filtered,
		"data":            displayRecords,
	}
	c.ServeJSON()
}

func (c *MainController) RecordClean() {
	if !CheckAccount(c.Ctx) {
		c.Redirect("/login", 302)
		return
	}
	models.RecordClean()
	c.Redirect("/record", 302)
}
