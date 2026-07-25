package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestSQLiteStore_InsertAndFlush(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	result := models.ProbeResult{
		TargetName:  "test-svc",
		Success:     true,
		Latency:     50 * time.Millisecond,
		Timestamp:   time.Now(),
		DNSResolved: true,
		StatusCode:  200,
	}

	if err := store.InsertResult(ctx, result); err != nil {
		t.Fatalf("insert result: %v", err)
	}

	if err := store.Flush(ctx); err != nil {
		t.Fatalf("flush: %v", err)
	}
}

func TestSQLiteStore_StateChange(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	change := models.StateChange{
		Target:    "test-svc",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
		Reason:    "3 consecutive failures",
	}

	if err := store.InsertStateChange(ctx, change); err != nil {
		t.Fatalf("insert state change: %v", err)
	}
}

func TestSQLiteStore_WriteWaybarStatus(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	statusPath := filepath.Join(tmpDir, "areyousad_status.json")

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	store.waybarPath = statusPath

	states := map[string]models.State{
		"svc1": models.StateUP,
		"svc2": models.StateUP,
		"svc3": models.StateDOWN,
	}

	if err := store.WriteWaybarStatus(states); err != nil {
		t.Fatalf("write waybar status: %v", err)
	}

	data, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatalf("read waybar status: %v", err)
	}

	content := string(data)
	if content == "" {
		t.Error("expected non-empty waybar status file")
	}
}
