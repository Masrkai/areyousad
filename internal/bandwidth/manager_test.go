package bandwidth

import (
	"encoding/binary"
	"log/slog"
	"sync"
	"testing"

	"github.com/Masrkai/areyousad/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeCgroupSampleEvent(cgroupID uint64, rxBytes, rxPkts, txBytes, txPkts uint64) []byte {
	record := make([]byte, 48)
	binary.LittleEndian.PutUint64(record[0:8], cgroupID)
	binary.LittleEndian.PutUint64(record[8:16], rxBytes)
	binary.LittleEndian.PutUint64(record[16:24], rxPkts)
	binary.LittleEndian.PutUint64(record[24:32], txBytes)
	binary.LittleEndian.PutUint64(record[32:40], txPkts)
	return record
}

func makeCgroupFlushRecord() []byte {
	record := make([]byte, 48)
	binary.LittleEndian.PutUint64(record[0:8], 0xFFFFFFFFFFFFFFFF)
	return record
}

func TestNewManager(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)
	assert.NotNil(t, m)
	assert.NotNil(t, m.services)
	assert.NotNil(t, m.pendingSamples)
}

func TestNewManager_WithNilLogger(t *testing.T) {
	m, err := NewManager(nil)
	require.NoError(t, err)
	assert.NotNil(t, m.logger)
}

func TestHandleSample_FlushMarker(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	// Register a known service for lookup
	m.mu.Lock()
	m.cgroupIDMap[100] = &ServiceInfo{Name: "test.service", CgroupPath: "/sys/fs/cgroup/system.slice/test.service", CgroupID: 100}
	m.services["test.service"] = m.cgroupIDMap[100]
	m.pendingSamples["test.service"] = make(map[Direction]*ServiceSample)
	m.mu.Unlock()

	var rxCall, txCall bool
	m.SetSampleHandler(func(s ServiceSample) {
		if s.Direction == models.DirectionRx {
			rxCall = true
		} else {
			txCall = true
		}
	})

	m.handleSample(makeCgroupSampleEvent(100, 100, 1, 200, 2))
	m.handleSample(makeCgroupFlushRecord())

	assert.True(t, rxCall)
	assert.True(t, txCall)
}

func TestHandleSample_Accumulates(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	m.mu.Lock()
	m.cgroupIDMap[100] = &ServiceInfo{Name: "test.service", CgroupPath: "/sys/fs/cgroup/system.slice/test.service", CgroupID: 100}
	m.services["test.service"] = m.cgroupIDMap[100]
	m.pendingSamples["test.service"] = make(map[Direction]*ServiceSample)
	m.mu.Unlock()

	var lastRx, lastTx ServiceSample
	m.SetSampleHandler(func(s ServiceSample) {
		if s.Direction == models.DirectionRx {
			lastRx = s
		} else {
			lastTx = s
		}
	})

	m.handleSample(makeCgroupSampleEvent(100, 100, 1, 200, 2))
	m.handleSample(makeCgroupSampleEvent(100, 300, 3, 400, 4))
	m.handleSample(makeCgroupFlushRecord())

	assert.Equal(t, uint64(400), lastRx.Bytes)
	assert.Equal(t, uint64(4), lastRx.Packets)
	assert.Equal(t, uint64(600), lastTx.Bytes)
	assert.Equal(t, uint64(6), lastTx.Packets)
	assert.Equal(t, "test.service", lastRx.ServiceName)
}

func TestHandleSample_UnknownCgroup(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var called bool
	m.SetSampleHandler(func(s ServiceSample) { called = true })

	m.handleSample(makeCgroupSampleEvent(999, 100, 1, 0, 0))
	m.handleSample(makeCgroupFlushRecord())

	assert.False(t, called)
}

func TestFlushLoop(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	m.mu.Lock()
	m.cgroupIDMap[100] = &ServiceInfo{Name: "test.service", CgroupPath: "/sys/fs/cgroup/system.slice/test.service", CgroupID: 100}
	m.services["test.service"] = m.cgroupIDMap[100]
	m.pendingSamples["test.service"] = make(map[Direction]*ServiceSample)
	m.mu.Unlock()

	var count int
	m.SetSampleHandler(func(s ServiceSample) { count++ })

	m.handleSample(makeCgroupSampleEvent(100, 100, 1, 200, 2))

	m.flushPendingSamples()
	assert.Equal(t, 2, count)
}

func TestConcurrentSampleHandling(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	m.mu.Lock()
	m.cgroupIDMap[100] = &ServiceInfo{Name: "test.service", CgroupPath: "/sys/fs/cgroup/system.slice/test.service", CgroupID: 100}
	m.services["test.service"] = m.cgroupIDMap[100]
	m.pendingSamples["test.service"] = make(map[Direction]*ServiceSample)
	m.mu.Unlock()

	var mu sync.Mutex
	rxCalls := 0
	m.SetSampleHandler(func(s ServiceSample) {
		mu.Lock()
		rxCalls++
		mu.Unlock()
	})

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.handleSample(makeCgroupSampleEvent(100, 100, 1, 200, 2))
		}()
	}
	wg.Wait()
}

func TestGetServices(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	m.mu.Lock()
	m.services["a.service"] = &ServiceInfo{Name: "a.service", CgroupPath: "/sys/fs/cgroup/system.slice/a.service", CgroupID: 1}
	m.cgroupIDMap[1] = m.services["a.service"]
	m.mu.Unlock()

	svcs := m.GetServices()
	assert.Contains(t, svcs, "a.service")
}
