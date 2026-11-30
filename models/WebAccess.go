package models

import "github.com/astaxie/beego/orm"

// WebAccess stores console users, roles and groups. Assignments reference IDs
// so deleting and recreating an entry does not restore its previous grants.
type WebAccess struct {
	Id           int64
	Kind         string `orm:"size(16)"`
	Name         string `orm:"size(128)"`
	PasswordHash string `orm:"size(80)"`
	Menus        string `orm:"type(text)"`
	Roles        string `orm:"type(text)"`
	Groups       string `orm:"type(text)"`
}

func (*WebAccess) TableUnique() [][]string {
	return [][]string{{"Kind", "Name"}}
}

func WebAccessEntries(kind string) ([]WebAccess, error) {
	var entries []WebAccess
	_, err := orm.NewOrm().QueryTable(new(WebAccess)).Filter("Kind", kind).OrderBy("Name").All(&entries)
	return entries, err
}

func WebUser(name string) (WebAccess, error) {
	var user WebAccess
	err := orm.NewOrm().QueryTable(new(WebAccess)).Filter("Kind", "user").Filter("Name", name).One(&user)
	return user, err
}
