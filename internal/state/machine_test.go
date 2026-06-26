package state

import (
	"testing"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestDefaultMachine_UpToDownTransition(t *testing.T) {
	m := NewDefaultMachine(3, 2)

	change, ok := m.Update("svc1", true)
	if ok {
		t.Fatalf("unexpected transition on first success: %+v", change)
	}
	if m.GetState("svc1") != models.StateUNKNOWN {
		t.Errorf("expected UNKNOWN after 1 success, got %s", m.GetState("svc1"))
	}

	change, ok = m.Update("svc1", true)
	if !ok {
		t.Fatal("expected transition to UP")
	}
	if change.To != models.StateUP {
		t.Errorf("expected UP, got %s", change.To)
	}

	m.Update("svc1", false)
	m.Update("svc1", false)
	change, ok = m.Update("svc1", false)
	if !ok {
		t.Fatal("expected transition to DOWN")
	}
	if change.To != models.StateDOWN {
		t.Errorf("expected DOWN, got %s", change.To)
	}
	if change.From != models.StateUP {
		t.Errorf("expected From UP, got %s", change.From)
	}
}

func TestDefaultMachine_DownToUpTransition(t *testing.T) {
	m := NewDefaultMachine(3, 2)

	m.Update("svc2", false)
	m.Update("svc2", false)
	m.Update("svc2", false)

	if m.GetState("svc2") != models.StateDOWN {
		t.Fatalf("expected DOWN state")
	}

	m.Update("svc2", true)
	change, ok := m.Update("svc2", true)
	if !ok {
		t.Fatal("expected transition to UP")
	}
	if change.To != models.StateUP {
		t.Errorf("expected UP, got %s", change.To)
	}
}

func TestDefaultMachine_NoFlapping(t *testing.T) {
	m := NewDefaultMachine(3, 2)

	m.Update("svc3", true)
	m.Update("svc3", true)

	change, ok := m.Update("svc3", false)
	if ok {
		t.Fatalf("unexpected transition on single failure: %+v", change)
	}
	if m.GetState("svc3") != models.StateUP {
		t.Errorf("expected UP after 1 failure, got %s", m.GetState("svc3"))
	}

	change, ok = m.Update("svc3", true)
	if ok {
		t.Fatalf("unexpected transition after recovery: %+v", change)
	}
	if m.GetState("svc3") != models.StateUP {
		t.Errorf("expected UP, got %s", m.GetState("svc3"))
	}
}

func TestDefaultMachine_ConcurrentAccess(t *testing.T) {
	m := NewDefaultMachine(3, 2)

	m.Update("concurrent", true)
	m.Update("concurrent", true)

	done := make(chan bool, 100)
	for i := 0; i < 100; i++ {
		go func(success bool) {
			m.Update("concurrent", success)
			done <- true
		}(i%2 == 0)
	}

	for i := 0; i < 100; i++ {
		<-done
	}

	state := m.GetState("concurrent")
	if state != models.StateUP && state != models.StateDOWN {
		t.Errorf("unexpected state after concurrent access: %s", state)
	}
}
