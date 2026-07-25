package models

import "time"

// Protocol represents the network protocol used for probing.
type Protocol string

const (
	ProtocolHTTP  Protocol = "http"
	ProtocolHTTPS Protocol = "https"
	ProtocolTCP   Protocol = "tcp"
)

// Target represents a single endpoint to be monitored (for down detector).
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

// ============= NEW: Bandwidth Monitoring Models =============

// InterfaceType represents the type of network interface.
type InterfaceType string

const (
	InterfaceTypeEthernet InterfaceType = "ethernet"
	InterfaceTypeWifi     InterfaceType = "wifi"
	InterfaceTypeOther    InterfaceType = "other"
)

// Direction represents traffic direction.
type Direction string

const (
	DirectionRx Direction = "rx"
	DirectionTx Direction = "tx"
)

// BandwidthSample represents a single per-second bandwidth measurement.
type BandwidthSample struct {
	Timestamp time.Time
	Interface string
	IfIndex   int
	Direction Direction
	Bytes     uint64
	Packets   uint64
}

// InterfaceInfo holds metadata about a network interface.
type InterfaceInfo struct {
	Name      string
	IfIndex   int
	Type      InterfaceType
	SSID      string
	BSSID     string
	SignalDBm int
	LastSeen  time.Time
}

// ProcessBandwidth represents bandwidth usage attributed to a process.
type ProcessBandwidth struct {
	Timestamp   time.Time
	PID         int
	Comm        string
	ServiceName string
	CgroupPath  string
	CgroupID    uint64
	Direction   Direction
	Bytes       uint64
	Packets     uint64
	Protocol    string // "tcp" | "udp"
}

// SSIDInfo holds wireless network information.
type SSIDInfo struct {
	Interface string
	SSID      string
	BSSID     string
	SignalDBm int
	Frequency int
	Timestamp time.Time
}

// BandwidthAggregate holds aggregated bandwidth stats for a time bucket.
type BandwidthAggregate struct {
	BucketStart time.Time
	Interface   string
	Direction   Direction
	BytesSum    uint64
	PacketsSum  uint64
	SampleCount int
}

// ProcessEvent represents a process network event (connect/close)
type ProcessEvent struct {
	Timestamp time.Time
	PID       uint32
	TID       uint32
	Comm      string
	Sport     uint16
	Dport     uint16
	Saddr     string // IP as string
	Daddr     string // IP as string
	Protocol  uint8
	Type      uint8 // 0=connect, 1=close
	IfIndex   int   // Interface index
}
