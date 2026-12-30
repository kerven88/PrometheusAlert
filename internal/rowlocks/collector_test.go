package rowlocks

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	now := time.Now()
	s := sample{key: key{"11", "22", "3", "4", "lock"}, ms: 2, blockingSQL: "UPDATE t", waitingSQL: "DELETE FROM t"}
	older := s
	older.ms = 99
	later := s
	later.ms = 5
	later.blockingSQL = "未捕获"
	h := history{frames: []snapshot{
		{now.Add(-5 * time.Minute), []sample{older}},
		{now.Add(-time.Minute), []sample{s}},
		{now, []sample{later}},
	}}
	got := h.report(now)
	if strings.Count(got, "阻塞事务 11") != 1 || !strings.Contains(got, "至少 5 ms") || !strings.Contains(got, "UPDATE t") {
		t.Fatal(got)
	}
	if !strings.Contains(h.report(now.Add(5*time.Minute)), "未采到") {
		t.Fatal("stale samples")
	}
}

// Run only against an isolated MySQL test database containing demo.t(id,n).
func TestMySQLWait(t *testing.T) {
	dsn := os.Getenv("ROWLOCK_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE demo.t SET n=123456 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("SELECT 1"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := db.Exec("UPDATE demo.t SET n=654321 WHERE id=1"); done <- err }()
	monitor := db
	if d := os.Getenv("ROWLOCK_MONITOR_DSN"); d != "" {
		monitor, err = sql.Open("mysql", d)
		if err != nil {
			t.Fatal(err)
		}
		defer monitor.Close()
	}
	var sampler sampler
	for i := 0; i < 20; i++ {
		time.Sleep(150 * time.Millisecond)
		samples, interval, err := sampler.poll(monitor, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if len(samples) == 0 || samples[0].ms == 0 {
			continue
		}
		if interval != fast || samples[0].ms < 100 {
			t.Fatal(samples)
		}
		if err = tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if err = <-done; err != nil {
			t.Fatal(err)
		}
		h := history{frames: []snapshot{{time.Now(), samples}}}
		got := h.report(time.Now())
		t.Log(got)
		if strings.Count(got, "UPDATE") != 2 || strings.Contains(got, "123456") || strings.Contains(got, "654321") {
			t.Fatal("incorrect digest")
		}
		return
	}
	t.Fatal("wait not observed")
}

func TestAdaptive(t *testing.T) {
	start := time.Now()
	for _, c := range []counters{{waits: 5}, {ms: 100}, {current: 1}} {
		var p sampler
		p.update(start, counters{})
		if start.Before(p.until) {
			t.Fatal("idle")
		}
		p.update(start.Add(time.Second), c)
		if !p.until.Equal(start.Add(31 * time.Second)) {
			t.Fatal("burst", c)
		}
		p.update(start.Add(125*time.Second), counters{current: 1})
		if !p.until.Equal(start.Add(155 * time.Second)) {
			t.Fatal("spurious cooldown")
		}
	}
	var p sampler
	for i := 0; i <= 180; i++ {
		now := start.Add(time.Duration(i) * time.Second)
		p.update(now, counters{current: 1})
		if now.Before(p.until) != (i < 120 || i == 180) {
			t.Fatal(i)
		}
	}
}

func TestSummaryReset(t *testing.T) {
	var h history
	now := time.Now()
	h.record(now.Add(-time.Second), counters{10, 12, 0})
	h.record(now, counters{15, 105, 1})
	if !strings.Contains(h.summary(now), "18.6 ms/次") {
		t.Fatal(h.summary(now))
	}
	h.record(now, counters{})
	if len(h.stats) != 1 {
		t.Fatal("counter reset")
	}
}
