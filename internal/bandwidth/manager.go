package bandwidth

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"golang.org/x/sys/unix"
)

type Direction = models.Direction

type ServiceInfo struct {
	Name       string
	CgroupPath string
	CgroupID   uint64
}

type ServiceSample struct {
	Timestamp   time.Time
	ServiceName string
	CgroupPath  string
	CgroupID    uint64
	Direction   Direction
	Bytes       uint64
	Packets     uint64
}

type ProcessEvent = models.ProcessEvent

type Manager struct {
	logger       *slog.Logger
	cgroupObjs   bandwidth_cgroupObjects
	sampleReader *ringbuf.Reader

	services      map[string]*ServiceInfo
	cgroupIDMap   map[uint64]*ServiceInfo
	pendingSamples map[string]map[Direction]*ServiceSample
	mu            sync.RWMutex

	onSample  func(ServiceSample)
	onProcess func(ProcessEvent)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewManager(logger *slog.Logger) (*Manager, error) {
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		logger:         logger,
		services:       make(map[string]*ServiceInfo),
		cgroupIDMap:    make(map[uint64]*ServiceInfo),
		pendingSamples: make(map[string]map[Direction]*ServiceSample),
		ctx:            ctx,
		cancel:         cancel,
	}, nil
}

func (m *Manager) SetSampleHandler(h func(ServiceSample)) {
	m.onSample = h
}

func (m *Manager) SetProcessHandler(h func(ProcessEvent)) {
	m.onProcess = h
}

func (m *Manager) Start() error {
	m.logger.Info("starting cgroup bandwidth manager")

	if err := m.loadPrograms(); err != nil {
		return fmt.Errorf("load programs: %w", err)
	}

	services, err := m.discoverServices()
	if err != nil {
		return fmt.Errorf("discover services: %w", err)
	}

	for _, svc := range services {
		if err := m.attachToCgroup(svc); err != nil {
			m.logger.Warn("failed to attach to cgroup", "service", svc.Name, "error", err)
			continue
		}
	}

	if err := m.startReaders(); err != nil {
		return fmt.Errorf("start readers: %w", err)
	}

	m.wg.Add(1)
	go m.flushLoop()

	m.wg.Add(1)
	go m.updateServicesLoop()

	m.logger.Info("cgroup bandwidth manager started", "services", len(services))
	return nil
}

func (m *Manager) Stop() error {
	m.logger.Info("stopping bandwidth manager")
	m.cancel()
	m.wg.Wait()

	if m.sampleReader != nil {
		m.sampleReader.Close()
	}
	m.cgroupObjs.Close()

	m.logger.Info("bandwidth manager stopped")
	return nil
}

func (m *Manager) loadPrograms() error {
	if err := loadBandwidth_cgroupObjects(&m.cgroupObjs, nil); err != nil {
		return fmt.Errorf("load bandwidth cgroup objects: %w", err)
	}
	return nil
}

func (m *Manager) discoverServices() ([]*ServiceInfo, error) {
	pattern := "/sys/fs/cgroup/system.slice/*.service"
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob systemd services: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, path := range matches {
		name := filepath.Base(path)
		cgroupFD, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY, 0)
		if err != nil {
			m.logger.Warn("cannot open cgroup dir", "service", name, "error", err)
			continue
		}
		var cgroupID unix.Stat_t
		if err := unix.Fstat(cgroupFD, &cgroupID); err != nil {
			unix.Close(cgroupFD)
			m.logger.Warn("cannot stat cgroup dir", "service", name, "error", err)
			continue
		}
		unix.Close(cgroupFD)

		info := &ServiceInfo{
			Name:       name,
			CgroupPath: path,
			CgroupID:   cgroupID.Ino,
		}
		m.services[name] = info
		m.cgroupIDMap[info.CgroupID] = info
		m.pendingSamples[name] = make(map[Direction]*ServiceSample)
	}

	var result []*ServiceInfo
	for _, svc := range m.services {
		result = append(result, svc)
	}
	return result, nil
}

