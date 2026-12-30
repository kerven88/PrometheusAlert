-- MySQL 8.4 may report the next event ID for a lock. Prefer the
-- preceding statement spanning that boundary over a later command.
SELECT w.BLOCKING_ENGINE_TRANSACTION_ID, w.REQUESTING_ENGINE_TRANSACTION_ID,
       w.REQUESTING_THREAD_ID, w.REQUESTING_EVENT_ID,
       w.REQUESTING_ENGINE_LOCK_ID,
       COALESCE(h.digest_text, b.digest_text, '未捕获'),
       COALESCE(r.digest_text, '未捕获')
FROM performance_schema.data_lock_waits w
LEFT JOIN performance_schema.events_statements_current r
  ON r.thread_id = w.requesting_thread_id AND r.end_event_id IS NULL
LEFT JOIN performance_schema.events_statements_current b
  ON b.thread_id = w.blocking_thread_id AND b.event_id <= w.blocking_event_id
 AND (b.end_event_id IS NULL OR b.end_event_id + 1 >= w.blocking_event_id)
LEFT JOIN performance_schema.events_statements_history h
  ON h.thread_id = w.blocking_thread_id AND h.event_id < w.blocking_event_id
 AND h.end_event_id + 1 >= w.blocking_event_id
WHERE w.engine = 'INNODB'
LIMIT 32
