package controllers

import (
	"strings"
	"time"

	"PrometheusAlert/models"
	"github.com/astaxie/beego/orm"
)

func (c *MainController) Policies() {
	now := time.Now()
	rows, err := models.AlertPolicies(false, now.Unix())
	if err != nil {
		c.CustomAbort(500, "无法读取降噪规则")
	}
	muted, err := models.ActiveSilences(now)
	if err != nil {
		c.CustomAbort(500, "无法读取静默记录")
	}
	c.Data["Policies"] = rows
	c.Data["Muted"] = muted
	c.Data["IsPolicies"] = true
	c.Data["IsAlertManageMenu"] = true
	c.TplName = "policies.html"
}

func parseMatchers(s string) map[string]string {
	labels := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if !ok || k == "" || v == "" || labels[k] != "" {
			return nil
		}
		labels[k] = v
	}
	return labels
}

func (c *MainController) ChangePolicy() {
	c.verifyConsoleForm()
	action := c.GetString("action")
	id, e := c.GetInt64("id")
	if e != nil || id < 0 {
		c.CustomAbort(400, "规则编号无效")
	}
	o := orm.NewOrm()
	p := models.AlertPolicy{Id: id}
	if err := o.Begin(); err != nil {
		c.CustomAbort(500, "无法启动规则事务")
	}
	defer o.Rollback()
	var err error
	if id > 0 {
		p, err = models.LockPolicy(o, id)
		if err == orm.ErrNoRows {
			c.CustomAbort(404, "规则不存在，请刷新页面")
		}
		if err != nil {
			c.CustomAbort(500, "无法锁定规则")
		}
	}
	switch action {
	case "revoke":
		key := c.GetString("key")
		if len(key) != 64 {
			c.CustomAbort(400, "静默编号无效")
		}
		_, err = o.Delete(&models.AlertSilence{Key: key})
	case "delete", "enable", "disable":
		if id == 0 {
			c.CustomAbort(400, "请选择规则")
		}
		if action == "delete" {
			_, err = o.Delete(&p)
		} else {
			p.Enabled = action == "enable"
			_, err = o.Update(&p, "Enabled")
		}
	case "save":
		p.Name = strings.TrimSpace(c.GetString("name"))
		p.Kind = c.GetString("kind")
		p.Target = strings.TrimSpace(c.GetString("target"))
		if p.Name == "" || len(p.Name) > 255 || parseMatchers(p.Target) == nil {
			c.CustomAbort(400, "请填写规则名称和有效的目标标签")
		}
		p.Cause = ""
		p.GroupBy = ""
		p.Until = 0
		p.Minutes, e = c.GetInt("minutes")
		if e != nil || p.Minutes < 1 || p.Minutes > 43200 {
			c.CustomAbort(400, "时间须为 1 至 43200 分钟")
		}
		switch p.Kind {
		case "silence":
			p.Until = time.Now().Add(time.Duration(p.Minutes) * time.Minute).Unix()
		case "inhibit", "group":
			if p.Kind == "inhibit" {
				p.Cause = strings.TrimSpace(c.GetString("cause"))
				if parseMatchers(p.Cause) == nil {
					c.CustomAbort(400, "请填写有效的源告警标签")
				}
			}
			keys := strings.Split(c.GetString("group"), ",")
			for i, k := range keys {
				keys[i] = strings.TrimSpace(k)
				if keys[i] == "" || strings.ContainsAny(keys[i], " =\n") {
					c.CustomAbort(400, "请填写有效的分组标签名")
				}
			}
			p.GroupBy = strings.Join(keys, ",")
		default:
			c.CustomAbort(400, "规则类型无效")
		}
		if id == 0 {
			p.Enabled = true
			_, err = o.Insert(&p)
		} else {
			_, err = o.Update(&p)
		}
	default:
		c.CustomAbort(400, "操作无效")
	}
	if err == nil && id > 0 && action != "revoke" {
		err = models.ClearPolicyWindows(o, id)
	}
	if err == nil {
		err = o.Commit()
	}
	if err != nil {
		c.CustomAbort(500, "规则保存失败")
	}
	c.Data["json"] = true
	c.ServeJSON()
}