func (m *Manager) attachToCgroup(svc *ServiceInfo) error {
	cgFD, err := unix.Open(svc.CgroupPath, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return fmt.Errorf("open cgroup %s: %w", svc.Name, err)
	}
	defer unix.Close(cgFD)

	ingressLink, err := link.AttachCgroup(link.CgroupOptions{
		Path:    svc.CgroupPath,
		Attach:  unix.BPF_CGROUP_INET_INGRESS,
		Program: m.cgroupObjs.CgroupIngress,
	})
	if err != nil {
		return fmt.Errorf("attach ingress to %s: %w", svc.Name, err)
	}

	egressLink, err := link.AttachCgroup(link.CgroupOptions{
		Path:    svc.CgroupPath,
		Attach:  unix.BPF_CGROUP_INET_EGRESS,
		Program: m.cgroupObjs.CgroupEgress,
	})
	if err != nil {
		ingressLink.Close()
		return fmt.Errorf("attach egress to %s: %w", svc.Name, err)
	}

	m.logger.Info("attached cgroup bpf",
		"service", svc.Name,
		"path", svc.CgroupPath,
		"cgroup_id", svc.CgroupID,
	)

	_ = egressLink
	_ = ingressLink
	return nil
}

func (m *Manager) startReaders() error {
	reader, err := ringbuf.NewReader(m.cgroupObjs.CgroupSamples)
	if err != nil {
		return fmt.Errorf("create cgroup sample reader: %w", err)
	}
	m.sampleReader = reader

	m.wg.Add(1)
	go m.readSamples()
	return nil
}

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

func (m *Manager) handleSample(data []byte) {
	if len(data) < 24 {
		return
	}

	cgroupID := binary.LittleEndian.Uint64(data[0:8])
	if cgroupID == 0xFFFFFFFFFFFFFFFF {
		m.flushPendingSamples()
		return
	}

	rxBytes := binary.LittleEndian.Uint64(data[8:16])
	rxPkts := binary.LittleEndian.Uint64(data[16:24])
	txBytes := binary.LittleEndian.Uint64(data[24:32])
	txPkts := binary.LittleEndian.Uint64(data[32:40])

	m.mu.RLock()
	svc, ok := m.cgroupIDMap[cgroupID]
	m.mu.RUnlock()

	if !ok {
		return
	}

	m.mu.Lock()
	if rxBytes > 0 {
		sample := m.pendingSamples[svc.Name][models.DirectionRx]
		if sample == nil {
			sample = &ServiceSample{
				Timestamp:   time.Now(),
				ServiceName: svc.Name,
				CgroupPath:  svc.CgroupPath,
				CgroupID:    svc.CgroupID,
				Direction:   models.DirectionRx,
			}
			m.pendingSamples[svc.Name][models.DirectionRx] = sample
		}
		sample.Bytes += rxBytes
		sample.Packets += rxPkts
	}

	if txBytes > 0 {
		sample := m.pendingSamples[svc.Name][models.DirectionTx]
		if sample == nil {
			sample = &ServiceSample{
				Timestamp:   time.Now(),
				ServiceName: svc.Name,
				CgroupPath:  svc.CgroupPath,
				CgroupID:    svc.CgroupID,
				Direction:   models.DirectionTx,
			}
			m.pendingSamples[svc.Name][models.DirectionTx] = sample
		}
		sample.Bytes += txBytes
		sample.Packets += txPkts
	}
	m.mu.Unlock()
}

func (m *Manager) flushPendingSamples() {
	m.mu.Lock()
	defer m.mu.Unlock()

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
			sample.Bytes = 0
			sample.Packets = 0
		}
	}
}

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

func (m *Manager) updateServicesLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.discoverServices()
		}
	}
}

func (m *Manager) GetServices() map[string]*ServiceInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string]*ServiceInfo, len(m.services))
	for k, v := range m.services {
		result[k] = v
	}
	return result
}
