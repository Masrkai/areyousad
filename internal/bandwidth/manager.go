package bandwidth

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"github.com/mdlayher/wifi"
	"github.com/vishvananda/netlink"
)

// Direction represents traffic direction
type Direction = models.Direction

// InterfaceInfo holds network interface metadata
type InterfaceInfo struct {
	Name       string
	Index      int
	Type       string // "ethernet" or "wifi"
	SSID       string
	BSSID      string
	SignalDbm  int
	LastUpdate time.Time
}

// BandwidthSample represents a per-second bandwidth measurement
type BandwidthSample = models.BandwidthSample

// ProcessEvent represents a process network event (connect/close)
type ProcessEvent = models.ProcessEvent

// Manager manages eBPF programs for bandwidth monitoring
type Manager struct {
	logger        *slog.Logger
	bandwidthObjs bandwidthObjects
	processObjs   processObjects

	// XDP links for each interface
	xdpLinks []link.Link

	// Ring buffer readers
	sampleReader  *ringbuf.Reader
	processReader *ringbuf.Reader

	// Interface tracking
	interfaces     map[int]*InterfaceInfo
	pendingSamples map[int]map[Direction]*BandwidthSample
	ifaceMu        sync.RWMutex

	// Callbacks
	onSample  func(BandwidthSample)
	onProcess func(ProcessEvent)

	// Control
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewManager creates a new bandwidth manager
func NewManager(logger *slog.Logger) (*Manager, error) {
	if logger == nil {
		logger = slog.Default()
	}

	ctx, cancel := context.WithCancel(context.Background())

	m := &Manager{
		logger:         logger,
		interfaces:     make(map[int]*InterfaceInfo),
		pendingSamples: make(map[int]map[Direction]*BandwidthSample),
		ctx:            ctx,
		cancel:         cancel,
	}

	return m, nil
}

// SetSampleHandler sets the callback for bandwidth samples
func (m *Manager) SetSampleHandler(h func(BandwidthSample)) {
	m.onSample = h
}

// SetProcessHandler sets the callback for process events
func (m *Manager) SetProcessHandler(h func(ProcessEvent)) {
	m.onProcess = h
}

// Start loads eBPF programs, attaches to interfaces, and starts polling
func (m *Manager) Start(interfaces []string) error {
	m.logger.Info("starting bandwidth manager", "interfaces", interfaces)

	// Load eBPF programs
	if err := m.loadPrograms(); err != nil {
		return fmt.Errorf("load programs: %w", err)
	}

	// Discover interfaces
	ifaces, err := m.discoverInterfaces(interfaces)
	if err != nil {
		return fmt.Errorf("discover interfaces: %w", err)
	}

	// Attach XDP to each interface
	if err := m.attachXDP(ifaces); err != nil {
		return fmt.Errorf("attach XDP: %w", err)
	}

	// Start ring buffer readers
	if err := m.startReaders(); err != nil {
		return fmt.Errorf("start readers: %w", err)
	}

	// Start periodic sample flusher
	m.wg.Add(1)
	go m.flushLoop()

	// Start interface SSID monitor
	m.wg.Add(1)
	go m.ssidMonitorLoop()

	m.logger.Info("bandwidth manager started")
	return nil
}

// Stop stops the manager and cleans up
func (m *Manager) Stop() error {
	m.logger.Info("stopping bandwidth manager")
	m.cancel()
	m.wg.Wait()

	// Detach XDP links
	for _, l := range m.xdpLinks {
		l.Close()
	}

	// Close readers
	if m.sampleReader != nil {
		m.sampleReader.Close()
	}
	if m.processReader != nil {
		m.processReader.Close()
	}

	// Close eBPF objects
	m.bandwidthObjs.Close()
	m.processObjs.Close()

	m.logger.Info("bandwidth manager stopped")
	return nil
}

// loadPrograms loads the eBPF object files
func (m *Manager) loadPrograms() error {
	// Load bandwidth program (XDP)
	if err := loadBandwidthObjects(&m.bandwidthObjs, nil); err != nil {
		return fmt.Errorf("load bandwidth objects: %w", err)
	}

	// Load process program (fentry)
	if err := loadProcessObjects(&m.processObjs, nil); err != nil {
		return fmt.Errorf("load process objects: %w", err)
	}

	return nil
}

// discoverInterfaces finds and tracks network interfaces
func (m *Manager) discoverInterfaces(filter []string) ([]netlink.Link, error) {
	links, err := netlink.LinkList()
	if err != nil {
		return nil, err
	}

	var result []netlink.Link
	for _, lnk := range links {
		attrs := lnk.Attrs()

		// Skip loopback
		if attrs.Flags&net.FlagLoopback != 0 {
			continue
		}

		// Filter by name if provided
		if len(filter) > 0 {
			found := false
			for _, f := range filter {
				if f == attrs.Name {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}

		// Determine interface type
		ifaceType := "other"
		if attrs.HardwareAddr != nil && len(attrs.HardwareAddr) > 0 {
			ifaceType = "ethernet"
			// Will be refined in ssidMonitorLoop for wifi
		}

		info := &InterfaceInfo{
			Name:       attrs.Name,
			Index:      attrs.Index,
			Type:       ifaceType,
			LastUpdate: time.Now(),
		}

		m.ifaceMu.Lock()
		m.interfaces[attrs.Index] = info
		m.pendingSamples[attrs.Index] = make(map[Direction]*BandwidthSample)
		m.ifaceMu.Unlock()

		result = append(result, lnk)
	}

	return result, nil
}

// attachXDP attaches XDP programs to interfaces
func (m *Manager) attachXDP(links []netlink.Link) error {
	for _, lnk := range links {
		attrs := lnk.Attrs()

		// Attach XDP (ingress only)
		xdpLink, err := link.AttachXDP(link.XDPOptions{
			Interface: attrs.Index,
			Program:   m.bandwidthObjs.XdpProgFunc,
		})
		if err != nil {
			m.logger.Warn("failed to attach XDP", "iface", attrs.Name, "error", err)
			continue
		}
		m.xdpLinks = append(m.xdpLinks, xdpLink)

		m.logger.Info("attached XDP", "iface", attrs.Name, "index", attrs.Index)
	}

	return nil
}

// startReaders starts ring buffer readers
func (m *Manager) startReaders() error {
	// Bandwidth samples reader
	sampleReader, err := ringbuf.NewReader(m.bandwidthObjs.Samples)
	if err != nil {
		return fmt.Errorf("create sample reader: %w", err)
	}
	m.sampleReader = sampleReader

	m.wg.Add(1)
	go m.readSamples()

	// Process events reader
	processReader, err := ringbuf.NewReader(m.processObjs.Events)
	if err != nil {
		return fmt.Errorf("create process reader: %w", err)
	}
	m.processReader = processReader

	m.wg.Add(1)
	go m.readProcessEvents()

	return nil
}

// readSamples reads bandwidth samples from ring buffer
func (m *Manager) readSamples() {
	defer m.wg.Done()

	for {
		select {
		case <-m.ctx.Done():
			return
		default:
			record, err := m.sampleReader.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				m.logger.Error("read sample error", "error", err)
				continue
			}

			m.handleSample(record.RawSample)
		}
	}
}

// handleSample processes a bandwidth sample from ring buffer
func (m *Manager) handleSample(data []byte) {
	if len(data) < 24 {
		return
	}

	// Check for flush marker
	ifindex := binary.LittleEndian.Uint32(data[0:4])
	if ifindex == 0xFFFFFFFF {
		m.flushPendingSamples()
		return
	}

	// Direction is not tracked per-sample in XDP mode, use RX
	direction := models.DirectionRx
	bytes := binary.LittleEndian.Uint64(data[8:16])
	packets := binary.LittleEndian.Uint64(data[16:24])

	// Update pending sample
	m.ifaceMu.Lock()
	ifaceSamples := m.pendingSamples[int(ifindex)]
	if ifaceSamples == nil {
		ifaceSamples = make(map[Direction]*BandwidthSample)
		m.pendingSamples[int(ifindex)] = ifaceSamples
	}

	sample := ifaceSamples[direction]
	if sample == nil {
		sample = &BandwidthSample{
			Timestamp: time.Now(),
			Interface: m.getInterfaceNameUnlocked(int(ifindex)),
			IfIndex:   int(ifindex),
			Direction: direction,
		}
		ifaceSamples[direction] = sample
	}

	sample.Bytes += bytes
	sample.Packets += packets
	m.ifaceMu.Unlock()
}

// flushPendingSamples emits all pending samples via callback
func (m *Manager) flushPendingSamples() {
	m.ifaceMu.Lock()
	defer m.ifaceMu.Unlock()

	if m.onSample == nil {
		return
	}

	now := time.Now()
	for _, dirSamples := range m.pendingSamples {
		for _, sample := range dirSamples {
			if sample.Bytes == 0 && sample.Packets == 0 {
				continue
			}
			sample.Timestamp = now
			m.onSample(*sample)

			// Reset for next interval
			sample.Bytes = 0
			sample.Packets = 0
		}
	}
}

// flushLoop periodically flushes pending samples
func (m *Manager) flushLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.flushPendingSamples()
		}
	}
}

