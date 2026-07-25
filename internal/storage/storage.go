package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Masrkai/areyousad/pkg/models"
)

// Store defines the contract for persistence operations.
type Store interface {
	InsertResult(ctx context.Context, result models.ProbeResult) error
	InsertStateChange(ctx context.Context, change models.StateChange) error
	InsertBandwidthSample(ctx context.Context, sample models.BandwidthSample) error
	InsertProcessBandwidth(ctx context.Context, pb models.ProcessBandwidth) error
	UpsertInterfaceMeta(ctx context.Context, meta models.InterfaceInfo) error
	Flush(ctx context.Context) error
	AggregateAndCleanup(ctx context.Context) error
	Close() error
	WriteWaybarStatus(states map[string]models.State) error
	GetLatestStates(ctx context.Context) (map[string]models.State, error)
	GetBandwidthSamples(ctx context.Context, iface string, since time.Time) ([]models.BandwidthSample, error)
	GetInterfaceMeta(ctx context.Context) ([]models.InterfaceInfo, error)
	GetTopProcesses(ctx context.Context, since time.Time) ([]models.ProcessBandwidth, error)
}

// ringBuffer holds items in memory before batch flush.
type ringBuffer[T any] struct {
	mu       sync.Mutex
	items    []T
	capacity int
}

func newRingBuffer[T any](capacity int) *ringBuffer[T] {
	return &ringBuffer[T]{
		items:    make([]T, 0, capacity),
		capacity: capacity,
	}
}

func (rb *ringBuffer[T]) add(item T) bool {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.items = append(rb.items, item)
	return len(rb.items) >= rb.capacity
}

func (rb *ringBuffer[T]) drain() []T {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	items := rb.items
	rb.items = make([]T, 0, rb.capacity)
	return items
}

// SQLiteStore implements Store using modernc.org/sqlite (pure Go, Turso-compatible).
type SQLiteStore struct {
	db                     *sql.DB
	buffer                 *ringBuffer[models.ProbeResult]
	bwBuffer               *ringBuffer[models.BandwidthSample]
	procBuffer             *ringBuffer[models.ProcessBandwidth]
	insertBandwidthSQL     string
	insertProcessBWSQL     string
	upsertInterfaceMetaSQL string
	waybarPath             string
}

