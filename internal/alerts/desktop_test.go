package alerts

import (
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestDesktopNotifier_Notify(t *testing.T) {
	notifier := NewDesktopNotifier()

	msg := models.AlertMessage{
		Target:    "test-service",
		State:     models.StateDOWN,
		Timestamp: time.Now(),
		Details:   "connection timeout",
	}

	err := notifier.Notify(msg)
	if err != nil {
		t.Logf("notify-send not available (expected in headless env): %v", err)
	}
}

func TestDesktopNotifier_NotifyRecovery(t *testing.T) {
	notifier := NewDesktopNotifier()

	msg := models.AlertMessage{
		Target:    "test-service",
		State:     models.StateUP,
		Timestamp: time.Now(),
		Details:   "recovered",
	}

	err := notifier.Notify(msg)
	if err != nil {
		t.Logf("notify-send not available (expected in headless env): %v", err)
	}
}
