package storage

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestSQLiteStore_Flush_EmptyBuffer(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	if err := store.Flush(context.Background()); err != nil {
		t.Errorf("flush empty buffer should not error: %v", err)
	}
}

func TestSQLiteStore_InsertResult_AutoFlushOnCapacity(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	for i := 0; i < 100; i++ {
		r := models.ProbeResult{
			TargetName:  "svc",
			Success:     true,
			Timestamp:   time.Now(),
			DNSResolved: true,
			StatusCode:  200,
		}
		if err := store.InsertResult(ctx, r); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	// 101st should trigger flush; verify DB has rows
	var count int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM probe_results").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count < 100 {
		t.Errorf("expected >=100 rows after auto-flush, got %d", count)
	}
}

func TestSQLiteStore_InsertStateChange_Direct(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	change := models.StateChange{
		Target:    "svc",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
		Reason:    "test",
	}
	if err := store.InsertStateChange(context.Background(), change); err != nil {
		t.Fatalf("insert state change: %v", err)
	}

	var count int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM state_changes").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 state change row, got %d", count)
	}
}

func TestSQLiteStore_Flush_ContextCanceled(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already canceled

	// Buffer something then flush with canceled context
	store.buffer.add(models.ProbeResult{TargetName: "svc", Success: true, Timestamp: time.Now()})
	if err := store.Flush(ctx); err != nil {
		// May error due to canceled context; that's acceptable
		t.Logf("flush with canceled ctx returned (acceptable): %v", err)
	}
}

func TestSQLiteStore_WriteWaybarStatus_Format(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	states := map[string]models.State{
		"svc1": models.StateUP,
		"svc2": models.StateUP,
		"svc3": models.StateDOWN,
	}
	if err := store.WriteWaybarStatus(states); err != nil {
		t.Fatalf("write waybar: %v", err)
	}

	data, err := os.ReadFile("/tmp/areyousad_status.json")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	content := string(data)
	if content == "" {
		t.Error("expected non-empty content")
	}
	if !contains(content, "UP:2 DOWN:1") {
		t.Errorf("expected UP:2 DOWN:1 in %q", content)
	}
}

func TestSQLiteStore_Close_FlushesBuffered(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	// Add less than capacity so it stays buffered
	store.buffer.add(models.ProbeResult{TargetName: "svc", Success: true, Timestamp: time.Now()})

	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Reopen to verify data persisted
	store2, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer store2.Close()

	var count int
	if err := store2.db.QueryRow("SELECT COUNT(*) FROM probe_results").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 row after close flush, got %d", count)
	}
}

func TestWriteFileAtomic_PermissionError(t *testing.T) {
	// Try writing to a path under a non-existent directory with no permission
	// Use /proc/should-not-write which is read-only
	err := writeFileAtomic("/proc/cannot_write_here/test.json", []byte("{}"))
	if err == nil {
		t.Error("expected error writing to /proc")
	}
}

func TestSQLiteStore_NewSQLiteStore_InvalidPath(t *testing.T) {
	_, err := NewSQLiteStore("/nonexistent/dir/db.sqlite")
	if err == nil {
		t.Error("expected error for invalid DB path")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

var _ = sql.ErrNoRows
