INSERT INTO bandwidth_1min (iface, ifindex, direction, bytes_sum, packets_sum, sample_count, bucket_ts)
SELECT 
    iface, 
    ifindex, 
    direction, 
    SUM(bytes) as bytes_sum, 
    SUM(packets) as packets_sum, 
    COUNT(*) as sample_count,
    datetime(strftime('%Y-%m-%d %H:%M:00', timestamp)) as bucket_ts
FROM bandwidth_samples
WHERE timestamp < datetime('now', '-1 minute')
GROUP BY iface, direction, bucket_ts
ON CONFLICT(bucket_ts, iface, direction) DO UPDATE SET
    bytes_sum = bandwidth_1min.bytes_sum + excluded.bytes_sum,
    packets_sum = bandwidth_1min.packets_sum + excluded.packets_sum,
    sample_count = bandwidth_1min.sample_count + excluded.sample_count;
