SELECT target_name, to_state, timestamp, reason
FROM state_changes
WHERE id IN (
    SELECT MAX(id) FROM state_changes GROUP BY target_name
);
