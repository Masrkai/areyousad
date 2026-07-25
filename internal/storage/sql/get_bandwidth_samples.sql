SELECT iface, ifindex, direction, bytes, packets, timestamp
FROM bandwidth_samples
WHERE iface = ? AND timestamp >= ?
ORDER BY timestamp ASC;
