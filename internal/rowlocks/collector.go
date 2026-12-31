// Package rowlocks samples live InnoDB waits independently of webhook requests.
package rowlocks

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

//go:embed sample.sql
var query string

type key struct{ blocker, waiter, thread, event, lock string }
type sample struct {
	key
	first                   time.Time
	ms                      int64
	blockingSQL, waitingSQL string
}
type snapshot struct {
	at      time.Time
	samples []sample
}
type history struct {
	sync.RWMutex
	frames []snapshot
	stats  []point
	failed bool
}

var targets map[string]*history

// Start runs once before the HTTP server starts. Only configured DSNs are used.
func Start() {
	raw := os.Getenv("MYSQL_ROWLOCK_TARGETS")
	if raw == "" {
		return
	}
	var config map[string]string
	if json.Unmarshal([]byte(raw), &config) != nil {
		log.Print("invalid MYSQL_ROWLOCK_TARGETS JSON")
		return
	}
	targets = make(map[string]*history)
	for instance, dsn := range config {
		h := &history{failed: true}
		targets[instance] = h
		cfg, err := mysql.ParseDSN(dsn)
		if err != nil || cfg.Net != "tcp" || dsn == "" {
			log.Printf("invalid row lock DSN for %s", instance)
			continue
		}
		cfg.Logger = &mysql.NopLogger{} // Report sanitized errors through retryState.
		cfg.Timeout = 2 * time.Second
		connector, err := mysql.NewConnector(cfg)
		if err != nil {
			log.Printf("invalid row lock connector for %s", instance)
			continue
		}
		db := sql.OpenDB(connector)
		db.SetMaxOpenConns(1)
		go h.run(instance, db)
	}
}

func (h *history) run(instance string, db *sql.DB) {
	var retry retryState
	var p sampler
	for {
		start := time.Now()
		previous := p.last
		samples, interval, err := p.poll(db, start)
		h.Lock()
		h.failed = err != nil
		if p.last != previous {
			h.record(start, *p.last)
		}
		for len(h.frames) > 0 && !h.frames[0].at.After(start.Add(-5*time.Minute)) {
			h.frames[0] = snapshot{}
			h.frames = h.frames[1:]
		}
		if err == nil && len(samples) > 0 {
			h.frames = append(h.frames, snapshot{start, samples})
		}
		h.Unlock()
		if delay := retry.finish(log.Default(), instance, p.stage, time.Now(), err); delay > 0 {
			// Keep the deepest failed probe pending across intervening connection errors.
			stage := p.stage
			if p.retryStage == "statement_digests" || (stage == "global_status" && p.retryStage != "") {
				stage = p.retryStage
			}
			p = sampler{retryStage: stage}
			time.Sleep(delay)
			continue
		}
		delay := interval - time.Since(start)
		if delay <= 0 {
			delay = interval
		}
		time.Sleep(delay)
	}
}

func collect(ctx context.Context, db *sql.DB) ([]sample, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sample
	for rows.Next() {
		var s sample
		if err := rows.Scan(&s.blocker, &s.waiter, &s.thread, &s.event, &s.lock, &s.blockingSQL, &s.waitingSQL); err != nil {
			return nil, err
		}
		s.blockingSQL = short(s.blockingSQL)
		s.waitingSQL = short(s.waitingSQL)
		out = append(out, s)
	}
	return out, rows.Err()
}

func short(sql string) string {
	r := []rune(strings.Join(strings.Fields(sql), " "))
	if len(r) > 160 {
		return string(r[:159]) + "…"
	}
	return string(r)
}

func Report(instance interface{}) string {
	if targets == nil {
		return ""
	}
	h := targets[fmt.Sprint(instance)]
	if h == nil {
		return "未配置该实例的采集地址"
	}
	return h.report(time.Now())
}

func (h *history) report(now time.Time) string {
	h.RLock()
	defer h.RUnlock()
	best := map[key]sample{}
	for _, frame := range h.frames {
		if !frame.at.After(now.Add(-5 * time.Minute)) {
			continue
		}
		for _, s := range frame.samples {
			prev, ok := best[s.key]
			if !ok || s.ms >= prev.ms {
				if ok && s.blockingSQL == "未捕获" {
					s.blockingSQL = prev.blockingSQL
				}
				if ok && s.waitingSQL == "未捕获" {
					s.waitingSQL = prev.waitingSQL
				}
				best[s.key] = s
			}
		}
	}
	var top []sample
	for _, s := range best {
		top = append(top, s)
	}
	sort.Slice(top, func(i, j int) bool {
		a, b := top[i], top[j]
		if a.ms != b.ms {
			return a.ms > b.ms
		}
		if a.blocker != b.blocker {
			return a.blocker < b.blocker
		}
		if a.waiter != b.waiter {
			return a.waiter < b.waiter
		}
		return a.event < b.event
	})
	var lines []string
	if summary := h.summary(now); summary != "" {
		lines = append(lines, summary)
	}
	if h.failed {
		lines = append(lines, "采集暂不可用，历史样本可能不完整")
	}
	if len(top) == 0 && !h.failed {
		lines = append(lines, "未采到阻塞关系，短暂等待可能已结束")
	}
	if len(top) > 3 {
		top = top[:3]
	}
	for _, s := range top {
		fmtWait := fmt.Sprintf("至少 %d ms", s.ms)
		if s.ms == 0 {
			fmtWait = "仅一次采样，时长未知"
		}
		lines = append(lines, fmt.Sprintf("阻塞事务 %s → 等待事务 %s，观测等待：%s\n阻塞 SQL（候选）：%s\n等待 SQL：%s", s.blocker, s.waiter, fmtWait, s.blockingSQL, s.waitingSQL))
	}
	return strings.Join(lines, "\n")
}

type point struct {
	at time.Time
	counters
}

func (h *history) record(now time.Time, c counters) {
	if n := len(h.stats); n > 0 {
		last := h.stats[n-1]
		if c.waits < last.waits || c.ms < last.ms {
			h.stats = nil
		}
	}
	h.stats = append(h.stats, point{now, c})
	for len(h.stats) > 1 && now.Sub(h.stats[0].at) > 5*time.Minute {
		h.stats = h.stats[1:]
	}
}

func (h *history) summary(now time.Time) string {
	if len(h.stats) == 0 {
		return ""
	}
	last := h.stats[len(h.stats)-1]
	if now.Sub(last.at) > 5*time.Second {
		return ""
	}
	first := h.stats[0]
	n := last.waits - first.waits
	ms := last.ms - first.ms
	avg := "—"
	if n > 0 {
		avg = fmt.Sprintf("%.1f ms/次", float64(ms)/float64(n))
	}
	return fmt.Sprintf("近 %d 秒计数器增量：等待 %d 次，累计 %d ms，平均 %s\n当前等待 %d 个", int(last.at.Sub(first.at).Seconds()), n, ms, avg, last.current)
}
