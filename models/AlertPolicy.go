package models

import "github.com/astaxie/beego/orm"

type AlertPolicy struct {
	Id      int64 `orm:"auto"`
	Name    string
	Kind    string
	Target  string `orm:"type(text)"`
	Cause   string `orm:"type(text);null"`
	GroupBy string `orm:"type(text);null"`
	Minutes int
	Until   int64
	Enabled bool
}

func AlertPolicies(active bool, now int64) ([]AlertPolicy, error) {
	q := orm.NewOrm().QueryTable(new(AlertPolicy))
	if active {
		q = q.SetCond(orm.NewCondition().Or("Until", 0).Or("Until__gt", now)).Filter("Enabled", true)
	}
	var rows []AlertPolicy
	_, err := q.OrderBy("Id").Limit(-1).All(&rows)
	return rows, err
}
