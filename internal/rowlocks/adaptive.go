package rowlocks

import (
	"context"
	"database/sql"
	"time"
)

const fast = 100 * time.Millisecond

type counters struct{ waits, ms, current uint64 }
type sampler struct {
	stage, retryStage               string
	last                            *counters
	checkAt, until, limit, cooldown time.Time
	active                          map[key]sample
}

func (p *sampler) update(now time.Time, c counters) {
	busy := c.current > 0
	if old := p.last; old != nil {
		busy = busy || (c.waits >= old.waits && c.waits-old.waits >= 5) || (c.ms >= old.ms && c.ms-old.ms >= 100)
	}
	p.last = &c
	p.checkAt = now.Add(time.Second)
	if !p.limit.IsZero() && p.until.Equal(p.limit) && !now.Before(p.limit) {
		p.cooldown = p.limit.Add(time.Minute)
		p.limit = time.Time{}
	}
	if !busy || now.Before(p.cooldown) {
		return
	}
	if !now.Before(p.until) {
		p.limit = now.Add(120 * time.Second)
	}
	p.until = now.Add(30 * time.Second)
	if p.until.After(p.limit) {
		p.until = p.limit
	}
}

func readCounters(ctx context.Context, db *sql.DB) (c counters, err error) {
	err = db.QueryRowContext(ctx, `SELECT
 MAX(IF(VARIABLE_NAME='Innodb_row_lock_waits',VARIABLE_VALUE,NULL)),
 MAX(IF(VARIABLE_NAME='Innodb_row_lock_time',VARIABLE_VALUE,NULL)),
 MAX(IF(VARIABLE_NAME='Innodb_row_lock_current_waits',VARIABLE_VALUE,NULL))
 FROM performance_schema.global_status
 WHERE VARIABLE_NAME IN ('Innodb_row_lock_waits','Innodb_row_lock_time','Innodb_row_lock_current_waits')`).Scan(&c.waits, &c.ms, &c.current)
	return
}

const edges = `SELECT BLOCKING_ENGINE_TRANSACTION_ID, REQUESTING_ENGINE_TRANSACTION_ID,
 REQUESTING_THREAD_ID, REQUESTING_EVENT_ID, REQUESTING_ENGINE_LOCK_ID
 FROM performance_schema.data_lock_waits WHERE ENGINE='INNODB' LIMIT 32`

func (p *sampler) poll(db *sql.DB, now time.Time) ([]sample, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if !now.Before(p.checkAt) {
		p.stage = "global_status"
		c, err := readCounters(ctx, db)
		if err != nil {
			return nil, time.Second, err
		}
		p.update(now, c)
	}
	interval := time.Second
	if now.Before(p.until) {
		interval = fast
	} else if p.last.current == 0 && p.retryStage != "data_lock_waits" && p.retryStage != "statement_digests" {
		p.active = nil
		return nil, interval, nil
	}
	p.stage = "data_lock_waits"
	rows, err := db.QueryContext(ctx, edges)
	if err != nil {
		return nil, time.Second, err
	}
	defer rows.Close()
	next := make(map[key]sample)
	needSQL := false
	for rows.Next() {
		var k key
		if err := rows.Scan(&k.blocker, &k.waiter, &k.thread, &k.event, &k.lock); err != nil {
			return nil, time.Second, err
		}
		s, ok := p.active[k]
		if !ok {
			s = sample{key: k, blockingSQL: "未捕获", waitingSQL: "未捕获"}
			needSQL = true
		} else {
			// End at the start of this probe, excluding the first probe's round trip.
			s.ms = now.Sub(s.first).Milliseconds()
		}
		next[k] = s
	}
	if err := rows.Err(); err != nil {
		return nil, time.Second, err
	}
	observed := time.Now()
	// Recheck a failed detail query even if the original lock has cleared.
	if needSQL || p.retryStage == "statement_digests" {
		p.stage = "statement_digests"
		details, err := collect(ctx, db)
		if err != nil {
			return nil, time.Second, err
		}
		for _, d := range details {
			if s, ok := next[d.key]; ok && s.first.IsZero() {
				next[d.key] = d
			}
		}
	}
	var out []sample
	for k, s := range next {
		if s.first.IsZero() {
			s.first = observed
			next[k] = s
		}
		out = append(out, s)
	}
	p.retryStage = ""
	p.active = next
	return out, interval, nil
}
