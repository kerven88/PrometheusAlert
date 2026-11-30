package controllers

import (
	"PrometheusAlert/internal/monitorconfig"
	"net/http"
	"net/url"

	"github.com/astaxie/beego"
)

func (c *MainController) MonitorConfigs() {
	service := c.GetString("service", "prometheus")
	if service != "prometheus" && service != "alertmanager" {
		c.CustomAbort(http.StatusBadRequest, "无效的监控服务")
	}
	c.Data["IsMonitor"] = true
	c.Data["Service"] = service
	c.Data["Name"] = ""
	c.Data["Revision"] = ""
	c.Data["Content"] = ""
	c.TplName = "monitor_configs.html"

	key := service + "_config_api_url"
	address := beego.AppConfig.String(key)
	token := beego.AppConfig.String(service + "_config_api_token")
	if address == "" || token == "" {
		if c.Ctx.Request.Method == http.MethodPost {
			c.CustomAbort(http.StatusConflict, "配置 API URL 或令牌尚未设置")
		}
		c.Data["MissingAPI"] = true
		c.Data["APIKey"] = key
		c.Data["TokenKey"] = service + "_config_api_token"
		return
	}
	endpoint, err := monitorconfig.URL(address)
	if err != nil {
		c.CustomAbort(http.StatusServiceUnavailable, "配置 API URL 无效")
	}
	name := c.GetString("name")
	var change *monitorconfig.Change
	if c.Ctx.Request.Method == http.MethodPost {
		c.verifyConsoleForm()
		change = &monitorconfig.Change{
			Action: c.GetString("action"), Name: name,
			Revision: c.GetString("revision"), Content: c.GetString("content"),
		}
	}
	status, result, err := monitorconfig.Call(c.Ctx.Request.Context(), endpoint, token, name, change)
	if err != nil {
		c.CustomAbort(http.StatusBadGateway, "配置 API 未返回有效响应，请刷新确认文件状态后重试")
	}
	if status != http.StatusOK && status != http.StatusAccepted {
		switch status {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity:
			c.Ctx.Output.Header("Content-Type", "text/plain; charset=utf-8")
			c.CustomAbort(status, result.Message)
		default:
			c.CustomAbort(http.StatusBadGateway, "配置 API 请求失败，请检查地址、令牌和配置服务日志")
		}
	}
	if change != nil {
		destination := "/monitor/configs?service=" + service
		if change.Action == "save" {
			destination += "&name=" + url.QueryEscape(name)
		}
		if status == http.StatusAccepted {
			c.Data["ReloadWarning"] = result.Message
			c.Data["ReturnURL"] = destination
			return
		}
		c.Redirect(destination, http.StatusSeeOther)
		return
	}
	c.Data["Files"] = result.Files
	c.Data["Name"] = result.Name
	c.Data["Revision"] = result.Revision
	c.Data["Content"] = result.Content
}
