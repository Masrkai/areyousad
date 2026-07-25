INSERT INTO bandwidth_1hr (iface, ifindex, direction, bytes_sum, packets_sum, sample_count, bucket_ts)
SELECT 
    iface, 
    ifindex, 
    direction, 
    SUM(bytes_sum) as bytes_sum, 
    SUM(packets_sum) as packets_sum, 
    SUM(sample_count) as sample_count,
    datetime(strftime('%Y-%m-%d %H:00:00', bucket_ts)) as bucket_ts
FROM bandwidth_1min
WHERE bucket_ts < datetime('now', '-1 hour')
GROUP BY iface, direction, bucket_ts
ON CONFLICT(bucket_ts, iface, direction) DO UPDATE SET
    bytes_sum = bandwidth_1hr.bytes_sum + excluded.bytes_sum,
    packets_sum = bandwidth_1hr.packets_sum + excluded.packets_sum,
    sample_count = bandwidth_1hr.sample_count + excluded.sample_count;
