package controllers

import (
	"PrometheusAlert/models"
	"crypto/hmac"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/astaxie/beego"
	"github.com/astaxie/beego/orm"
	"golang.org/x/crypto/bcrypt"
)

type consoleMenu struct {
	Key, Label, Path string
}

var consoleMenus = []consoleMenu{
	{"dashboard", "仪表板", "/"},
	{"template", "自定义模版", "/template"},
	{"markdown", "模板测试", "/markdowntest"},
	{"router", "告警路由", "/alertrouter"},
	{"test", "告警测试", "/test"},
	{"policies", "告警降噪", "/policies"},
	{"record", "告警记录", "/record"},
	{"oncall", "值班管理", "/oncall"},
	{"logs", "服务日志", "/servicelog"},
	{"monitor", "监控配置", "/monitor/configs"},
}

func menuForPath(path string) string {
	root := strings.SplitN(strings.TrimPrefix(path, "/"), "/", 2)[0]
	switch root {
	case "system", "access":
		return "admin"
	case "alerttest":
		return "test"
	case "monitor":
		return "monitor"
	}
	for _, menu := range consoleMenus {
		if "/"+root == menu.Path {
			return menu.Key
		}
	}
	return ""
}

func menusForUser(user models.WebAccess) (map[string]bool, error) {
	menus := make(map[string]bool)
	roleIDs := strings.Fields(user.Roles)
	if user.Groups != "" {
		groups, err := models.WebAccessEntries("group")
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			if containsID(strings.Fields(user.Groups), group.Id) {
				roleIDs = append(roleIDs, strings.Fields(group.Roles)...)
			}
		}
	}
	roles, err := models.WebAccessEntries("role")
	if err != nil {
		return nil, err
	}
	for _, role := range roles {
		if containsID(roleIDs, role.Id) {
			for _, menu := range strings.Fields(role.Menus) {
				menus[menu] = true
			}
		}
	}
	delete(menus, "admin")
	return menus, nil
}

func containsID(ids []string, id int64) bool {
	for _, value := range ids {
		if value == strconv.FormatInt(id, 10) {
			return true
		}
	}
	return false
}

func (c *MainController) verifyConsoleForm() {
	if !hmac.Equal([]byte(c.GetString("csrf")), []byte(c.Data["CSRF"].(string))) {
		c.CustomAbort(http.StatusForbidden, "表单已失效，请刷新页面后重试。")
	}
}

type accessChoice struct {
	Value, Label string
	Selected     bool
}

func (c *MainController) Access() {
	kind := c.GetString("kind", "user")
	labels := map[string]string{"user": "用户权限", "role": "菜单角色", "group": "用户组"}
	if labels[kind] == "" {
		c.CustomAbort(http.StatusBadRequest, "无效的权限类型")
	}
	entries, err := models.WebAccessEntries(kind)
	if err != nil {
		c.CustomAbort(http.StatusInternalServerError, "无法读取权限数据")
	}
	entry := models.WebAccess{Kind: kind}
	if c.GetString("id") != "" {
		id, err := c.GetInt64("id")
		if err != nil {
			c.CustomAbort(http.StatusBadRequest, "无效的编号")
		}
		for _, candidate := range entries {
			if candidate.Id == id {
				entry = candidate
				break
			}
		}
		if entry.Id == 0 {
			c.CustomAbort(http.StatusNotFound, "找不到该条目")
		}
	}
	var choices []accessChoice
	field := ""
	if kind == "role" {
		field = "menus"
		selected := " " + entry.Menus + " "
		for _, menu := range consoleMenus {
			choices = append(choices, accessChoice{menu.Key, menu.Label, strings.Contains(selected, " "+menu.Key+" ")})
		}
	} else {
		field = "roles"
		choices = c.accessChoices("role", entry.Roles)
	}
	var groups []accessChoice
	if kind == "user" {
		groups = c.accessChoices("group", entry.Groups)
	}
	if c.Ctx.Request.Method == http.MethodPost {
		c.verifyConsoleForm()
		o := orm.NewOrm()
		switch c.GetString("action") {
		case "delete":
			if entry.Id == 0 {
				c.CustomAbort(http.StatusBadRequest, "请选择要删除的条目")
			}
			_, err = o.Delete(&entry)
		case "save":
			columns := []string{"Name", "Menus", "Roles", "Groups"}
			entry.Name = strings.TrimSpace(c.GetString("name"))
			if !accessName.MatchString(entry.Name) || (kind == "user" && entry.Name == beego.AppConfig.String("login_user")) {
				c.CustomAbort(http.StatusBadRequest, "名称须为 1 至 64 个文字、数字、点、下划线或连字符，且不能使用内置管理员用户名")
			}
			if kind == "user" {
				password := c.GetString("password")
				if entry.Id == 0 || password != "" {
					if len(password) < 8 || len(password) > 72 {
						c.CustomAbort(http.StatusBadRequest, "密码长度须为 8 至 72 字节")
					}
					hash, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
					if hashErr != nil {
						c.CustomAbort(http.StatusInternalServerError, "无法保存密码")
					}
					entry.PasswordHash = string(hash)
					columns = append(columns, "PasswordHash")
				}
				entry.Groups = c.selectedAccess("groups", groups)
			}
			selected := c.selectedAccess(field, choices)
			if kind == "role" {
				entry.Menus = selected
			} else {
				entry.Roles = selected
			}
			if entry.Id == 0 {
				_, err = o.Insert(&entry)
			} else {
				_, err = o.Update(&entry, columns...)
			}
		default:
			c.CustomAbort(http.StatusBadRequest, "无效的操作")
		}
		if err != nil {
			c.CustomAbort(http.StatusConflict, "无法保存修改，请检查名称是否重复")
		}
		c.Redirect("/access?kind="+kind, http.StatusSeeOther)
		return
	}
	c.Data["IsAccess"] = true
	c.Data["Kind"] = kind
	c.Data["Label"] = labels[kind]
	c.Data["Entries"] = entries
	c.Data["Entry"] = entry
	c.Data["Choices"] = choices
	c.Data["ChoiceField"] = field
	c.Data["Groups"] = groups
	c.TplName = "access.html"
}

var accessName = regexp.MustCompile(`^[\pL\pN_.-]{1,64}$`)

func (c *MainController) accessChoices(kind, selection string) []accessChoice {
	entries, err := models.WebAccessEntries(kind)
	if err != nil {
		c.CustomAbort(http.StatusInternalServerError, "无法读取权限数据")
	}
	choices := make([]accessChoice, 0, len(entries))
	for _, entry := range entries {
		choices = append(choices, accessChoice{strconv.FormatInt(entry.Id, 10), entry.Name, containsID(strings.Fields(selection), entry.Id)})
	}
	return choices
}

func (c *MainController) selectedAccess(field string, choices []accessChoice) string {
	allowed := make(map[string]bool, len(choices))
	for _, choice := range choices {
		allowed[choice.Value] = true
	}
	var values []string
	for _, value := range c.GetStrings(field) {
		if !allowed[value] {
			c.CustomAbort(http.StatusBadRequest, "分配的权限已变更，请刷新页面后重试")
		}
		delete(allowed, value)
		values = append(values, value)
	}
	return strings.Join(values, " ")
}