// readProcessEvents reads process connection events from ring buffer
func (m *Manager) readProcessEvents() {
	defer m.wg.Done()

	for {
		select {
		case <-m.ctx.Done():
			return
		default:
			record, err := m.processReader.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				m.logger.Error("read process event error", "error", err)
				continue
			}

			m.handleProcessEvent(record.RawSample)
		}
	}
}

// handleProcessEvent processes a process event from ring buffer
func (m *Manager) handleProcessEvent(data []byte) {
	if len(data) < 32 {
		return
	}

	evt := models.ProcessEvent{
		Timestamp: time.Now(),
		PID:       binary.LittleEndian.Uint32(data[0:4]),
		TID:       binary.LittleEndian.Uint32(data[4:8]),
		Comm:      string(data[8:24]),
		Sport:     binary.LittleEndian.Uint16(data[24:26]),
		Dport:     binary.LittleEndian.Uint16(data[26:28]),
		Saddr:     net.IP(data[28:32]).String(),
		Daddr:     net.IP(data[32:36]).String(),
		Protocol:  data[36],
		Type:      data[37],
	}

	// Trim null bytes from comm
	for i, b := range evt.Comm {
		if b == 0 {
			evt.Comm = evt.Comm[:i]
			break
		}
	}

	if m.onProcess != nil {
		m.onProcess(evt)
	}
}

