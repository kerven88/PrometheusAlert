package controllers

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"PrometheusAlert/models"
	"github.com/astaxie/beego/orm"
	_ "github.com/mattn/go-sqlite3"
)

func policyAlert(name, host, status string) interface{} {
	return map[string]interface{}{"status": status, "labels": map[string]interface{}{"alertname": name, "instance": host}}
}

func TestPolicyInhibition(t *testing.T) {
	now := time.Unix(100, 0)
	rules := []models.AlertPolicy{{Id: 1, Enabled: true, Kind: "inhibit", Cause: "alertname=Down", Target: "alertname=CPU", GroupBy: "instance", Minutes: 1}}
	seedPolicy(t, rules[0])
	cpu := policyAlert("CPU", "a", "firing")
	down := policyAlert("Down", "a", "firing")
	other := policyAlert("CPU", "b", "firing")
	for _, tc := range []struct {
		name, scope string
		seconds     int
		alerts      []interface{}
		hits        int
	}{
		{"source last", "one", 0, []interface{}{cpu, other, down}, 1},
		{"separate receiver", "two", 1, []interface{}{cpu}, 0},
		{"active", "one", 2, []interface{}{cpu, policyAlert("CPU", "a", "resolved")}, 1},
		{"recovered", "one", 3, []interface{}{cpu, policyAlert("Down", "a", "resolved")}, 0},
		{"retrigger", "one", 4, []interface{}{down, cpu}, 1},
		{"expired", "one", 64, []interface{}{cpu}, 0},
	} {
		kept, hits := checkFilter(t, rules, tc.alerts, tc.scope, now.Add(time.Duration(tc.seconds)*time.Second))
		if len(hits[1]) != tc.hits || len(kept) != len(tc.alerts)-tc.hits {
			t.Errorf("%s: kept %v, hits %v", tc.name, kept, hits)
		}
	}
}

func TestPolicyGrouping(t *testing.T) {
	now := time.Unix(100, 0)
	rules := []models.AlertPolicy{{Id: 1, Enabled: true, Kind: "group", Target: "alertname=CPU", GroupBy: "instance", Minutes: 1}}
	seedPolicy(t, rules[0])
	cpu := policyAlert("CPU", "a", "firing")
	alerts := []interface{}{cpu, cpu, policyAlert("CPU", "b", "firing"), policyAlert("CPU", "", "firing"), policyAlert("CPU", "a", "resolved")}
	kept, hits := checkFilter(t, rules, alerts, "a", now)
	if len(kept) != 4 || len(hits[1]) != 1 {
		t.Fatal(kept, hits)
	}
	for _, sec := range []int{59, 60} {
		kept, _ = checkFilter(t, rules, alerts[:1], "a", now.Add(time.Duration(sec)*time.Second))
		if len(kept) != sec-59 {
			t.Fatalf("second %d: %v", sec, kept)
		}
	}
	if err := models.ClearPolicyWindows(orm.NewOrm(), 1); err != nil {
		t.Fatal(err)
	}
	kept, _ = checkFilter(t, rules, alerts[:1], "a", now.Add(61*time.Second))
	if len(kept) != 1 {
		t.Fatal("window not reset")
	}
}

func TestPolicySilence(t *testing.T) {
	rules := []models.AlertPolicy{{Id: 1, Enabled: true, Kind: "silence", Target: "alertname=CPU\ninstance=a", Until: 200}}
	seedPolicy(t, rules[0])
	alerts := []interface{}{policyAlert("CPU", "a", "firing"), policyAlert("CPU", "a", "resolved"), policyAlert("CPU", "b", "resolved")}
	kept, hits := checkFilter(t, rules, alerts, "a", time.Unix(199, 0))
	if len(kept) != 1 || len(hits[1]) != 2 {
		t.Fatal(kept, hits)
	}
	payload := map[string]interface{}{"status": "firing"}
	setPolicyBatch(payload, kept)
	if payload["status"] != "resolved" {
		t.Fatal(payload)
	}
	kept, _ = checkFilter(t, rules, alerts, "a", time.Unix(200, 0))
	if len(kept) != 3 {
		t.Fatal(kept)
	}
}

var policyDB sync.Once
var policyTestDir string

