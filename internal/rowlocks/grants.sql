GRANT SELECT ON performance_schema.global_status TO 'promalert_monitor'@'172.31.0.0/16';
GRANT SELECT ON performance_schema.data_lock_waits TO 'promalert_monitor'@'172.31.0.0/16';
GRANT SELECT ON performance_schema.events_statements_current TO 'promalert_monitor'@'172.31.0.0/16';
GRANT SELECT ON performance_schema.events_statements_history TO 'promalert_monitor'@'172.31.0.0/16';
