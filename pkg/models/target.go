package models

import "time"

// Protocol represents the network protocol used for probing.
type Protocol string

const (
	ProtocolHTTP  Protocol = "http"
	ProtocolHTTPS Protocol = "https"
	ProtocolTCP   Protocol = "tcp"
)

// Target represents a single endpoint to be monitored.
type Target struct {
	Name           string            `toml:"name"`
	Address        string            `toml:"target"`
	Protocol       Protocol          `toml:"protocol"`
	Port           int               `toml:"port"`
	Interval       int               `toml:"interval"`
	Timeout        int               `toml:"timeout"`
	Method         string            `toml:"method"`
	Path           string            `toml:"path"`
	ExpectedStatus int               `toml:"expected_status"`
	BodyMatch      string            `toml:"body_match"`
	Headers        map[string]string `toml:"headers"`
	ForceHost      string            `toml:"force_host"`
}

// ProbeResult holds the outcome of a single probe attempt.
type ProbeResult struct {
	TargetName  string
	Success     bool
	Latency     time.Duration
	Error       string
	Timestamp   time.Time
	DNSResolved bool
	StatusCode  int
}

// State represents the operational state of a target.
type State string

const (
	StateUP      State = "UP"
	StateDOWN    State = "DOWN"
	StateUNKNOWN State = "UNKNOWN"
)

// StateChange describes a transition between two states.
type StateChange struct {
	Target    string
	From      State
	To        State
	Timestamp time.Time
	Reason    string
}

// AlertMessage is the payload sent to notification channels.
type AlertMessage struct {
	Target    string
	State     State
	Timestamp time.Time
	Details   string
}
