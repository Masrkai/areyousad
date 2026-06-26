package alerts

import (
	"fmt"
	"sync"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

// Manager coordinates alert dispatch with cooldown throttling.
type Manager struct {
	mu        sync.RWMutex
	notifiers []Notifier
	cooldowns map[string]time.Time
	cooldown  time.Duration
}

// NewManager creates an alert manager with the specified cooldown period.
func NewManager(cooldownSec int, notifiers ...Notifier) *Manager {
	if cooldownSec <= 0 {
		cooldownSec = 300
	}
	return &Manager{
		notifiers: notifiers,
		cooldowns: make(map[string]time.Time),
		cooldown:  time.Duration(cooldownSec) * time.Second,
	}
}

// Dispatch sends alerts for a state change if the target is not on cooldown.
func (m *Manager) Dispatch(change models.StateChange) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := fmt.Sprintf("%s-%s", change.Target, change.To)
	if last, ok := m.cooldowns[key]; ok && time.Since(last) < m.cooldown {
		return nil
	}

	msg := models.AlertMessage{
		Target:    change.Target,
		State:     change.To,
		Timestamp: change.Timestamp,
		Details:   change.Reason,
	}

	var lastErr error
	for _, n := range m.notifiers {
		if err := n.Notify(msg); err != nil {
			lastErr = err
		}
	}

	m.cooldowns[key] = time.Now()
	return lastErr
}

// ResetCooldown clears the cooldown for a target, primarily for testing.
func (m *Manager) ResetCooldown(target string, state models.State) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%s-%s", target, state)
	delete(m.cooldowns, key)
}
