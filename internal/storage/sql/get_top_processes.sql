SELECT pid, comm, service_name, cgroup_path, cgroup_id, direction, bytes, packets, protocol, timestamp
FROM process_bandwidth
WHERE timestamp >= ?
ORDER BY timestamp DESC
LIMIT 100;
