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
	Close() error
	WriteWaybarStatus(states map[string]models.State) error
}

// ringBuffer holds ProbeResults in memory before batch flush.
type ringBuffer struct {
	mu       sync.Mutex
	items    []models.ProbeResult
	capacity int
}

func newRingBuffer(capacity int) *ringBuffer {
	return &ringBuffer{
		items:    make([]models.ProbeResult, 0, capacity),
		capacity: capacity,
	}
}

func (rb *ringBuffer) add(item models.ProbeResult) bool {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.items = append(rb.items, item)
	return len(rb.items) >= rb.capacity
}

func (rb *ringBuffer) drain() []models.ProbeResult {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	items := rb.items
	rb.items = make([]models.ProbeResult, 0, rb.capacity)
	return items
}

// bandwidthRingBuffer holds BandwidthSamples in memory before batch flush.
type bandwidthRingBuffer struct {
	mu       sync.Mutex
	items    []models.BandwidthSample
	capacity int
}

func newBandwidthRingBuffer(capacity int) *bandwidthRingBuffer {
	return &bandwidthRingBuffer{
		items:    make([]models.BandwidthSample, 0, capacity),
		capacity: capacity,
	}
}

func (rb *bandwidthRingBuffer) add(item models.BandwidthSample) bool {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.items = append(rb.items, item)
	return len(rb.items) >= rb.capacity
}

func (rb *bandwidthRingBuffer) drain() []models.BandwidthSample {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	items := rb.items
	rb.items = make([]models.BandwidthSample, 0, rb.capacity)
	return items
}

// processRingBuffer holds ProcessBandwidth in memory before batch flush.
type processRingBuffer struct {
	mu       sync.Mutex
	items    []models.ProcessBandwidth
	capacity int
}

func newProcessRingBuffer(capacity int) *processRingBuffer {
	return &processRingBuffer{
		items:    make([]models.ProcessBandwidth, 0, capacity),
		capacity: capacity,
	}
}

func (rb *processRingBuffer) add(item models.ProcessBandwidth) bool {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.items = append(rb.items, item)
	return len(rb.items) >= rb.capacity
}

func (rb *processRingBuffer) drain() []models.ProcessBandwidth {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	items := rb.items
	rb.items = make([]models.ProcessBandwidth, 0, rb.capacity)
	return items
}

// SQLiteStore implements Store using modernc.org/sqlite (pure Go, Turso-compatible).
type SQLiteStore struct {
	db                     *sql.DB
	buffer                 *ringBuffer
	bwBuffer               *bandwidthRingBuffer
	procBuffer             *processRingBuffer
	insertBandwidthSQL     string
	insertProcessBWSQL     string
	upsertInterfaceMetaSQL string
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

	store := &SQLiteStore{
		db:         db,
		buffer:     newRingBuffer(100),
		bwBuffer:   newBandwidthRingBuffer(1000),
		procBuffer: newProcessRingBuffer(1000),
	}

	if err := store.initSchema(); err != nil {
		return nil, fmt.Errorf("init schema: %w", err)
	}

	// Load SQL statements
	store.insertBandwidthSQL = `INSERT INTO bandwidth_samples (iface, ifindex, direction, bytes, packets, timestamp) VALUES (?, ?, ?, ?, ?, ?)`
	store.insertProcessBWSQL = `INSERT INTO process_bandwidth (pid, comm, iface, ifindex, direction, bytes, protocol, timestamp) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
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
			item.PID, item.Comm, item.Interface, item.IfIndex, dir, item.Bytes, item.Protocol, item.Timestamp,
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
	return writeFileAtomic("/tmp/areyousad_status.json", []byte(content))
}

// Close flushes any remaining buffered data and closes the database connection.
func (s *SQLiteStore) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_ = s.Flush(ctx)
	return s.db.Close()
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
