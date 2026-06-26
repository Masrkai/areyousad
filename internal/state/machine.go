package state

import (
	"fmt"
	"sync"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

// Machine defines the contract for target state management with hysteresis.
type Machine interface {
	Update(target string, success bool) (models.StateChange, bool)
	GetState(target string) models.State
}

// targetState holds the internal counters for a single target.
type targetState struct {
	currentState         models.State
	consecutiveFailures  int
	consecutiveSuccesses int
	lastChecked          time.Time
}

// DefaultMachine implements hysteresis-based state transitions.
type DefaultMachine struct {
	mu                sync.RWMutex
	states            map[string]*targetState
	upToDownThreshold int
	downToUpThreshold int
}

// NewDefaultMachine creates a state machine with configurable thresholds.
func NewDefaultMachine(upToDown, downToUp int) *DefaultMachine {
	if upToDown <= 0 {
		upToDown = 3
	}
	if downToUp <= 0 {
		downToUp = 2
	}
	return &DefaultMachine{
		states:            make(map[string]*targetState),
		upToDownThreshold: upToDown,
		downToUpThreshold: downToUp,
	}
}

// Update processes a probe result and returns a StateChange if a transition occurred.
func (m *DefaultMachine) Update(target string, success bool) (models.StateChange, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ts, exists := m.states[target]
	if !exists {
		ts = &targetState{currentState: models.StateUNKNOWN}
		m.states[target] = ts
	}

	ts.lastChecked = time.Now()
	oldState := ts.currentState

	if success {
		ts.consecutiveSuccesses++
		ts.consecutiveFailures = 0

		if ts.currentState == models.StateDOWN || ts.currentState == models.StateUNKNOWN {
			if ts.consecutiveSuccesses >= m.downToUpThreshold {
				ts.currentState = models.StateUP
				return m.buildChange(target, oldState, models.StateUP, "recovered"), true
			}
		}
	} else {
		ts.consecutiveFailures++
		ts.consecutiveSuccesses = 0

		if ts.currentState == models.StateUP || ts.currentState == models.StateUNKNOWN {
			if ts.consecutiveFailures >= m.upToDownThreshold {
				ts.currentState = models.StateDOWN
				return m.buildChange(target, oldState, models.StateDOWN, fmt.Sprintf("%d consecutive failures", ts.consecutiveFailures)), true
			}
		}
	}

	return models.StateChange{}, false
}

// GetState returns the current state of a target.
func (m *DefaultMachine) GetState(target string) models.State {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if ts, ok := m.states[target]; ok {
		return ts.currentState
	}
	return models.StateUNKNOWN
}

func (m *DefaultMachine) buildChange(target string, from, to models.State, reason string) models.StateChange {
	return models.StateChange{
		Target:    target,
		From:      from,
		To:        to,
		Timestamp: time.Now(),
		Reason:    reason,
	}
}
