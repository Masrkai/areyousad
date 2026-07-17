package alerts

import (
	"errors"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestManager_ResetCooldown(t *testing.T) {
	mock := &mockNotifierFail{}
	mgr := NewManager(300, mock)

	change := models.StateChange{
		Target:    "svc1",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
	}

	// First dispatch should fail (notifier fails)
	if err := mgr.Dispatch(change); err == nil {
		t.Error("expected error from failing notifier")
	}

	// Reset cooldown and dispatch again - should still fail but cooldown cleared
	mgr.ResetCooldown("svc1", models.StateDOWN)
	if err := mgr.Dispatch(change); err == nil {
		t.Error("expected error from failing notifier after reset")
	}
}

func TestManager_Dispatch_NoNotifiers(t *testing.T) {
	mgr := NewManager(300)
	change := models.StateChange{
		Target:    "svc1",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
	}
	if err := mgr.Dispatch(change); err != nil {
		t.Errorf("dispatch with no notifiers should not error: %v", err)
	}
}

func TestManager_Dispatch_MultipleNotifiersOneFails(t *testing.T) {
	good := &mockNotifierCapture{}
	bad := &mockNotifierFail{}
	mgr := NewManager(300, good, bad)

	change := models.StateChange{
		Target:    "svc1",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
	}

	if err := mgr.Dispatch(change); err == nil {
		t.Error("expected error since one notifier fails")
	}

	// Good notifier should still have received the message
	if len(good.messages) != 1 {
		t.Errorf("expected good notifier to receive message, got %d", len(good.messages))
	}
}

func TestManager_NewManager_DefaultCooldown(t *testing.T) {
	mgr := NewManager(0)
	if mgr.cooldown != 300*time.Second {
		t.Errorf("expected default cooldown 300s, got %v", mgr.cooldown)
	}
}

type mockNotifierFail struct{}

func (m *mockNotifierFail) Notify(message models.AlertMessage) error {
	return errors.New("notifier failure")
}

type mockNotifierCapture struct {
	messages []models.AlertMessage
}

func (m *mockNotifierCapture) Notify(message models.AlertMessage) error {
	m.messages = append(m.messages, message)
	return nil
}