// ssidMonitorLoop periodically updates SSID info for wifi interfaces
func (m *Manager) ssidMonitorLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	// Initial scan
	m.updateSSIDs()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.updateSSIDs()
		}
	}
}

// updateSSIDs queries wireless interfaces for SSID info
func (m *Manager) updateSSIDs() {
	client, err := wifi.New()
	if err != nil {
		m.logger.Debug("wifi client not available", "error", err)
		return
	}
	defer client.Close()

	// Get all wifi interfaces
	ifaces, err := client.Interfaces()
	if err != nil {
		m.logger.Debug("get wifi interfaces error", "error", err)
		return
	}

	for _, iface := range ifaces {
		m.ifaceMu.Lock()
		info, ok := m.interfaces[iface.Index]
		if ok {
			// Update type to wifi
			info.Type = "wifi"

			// Get BSS info (SSID, BSSID)
			bss, err := client.BSS(iface)
			if err == nil && bss != nil {
				info.SSID = bss.SSID
				info.BSSID = bss.BSSID.String()
			}

			// Get StationInfo for signal strength
			stations, err := client.StationInfo(iface)
			if err == nil && len(stations) > 0 {
				// Use the first station's signal
				info.SignalDbm = stations[0].Signal
			}

			info.LastUpdate = time.Now()
		}
		m.ifaceMu.Unlock()
	}
}

// getInterfaceName returns the interface name for an ifindex
func (m *Manager) getInterfaceName(ifindex int) string {
	m.ifaceMu.RLock()
	defer m.ifaceMu.RUnlock()
	return m.getInterfaceNameUnlocked(ifindex)
}

func (m *Manager) getInterfaceNameUnlocked(ifindex int) string {
	if info, ok := m.interfaces[ifindex]; ok {
		return info.Name
	}
	return fmt.Sprintf("if%d", ifindex)
}

// GetInterfaces returns current interface info
func (m *Manager) GetInterfaces() map[int]*InterfaceInfo {
	m.ifaceMu.RLock()
	defer m.ifaceMu.RUnlock()

	result := make(map[int]*InterfaceInfo)
	for k, v := range m.interfaces {
		result[k] = v
	}
	return result
}
