package alerts

import (
	"errors"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

type mockNotifier struct {
	messages []models.AlertMessage
	failNext bool
}

func (m *mockNotifier) Notify(message models.AlertMessage) error {
	if m.failNext {
		return errors.New("mock notifier failure")
	}
	m.messages = append(m.messages, message)
	return nil
}

func TestManager_Dispatch(t *testing.T) {
	mock := &mockNotifier{}
	mgr := NewManager(300, mock)

	change := models.StateChange{
		Target:    "svc1",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
		Reason:    "timeout",
	}

	if err := mgr.Dispatch(change); err != nil {
		t.Fatalf("dispatch: %v", err)
	}

	if len(mock.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(mock.messages))
	}
	if mock.messages[0].Target != "svc1" {
		t.Errorf("expected target svc1, got %s", mock.messages[0].Target)
	}
}

func TestManager_Dispatch_Cooldown(t *testing.T) {
	mock := &mockNotifier{}
	mgr := NewManager(300, mock)

	change := models.StateChange{
		Target:    "svc1",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
		Reason:    "timeout",
	}

	_ = mgr.Dispatch(change)
	_ = mgr.Dispatch(change)

	if len(mock.messages) != 1 {
		t.Errorf("expected 1 message (cooldown should throttle), got %d", len(mock.messages))
	}
}

func TestManager_Dispatch_NotifierError(t *testing.T) {
	mock := &mockNotifier{failNext: true}
	mgr := NewManager(300, mock)

	change := models.StateChange{
		Target:    "svc1",
		From:      models.StateUP,
		To:        models.StateDOWN,
		Timestamp: time.Now(),
	}

	err := mgr.Dispatch(change)
	if err == nil {
		t.Error("expected error from failing notifier")
	}
}
