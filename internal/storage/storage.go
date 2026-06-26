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

// SQLiteStore implements Store using modernc.org/sqlite (pure Go, Turso-compatible).
type SQLiteStore struct {
	db     *sql.DB
	buffer *ringBuffer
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

	store := &SQLiteStore{
		db:     db,
		buffer: newRingBuffer(100),
	}

	if err := store.initSchema(); err != nil {
		return nil, fmt.Errorf("init schema: %w", err)
	}

	return store, nil
}

func (s *SQLiteStore) initSchema() error {
	schema := `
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
`
	_, err := s.db.Exec(schema)
	return err
}

// InsertResult adds a probe result to the in-memory buffer.
// If the buffer reaches capacity, it triggers an automatic flush.
func (s *SQLiteStore) InsertResult(ctx context.Context, result models.ProbeResult) error {
	if s.buffer.add(result) {
		return s.Flush(ctx)
	}
	return nil
}

// InsertStateChange writes a state transition directly to the database.
func (s *SQLiteStore) InsertStateChange(ctx context.Context, change models.StateChange) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO state_changes (target_name, from_state, to_state, reason, timestamp) VALUES (?, ?, ?, ?, ?)`,
		change.Target, string(change.From), string(change.To), change.Reason, change.Timestamp,
	)
	if err != nil {
		return fmt.Errorf("insert state change: %w", err)
	}
	return nil
}

// Flush persists all buffered probe results to the database.
func (s *SQLiteStore) Flush(ctx context.Context) error {
	items := s.buffer.drain()
	if len(items) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO probe_results (target_name, success, latency_ms, error_message, status_code, dns_resolved, timestamp) VALUES (?, ?, ?, ?, ?, ?, ?)`,
	)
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
