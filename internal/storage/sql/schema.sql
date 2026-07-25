CREATE TABLE IF NOT EXISTS probe_results (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	target_name TEXT NOT NULL,
	success BOOLEAN NOT NULL,
	latency_ms INTEGER,
	error_message TEXT,
	status_code INTEGER,
	dns_resolved BOOLEAN,
	timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS state_changes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	target_name TEXT NOT NULL,
	from_state TEXT NOT NULL,
	to_state TEXT NOT NULL,
	reason TEXT,
	timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS anchor_checks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	anchor_ip TEXT NOT NULL,
	success BOOLEAN NOT NULL,
	latency_ms INTEGER,
	timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Bandwidth monitoring tables
CREATE TABLE IF NOT EXISTS bandwidth_samples (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	iface TEXT NOT NULL,
	ifindex INTEGER NOT NULL,
	direction TEXT NOT NULL, -- 'rx' or 'tx'
	bytes INTEGER NOT NULL,
	packets INTEGER NOT NULL,
	timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_bandwidth_samples_iface_ts ON bandwidth_samples(iface, timestamp);
CREATE INDEX IF NOT EXISTS idx_bandwidth_samples_ts ON bandwidth_samples(timestamp);

CREATE TABLE IF NOT EXISTS bandwidth_1min (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	iface TEXT NOT NULL,
	ifindex INTEGER NOT NULL,
	direction TEXT NOT NULL,
	bytes_sum INTEGER NOT NULL,
	packets_sum INTEGER NOT NULL,
	sample_count INTEGER NOT NULL,
	bucket_ts DATETIME NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_bandwidth_1min_bucket ON bandwidth_1min(bucket_ts, iface, direction);

CREATE TABLE IF NOT EXISTS bandwidth_1hr (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	iface TEXT NOT NULL,
	ifindex INTEGER NOT NULL,
	direction TEXT NOT NULL,
	bytes_sum INTEGER NOT NULL,
	packets_sum INTEGER NOT NULL,
	sample_count INTEGER NOT NULL,
	bucket_ts DATETIME NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_bandwidth_1hr_bucket ON bandwidth_1hr(bucket_ts, iface, direction);

CREATE TABLE IF NOT EXISTS process_bandwidth (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	pid INTEGER NOT NULL,
	comm TEXT NOT NULL,
	service_name TEXT NOT NULL DEFAULT '',
	cgroup_path TEXT NOT NULL DEFAULT '',
	cgroup_id INTEGER NOT NULL DEFAULT 0,
	direction TEXT NOT NULL,
	bytes INTEGER NOT NULL,
	packets INTEGER NOT NULL DEFAULT 0,
	protocol TEXT NOT NULL DEFAULT 'tcp',
	timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_process_bandwidth_pid_ts ON process_bandwidth(pid, timestamp);
CREATE INDEX IF NOT EXISTS idx_process_bandwidth_svc_ts ON process_bandwidth(service_name, timestamp);

CREATE TABLE IF NOT EXISTS interface_meta (
	iface TEXT PRIMARY KEY,
	ifindex INTEGER NOT NULL,
	type TEXT NOT NULL, -- 'ethernet', 'wifi', 'other'
	ssid TEXT,
	bssid TEXT,
	signal_dbm INTEGER,
	last_seen DATETIME DEFAULT CURRENT_TIMESTAMP
);