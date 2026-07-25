DELETE FROM bandwidth_samples WHERE timestamp < datetime('now', '-1 hour');
DELETE FROM probe_results WHERE timestamp < datetime('now', '-7 days');
DELETE FROM bandwidth_1min WHERE bucket_ts < datetime('now', '-7 days');
DELETE FROM process_bandwidth WHERE timestamp < datetime('now', '-24 hours');
DELETE FROM state_changes WHERE timestamp < datetime('now', '-90 days');
DELETE FROM bandwidth_1hr WHERE bucket_ts < datetime('now', '-90 days');
