package controllers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"PrometheusAlert/models"
	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
	"github.com/astaxie/beego/orm"
	"github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
)

func matchesLabels(labels map[string]interface{}, match map[string]string) bool {
	for k, v := range match {
		if labels[k] != v {
			return false
		}
	}
	return len(match) > 0
}

func groupKey(scope string, keys []string, labels map[string]interface{}) string {
	values := []string{scope}
	for _, key := range keys {
		v, _ := labels[key].(string)
		if v == "" {
			return ""
		}
		values = append(values, v)
	}
	data, _ := json.Marshal(values)
	return string(data)
}

func filterPolicies(o orm.Ormer, rows []models.AlertPolicy, alerts []interface{}, scope string, now time.Time) ([]interface{}, map[int64][]interface{}, error) {
	// Retry the complete transaction before emitting any records or notifications.
	for attempt := 0; ; attempt++ {
		kept, hits, err := filterPolicyTransaction(o, rows, alerts, scope, now)
		if err == nil || attempt >= 4 || !retryPolicyTransaction(err) {
			return kept, hits, err
		}
		time.Sleep(time.Millisecond << attempt)
	}
}

func retryPolicyTransaction(err error) bool {
	var my *mysql.MySQLError
	var pg *pq.Error
	return errors.As(err, &my) && my.Number == 1213 || errors.As(err, &pg) && (pg.Code == "40P01" || pg.Code == "40001")
}

// Lock only rules that can affect this batch. AlertPolicies returns them in
// ID order. Re-read after locking so an edit cannot resurrect old state.
func filterPolicyTransaction(o orm.Ormer, rows []models.AlertPolicy, alerts []interface{}, scope string, now time.Time) ([]interface{}, map[int64][]interface{}, error) {
	// Policy row locks provide serialization. Avoid InnoDB next-key locks
	// on unrelated windows when inserting into a recently emptied index.
	var opts *sql.TxOptions
	if o.Driver().Type() == orm.DRMySQL {
		opts = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	}
	if err := o.BeginTx(context.Background(), opts); err != nil {
		return nil, nil, err
	}
	defer o.Rollback()
	active := make([]models.AlertPolicy, 0, len(rows))
	for _, p := range rows {
		if p.Kind == "silence" {
			active = append(active, p)
			continue
		}
		target, cause := parseMatchers(p.Target), parseMatchers(p.Cause)
		for _, raw := range alerts {
			a, _ := raw.(map[string]interface{})
			labels, _ := a["labels"].(map[string]interface{})
			if !matchesLabels(labels, target) && !matchesLabels(labels, cause) {
				continue
			}
			current, err := models.LockPolicy(o, p.Id)
			if err == orm.ErrNoRows {
				break
			}
			if err != nil {
				return nil, nil, err
			}
			active = append(active, current)
			break
		}
	}
	// Observe the whole batch before filtering so source order cannot change inhibition.
	hits := map[int64][]interface{}{}
	removed := make([]bool, len(alerts))
	for _, kind := range []string{"silence", "inhibit", "group"} {
		for _, p := range active {
			if p.Kind != kind || !p.Enabled || (p.Until != 0 && p.Until <= now.Unix()) {
				continue
			}
			target, cause := parseMatchers(p.Target), parseMatchers(p.Cause)
			keys := strings.Split(p.GroupBy, ",")
			end := now.Add(time.Duration(p.Minutes) * time.Minute)
			if kind == "inhibit" {
				for _, raw := range alerts {
					a, _ := raw.(map[string]interface{})
					labels, _ := a["labels"].(map[string]interface{})
					if !matchesLabels(labels, cause) {
						continue
					}
					group := groupKey(scope, keys, labels)
					if group == "" {
						continue
					}
					id, _ := json.Marshal(labels)
					expiry := end
					if a["status"] == "resolved" {
						expiry = time.Time{}
					} else if a["status"] != "firing" {
						continue
					}
					if err := models.SetWindow(o, p.Id, group, id, expiry); err != nil {
						return nil, nil, err
					}
				}
			}
			for i, raw := range alerts {
				if removed[i] {
					continue
				}
				a, _ := raw.(map[string]interface{})
				labels, _ := a["labels"].(map[string]interface{})
				if !matchesLabels(labels, target) {
					continue
				}
				firing := a["status"] == "firing"
				switch kind {
				case "silence":
					if !firing && a["status"] != "resolved" {
						continue
					}
				case "inhibit":
					if !firing || matchesLabels(labels, cause) {
						continue
					}
					group := groupKey(scope, keys, labels)
					if group == "" {
						continue
					}
					inhibited, err := models.WindowActive(o, p.Id, group, now)
					if err != nil {
						return nil, nil, err
					}
					if !inhibited {
						continue
					}
				case "group":
					group := groupKey(scope, keys, labels)
					if !firing || group == "" {
						continue
					}
					grouped, err := models.WindowActive(o, p.Id, group, now)
					if err != nil {
						return nil, nil, err
					}
					if !grouped {
						if err := models.SetWindow(o, p.Id, group, nil, end); err != nil {
							return nil, nil, err
						}
						continue
					}
				}
				removed[i] = true
				hits[p.Id] = append(hits[p.Id], raw)
			}
		}
	}
	var kept []interface{}
	for i, raw := range alerts {
		if !removed[i] {
			kept = append(kept, raw)
		}
	}
	return kept, hits, o.Commit()
}

func setPolicyBatch(payload map[string]interface{}, alerts []interface{}) {
	payload["alerts"] = alerts
	payload["status"] = "resolved"
	for _, raw := range alerts {
		a, _ := raw.(map[string]interface{})
		if a["status"] == "firing" {
			payload["status"] = "firing"
			break
		}
	}
}

func applyPolicies(payload map[string]interface{}, route, channel string) string {
	now := time.Now()
	rows, err := models.AlertPolicies(true, now.Unix())
	if err != nil {
		logs.Error("read alert policies:", err)
		return ""
	}
	if len(rows) == 0 {
		return ""
	}
	alerts, _ := payload["alerts"].([]interface{})
	scope, _ := json.Marshal([]interface{}{payload["externalURL"], payload["receiver"], sha256.Sum256([]byte(route))})
	kept, hits, err := filterPolicies(orm.NewOrm(), rows, alerts, string(scope), now)
	if err != nil {
		logs.Error("apply alert policies:", err)
		return ""
	}
	if len(hits) == 0 {
		return ""
	}
	result := ""
	for _, p := range rows {
		batch := hits[p.Id]
		if len(batch) == 0 {
			continue
		}
		status := map[string]string{"silence": "muted", "inhibit": "inhibited", "group": "grouped"}[p.Kind]
		result = map[string]string{"silence": "已静默", "inhibit": "已抑制", "group": "已收敛"}[p.Kind]
		if beego.AppConfig.String("AlertRecord") == "1" {
			setPolicyBatch(payload, batch)
			body, _ := json.Marshal(payload)
			if err := models.AddRecord("Prometheus", channel, status, "命中规则："+p.Name, result, string(body)); err != nil {
				logs.Error("record alert policy hit:", err)
			}
		}
	}
	if len(kept) == 0 {
		return result
	}
	setPolicyBatch(payload, kept)
	return ""
}