func TestMain(m *testing.M) {
	code := m.Run()
	if policyTestDir != "" {
		for _, alias := range []string{"default", "peer"} {
			if db, err := orm.GetDB(alias); err == nil {
				db.Close()
			}
		}
		os.RemoveAll(policyTestDir)
	}
	os.Exit(code)
}

func seedPolicy(t *testing.T, p models.AlertPolicy) {
	policyDB.Do(func() {
		dir, err := os.MkdirTemp("", "policy-test")
		if err != nil {
			t.Fatal(err)
		}
		policyTestDir = dir
		path := filepath.Join(dir, "state.db")
		orm.RegisterModel(new(models.AlertPolicy), new(models.PolicyWindow))
		for _, alias := range []string{"default", "peer"} {
			if err := orm.RegisterDataBase(alias, "sqlite3", path); err != nil {
				t.Fatal(err)
			}
		}
		if err := orm.RunSyncdb("default", false, false); err != nil {
			t.Fatal(err)
		}
	})
	o := orm.NewOrm()
	if _, err := o.Insert(&p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := models.ClearPolicyWindows(o, p.Id); err != nil {
			t.Error(err)
		}
		if _, err := o.Delete(&p); err != nil {
			t.Error(err)
		}
	})
}

func checkFilter(t *testing.T, rules []models.AlertPolicy, alerts []interface{}, scope string, now time.Time) ([]interface{}, map[int64][]interface{}) {
	t.Helper()
	kept, hits, err := filterPolicies(orm.NewOrm(), rules, alerts, scope, now)
	if err != nil {
		t.Fatal(err)
	}
	return kept, hits
}

// Exercise concurrent first writes both to the same rule and to adjacent
// keys in an empty window index (the InnoDB gap-lock regression).
func TestPolicyConcurrentInstances(t *testing.T) {
	rules := make([]models.AlertPolicy, 8)
	for i := range rules {
		rules[i] = models.AlertPolicy{Id: int64(i + 1), Enabled: true, Kind: "group", Target: fmt.Sprintf("alertname=CPU%d", i), GroupBy: "instance", Minutes: 1}
		seedPolicy(t, rules[i])
	}
	now := time.Now()
	start := make(chan struct{})
	results := make(chan int, 32)
	for i := 0; i < cap(results); i++ {
		o := orm.NewOrm()
		if (i/len(rules))%2 == 1 {
			if err := o.Using("peer"); err != nil {
				t.Fatal(err)
			}
		}
		go func(rule int) {
			alerts := []interface{}{policyAlert(fmt.Sprintf("CPU%d", rule), "a", "firing")}
			<-start
			kept, _, err := filterPolicies(o, rules, alerts, "one", now)
			if err != nil {
				t.Error(err)
			}
			if len(kept) == 0 {
				rule = -1
			}
			results <- rule
		}(i % len(rules))
	}
	close(start)
	counts := make([]int, len(rules))
	for i := 0; i < cap(results); i++ {
		if rule := <-results; rule >= 0 {
			counts[rule]++
		}
	}
	for i, n := range counts {
		if n != 1 {
			t.Errorf("rule %d forwarded %d times", i, n)
		}
	}
}

func TestPolicyMultipleSources(t *testing.T) {
	rules := []models.AlertPolicy{{Id: 1, Enabled: true, Kind: "inhibit", Cause: "alertname=Down", Target: "alertname=CPU", GroupBy: "instance", Minutes: 1}}
	seedPolicy(t, rules[0])
	now := time.Now()
	target := policyAlert("CPU", "a", "firing")
	for i, step := range []struct {
		node, status string
		suppressed   bool
	}{
		{"one", "firing", true}, {"two", "firing", true}, {"one", "resolved", true}, {"two", "resolved", false},
	} {
		source := policyAlert("Down", "a", step.status)
		source.(map[string]interface{})["labels"].(map[string]interface{})["node"] = step.node
		_, hits := checkFilter(t, rules, []interface{}{source, target}, "one", now.Add(time.Duration(i)*time.Second))
		if (len(hits[1]) == 1) != step.suppressed {
			t.Errorf("unexpected inhibition after %v: %v", step, hits)
		}
	}
}