// NewSQLiteStore opens a connection to a local SQLite database and initializes schema.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping sqlite db: %w", err)
	}

	// Enable WAL mode for better concurrency
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return nil, fmt.Errorf("enable WAL mode: %w", err)
	}
	// Busy timeout so concurrent writers retry instead of returning SQLITE_BUSY
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return nil, fmt.Errorf("set busy timeout: %w", err)
	}

	store := &SQLiteStore{
		db:         db,
		buffer:     newRingBuffer[models.ProbeResult](100),
		bwBuffer:   newRingBuffer[models.BandwidthSample](1000),
		procBuffer: newRingBuffer[models.ProcessBandwidth](1000),
		waybarPath: "/tmp/areyousad_status.json",
	}

	if err := store.initSchema(); err != nil {
		return nil, fmt.Errorf("init schema: %w", err)
	}

	// Load SQL statements
	store.insertBandwidthSQL = `INSERT INTO bandwidth_samples (iface, ifindex, direction, bytes, packets, timestamp) VALUES (?, ?, ?, ?, ?, ?)`
	store.insertProcessBWSQL = `INSERT INTO process_bandwidth (pid, comm, service_name, cgroup_path, cgroup_id, direction, bytes, packets, protocol, timestamp) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	store.upsertInterfaceMetaSQL = `INSERT INTO interface_meta (iface, ifindex, type, ssid, bssid, signal_dbm, last_seen) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(iface) DO UPDATE SET ifindex=excluded.ifindex, type=excluded.type, ssid=excluded.ssid, bssid=excluded.bssid, signal_dbm=excluded.signal_dbm, last_seen=excluded.last_seen`

	return store, nil
}

func (s *SQLiteStore) initSchema() error {
	_, err := s.db.Exec(schemaSQL)
	return err
}

// InsertResult adds a probe result to the in-memory buffer.
func (s *SQLiteStore) InsertResult(ctx context.Context, result models.ProbeResult) error {
	if s.buffer.add(result) {
		return s.Flush(ctx)
	}
	return nil
}

// InsertStateChange writes a state transition directly to the database.
func (s *SQLiteStore) InsertStateChange(ctx context.Context, change models.StateChange) error {
	_, err := s.db.ExecContext(ctx,
		insertStateChangeSQL,
		change.Target, string(change.From), string(change.To), change.Reason, change.Timestamp,
	)
	if err != nil {
		return fmt.Errorf("insert state change: %w", err)
	}
	return nil
}

// InsertBandwidthSample adds a bandwidth sample to the buffer.
func (s *SQLiteStore) InsertBandwidthSample(ctx context.Context, sample models.BandwidthSample) error {
	if s.bwBuffer.add(sample) {
		return s.flushBandwidth(ctx)
	}
	return nil
}

// InsertProcessBandwidth adds a process bandwidth record to the buffer.
func (s *SQLiteStore) InsertProcessBandwidth(ctx context.Context, pb models.ProcessBandwidth) error {
	if s.procBuffer.add(pb) {
		return s.flushProcessBandwidth(ctx)
	}
	return nil
}

// UpsertInterfaceMeta inserts or updates interface metadata.
func (s *SQLiteStore) UpsertInterfaceMeta(ctx context.Context, meta models.InterfaceInfo) error {
	_, err := s.db.ExecContext(ctx,
		s.upsertInterfaceMetaSQL,
		meta.Name, meta.IfIndex, meta.Type, meta.SSID, meta.BSSID, meta.SignalDBm, meta.LastSeen,
	)
	if err != nil {
		return fmt.Errorf("upsert interface meta: %w", err)
	}
	return nil
}

// Flush persists all buffered data to the database.
func (s *SQLiteStore) Flush(ctx context.Context) error {
	if err := s.flushProbeResults(ctx); err != nil {
		return err
	}
	if err := s.flushBandwidth(ctx); err != nil {
		return err
	}
	if err := s.flushProcessBandwidth(ctx); err != nil {
		return err
	}
	return nil
}

func (s *SQLiteStore) flushProbeResults(ctx context.Context) error {
	items := s.buffer.drain()
	if len(items) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, insertProbeResultSQL)
	if err != nil {
		return fmt.Errorf("prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, item := range items {
		latencyMs := int(item.Latency.Milliseconds())
		_, err := stmt.ExecContext(ctx,
			item.TargetName, item.Success, latencyMs, item.Error, item.StatusCode, item.DNSResolved, item.Timestamp,
		)
		if err != nil {
			return fmt.Errorf("insert probe result: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func (s *SQLiteStore) flushBandwidth(ctx context.Context) error {
	items := s.bwBuffer.drain()
	if len(items) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, s.insertBandwidthSQL)
	if err != nil {
		return fmt.Errorf("prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, item := range items {
		dir := "rx"
		if item.Direction == models.DirectionTx {
			dir = "tx"
		}
		_, err := stmt.ExecContext(ctx,
			item.Interface, item.IfIndex, dir, item.Bytes, item.Packets, item.Timestamp,
		)
		if err != nil {
			return fmt.Errorf("insert bandwidth sample: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func (s *SQLiteStore) flushProcessBandwidth(ctx context.Context) error {
	items := s.procBuffer.drain()
	if len(items) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, s.insertProcessBWSQL)
	if err != nil {
		return fmt.Errorf("prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, item := range items {
		dir := "rx"
		if item.Direction == models.DirectionTx {
			dir = "tx"
		}
		_, err := stmt.ExecContext(ctx,
			item.PID, item.Comm, item.ServiceName, item.CgroupPath, item.CgroupID, dir, item.Bytes, item.Packets, item.Protocol, item.Timestamp,
		)
		if err != nil {
			return fmt.Errorf("insert process bandwidth: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// SetWaybarPath overrides the default waybar status file path.
func (s *SQLiteStore) SetWaybarPath(path string) {
	s.waybarPath = path
}

// WriteWaybarStatus writes a JSON file for Waybar integration.
func (s *SQLiteStore) WriteWaybarStatus(states map[string]models.State) error {
	upCount, downCount := 0, 0
	for _, st := range states {
		if st == models.StateUP {
			upCount++
		} else if st == models.StateDOWN {
			downCount++
		}
	}

	className := "up"
	if downCount > 0 {
		className = "down"
	}

	content := fmt.Sprintf(`{"text": "UP:%d DOWN:%d", "class": "%s"}`+"\n", upCount, downCount, className)
	return writeFile(s.waybarPath, []byte(content))
}

// AggregateAndCleanup performs minute/hour rollups and retention cleanups.
func (s *SQLiteStore) AggregateAndCleanup(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx for aggregation: %w", err)
	}
	defer tx.Rollback()

	// 1. Rollup 1min
	if _, err = tx.ExecContext(ctx, aggregate1MinSQL); err != nil {
		return fmt.Errorf("rollup 1min: %w", err)
	}

	// 2. Rollup 1hr
	if _, err = tx.ExecContext(ctx, aggregate1HrSQL); err != nil {
		return fmt.Errorf("rollup 1hr: %w", err)
	}

	// 3. Retention cleanups
	if _, err = tx.ExecContext(ctx, cleanupRetentionSQL); err != nil {
		return fmt.Errorf("retention cleanup: %w", err)
	}

	return tx.Commit()
}

// Close flushes any remaining buffered data and closes the database connection.
func (s *SQLiteStore) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_ = s.Flush(ctx)
	return s.db.Close()
}

// GetLatestStates retrieves the latest state for each monitored target.
func (s *SQLiteStore) GetLatestStates(ctx context.Context) (map[string]models.State, error) {
	rows, err := s.db.QueryContext(ctx, getLatestStatesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	states := make(map[string]models.State)
	for rows.Next() {
		var target string
		var stateStr string
		var ts time.Time
		var reason string
		if err := rows.Scan(&target, &stateStr, &ts, &reason); err != nil {
			continue
		}
		states[target] = models.State(stateStr)
	}
	return states, nil
}

// GetBandwidthSamples retrieves bandwidth samples for an interface since a given time.
func (s *SQLiteStore) GetBandwidthSamples(ctx context.Context, iface string, since time.Time) ([]models.BandwidthSample, error) {
	rows, err := s.db.QueryContext(ctx, getBandwidthSamplesSQL, iface, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var samples []models.BandwidthSample
	for rows.Next() {
		var sample models.BandwidthSample
		var dir string
		if err := rows.Scan(&sample.Interface, &sample.IfIndex, &dir, &sample.Bytes, &sample.Packets, &sample.Timestamp); err != nil {
			continue
		}
		sample.Direction = models.Direction(dir)
		samples = append(samples, sample)
	}
	return samples, nil
}

// GetInterfaceMeta retrieves metadata for all discovered network interfaces.
func (s *SQLiteStore) GetInterfaceMeta(ctx context.Context) ([]models.InterfaceInfo, error) {
	rows, err := s.db.QueryContext(ctx, getInterfaceMetaSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var infos []models.InterfaceInfo
	for rows.Next() {
		var info models.InterfaceInfo
		var typeStr string
		if err := rows.Scan(&info.Name, &info.IfIndex, &typeStr, &info.SSID, &info.BSSID, &info.SignalDBm, &info.LastSeen); err != nil {
			continue
		}
		info.Type = models.InterfaceType(typeStr)
		infos = append(infos, info)
	}
	return infos, nil
}

// GetTopProcesses retrieves recent process bandwidth records.
func (s *SQLiteStore) GetTopProcesses(ctx context.Context, since time.Time) ([]models.ProcessBandwidth, error) {
	rows, err := s.db.QueryContext(ctx, getTopProcessesSQL, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pbs []models.ProcessBandwidth
	for rows.Next() {
		var pb models.ProcessBandwidth
		var dir string
		if err := rows.Scan(&pb.PID, &pb.Comm, &pb.ServiceName, &pb.CgroupPath, &pb.CgroupID, &dir, &pb.Bytes, &pb.Packets, &pb.Protocol, &pb.Timestamp); err != nil {
			continue
		}
		pb.Direction = models.Direction(dir)
		pbs = append(pbs, pb)
	}
	return pbs, nil
}

func writeFileAtomic(path string, data []byte) error {
	tmpPath := path + ".tmp"
	if err := writeFile(tmpPath, data); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func writeFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); cerr != nil && err == nil {
		err = cerr
	}
	return err
}
