package models

import (
	"encoding/json"

	"github.com/astaxie/beego/orm"
)

func recordHasLifecycle(record *AlertRecord, lifecycle string) bool {
	if record.AlertStatus == "firing" || record.AlertStatus == "resolved" {
		return record.AlertStatus == lifecycle
	}
	if record.Alertname != "Prometheus" {
		return false
	}
	var payload struct {
		Status string
		Alerts []struct{ Status string }
	}
	if json.Unmarshal([]byte(record.Description), &payload) != nil {
		return false
	}
	hasAlertStatus := false
	for _, alert := range payload.Alerts {
		if alert.Status == lifecycle {
			return true
		}
		if alert.Status == "firing" || alert.Status == "resolved" {
			hasAlertStatus = true
		}
	}
	return !hasAlertStatus && payload.Status == lifecycle
}

// Match at the individual alert level because one notification can contain
// both firing and resolved alerts. Legacy rows may only have AlertStatus.
func pageByLifecycle(query orm.QuerySeter, start, length int, lifecycle string) ([]*AlertRecord, int64, error) {
	candidates := orm.NewCondition().Or("Alertname", "Prometheus").Or("AlertStatus__in", "firing", "resolved")
	condition := query.GetCond()
	if condition == nil {
		condition = orm.NewCondition()
	}
	candidates = condition.AndCond(candidates)
	query = query.SetCond(candidates).OrderBy("-id")
	const batchSize = 200
	rows := make([]*AlertRecord, 0)
	var count int64
	for {
		var batch []*AlertRecord
		_, err := query.Limit(batchSize).All(&batch)
		if err != nil {
			return nil, 0, err
		}
		for _, record := range batch {
			if recordHasLifecycle(record, lifecycle) {
				if count >= int64(start) && (length < 0 || len(rows) < length) {
					rows = append(rows, record)
				}
				count++
			}
		}
		if len(batch) < batchSize {
			return rows, count, nil
		}
		// Reuse the base condition, replacing the previous cursor.
		query = query.SetCond(candidates).Filter("Id__lt", batch[len(batch)-1].Id)
	}
}
