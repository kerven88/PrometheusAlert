package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/astaxie/beego/orm"
)

type AlertSilence struct {
	Key       string `orm:"pk;size(64)"`
	Scope     string `orm:"type(text);null"`
	ExpiresAt time.Time
}

type SilenceScope struct {
	Source   string
	Labels   map[string]string
	StartsAt string `json:",omitempty"`
}

func (rule AlertSilence) Matches(source string, labels map[string]interface{}, startsAt string) bool {
	var scope SilenceScope
	if json.Unmarshal([]byte(rule.Scope), &scope) != nil || scope.Source != source || len(scope.Labels) == 0 {
		return false
	}
	if scope.StartsAt != "" && (scope.StartsAt != NormalizeAlertStart(startsAt) || len(scope.Labels) != len(labels)) {
		return false
	}
	for name, value := range scope.Labels {
		if labels[name] != value {
			return false
		}
	}
	return true
}

func NormalizeAlertStart(value string) string {
	start, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || start.IsZero() {
		return ""
	}
	return start.UTC().Format(time.RFC3339Nano)
}

func ActiveSilences(now time.Time) ([]AlertSilence, error) {
	rules := make([]AlertSilence, 0)
	_, err := orm.NewOrm().QueryTable(new(AlertSilence)).Filter("ExpiresAt__gt", now).OrderBy("ExpiresAt").All(&rules)
	return rules, err
}

func SetAlertSilence(scope SilenceScope, startedAt, expiresAt time.Time) error {
	keyData, err := json.Marshal(scope)
	if err != nil {
		return err
	}
	// Keep the existing key stable when the same scope is renewed.
	digest := sha256.Sum256(keyData)
	data, err := json.Marshal(struct {
		SilenceScope
		SilenceStartedAt time.Time
	}{scope, startedAt})
	if err != nil {
		return err
	}
	rule := AlertSilence{Key: hex.EncodeToString(digest[:]), Scope: string(data), ExpiresAt: expiresAt}
	o := orm.NewOrm()
	updated, err := o.Update(&rule, "Scope", "ExpiresAt")
	if err != nil || updated > 0 {
		return err
	}
	if _, err = o.Insert(&rule); err == nil {
		return nil
	}
	updated, updateErr := o.Update(&rule, "Scope", "ExpiresAt")
	if updateErr == nil && updated > 0 {
		return nil
	}
	return err
}

func DeleteAlertSilence(key string) error {
	_, err := orm.NewOrm().Delete(&AlertSilence{Key: key})
	return err
}
