package bandwidth

import (
	"encoding/binary"
	"log/slog"
	"net"
	"sync"
	"testing"

	"github.com/Masrkai/areyousad/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeSampleRecord(ifindex uint32, bytes, packets uint64) []byte {
	record := make([]byte, 24)
	binary.LittleEndian.PutUint32(record[0:4], ifindex)
	binary.LittleEndian.PutUint64(record[8:16], bytes)
	binary.LittleEndian.PutUint64(record[16:24], packets)
	return record
}

func makeFlushRecord() []byte {
	record := make([]byte, 24)
	binary.LittleEndian.PutUint32(record[0:4], 0xFFFFFFFF)
	record[4] = 255
	return record
}

func makeProcessRecord(pid, tid uint32, comm string, sport, dport uint16, saddr, daddr net.IP, protocol, ptype uint8) []byte {
	record := make([]byte, 38)
	binary.LittleEndian.PutUint32(record[0:4], pid)
	binary.LittleEndian.PutUint32(record[4:8], tid)
	commBytes := []byte(comm)
	if len(commBytes) > 15 {
		commBytes = commBytes[:15]
	}
	copy(record[8:8+len(commBytes)], commBytes)
	record[8+len(commBytes)] = 0 // null terminator
	binary.LittleEndian.PutUint16(record[24:26], sport)
	binary.LittleEndian.PutUint16(record[26:28], dport)
	copy(record[28:32], saddr.To4())
	copy(record[32:36], daddr.To4())
	record[36] = protocol
	record[37] = ptype
	return record
}

func TestNewManager(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)
	assert.NotNil(t, m)
	assert.NotNil(t, m.interfaces)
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

	var called bool
	m.SetSampleHandler(func(s models.BandwidthSample) { called = true })

	m.handleSample(makeSampleRecord(1, 100, 1))
	m.handleSample(makeFlushRecord())

	assert.True(t, called)
}

func TestHandleSample_DataRecord(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var count int
	m.SetSampleHandler(func(s models.BandwidthSample) { count++ })

	m.handleSample(makeSampleRecord(1, 1024, 10))
	assert.Equal(t, 0, count)

	m.flushPendingSamples()
	assert.Equal(t, 1, count)
}

func TestHandleSample_Accumulates(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var lastSample models.BandwidthSample
	m.SetSampleHandler(func(s models.BandwidthSample) { lastSample = s })

	m.handleSample(makeSampleRecord(1, 100, 1))
	m.handleSample(makeSampleRecord(1, 200, 2))
	m.handleSample(makeSampleRecord(1, 300, 3))
	m.handleSample(makeFlushRecord())

	assert.Equal(t, uint64(600), lastSample.Bytes)
	assert.Equal(t, uint64(6), lastSample.Packets)
	assert.Equal(t, models.DirectionRx, lastSample.Direction)
}

func TestHandleSample_MultipleInterfaces(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	samples := make(map[int]models.BandwidthSample)
	m.SetSampleHandler(func(s models.BandwidthSample) { samples[s.IfIndex] = s })

	m.handleSample(makeSampleRecord(1, 1000, 10))
	m.handleSample(makeSampleRecord(2, 500, 5))
	m.handleSample(makeFlushRecord())

	assert.Len(t, samples, 2)
	assert.Equal(t, uint64(1000), samples[1].Bytes)
	assert.Equal(t, uint64(500), samples[2].Bytes)
}

func TestHandleSample_InvalidData(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	m.handleSample([]byte{1, 2, 3})
}

func TestHandleProcessEvent(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var received models.ProcessEvent
	m.SetProcessHandler(func(e models.ProcessEvent) { received = e })

	record := makeProcessRecord(
		1234, 1234,
		"test-proc",
		12345, 80,
		net.IPv4(192, 168, 1, 10), net.IPv4(93, 184, 216, 34),
		6, 0,
	)
	m.handleProcessEvent(record)

	assert.Equal(t, uint32(1234), received.PID)
	assert.Equal(t, "test-proc", received.Comm)
	assert.Equal(t, uint16(12345), received.Sport)
	assert.Equal(t, uint16(80), received.Dport)
	assert.Equal(t, "192.168.1.10", received.Saddr)
	assert.Equal(t, "93.184.216.34", received.Daddr)
	assert.Equal(t, uint8(6), received.Protocol)
	assert.Equal(t, uint8(0), received.Type)
}

func TestHandleProcessEvent_TruncatesComm(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var received models.ProcessEvent
	m.SetProcessHandler(func(e models.ProcessEvent) { received = e })

	longComm := "very-long-process-name-that-exceeds-limit"
	record := makeProcessRecord(
		1234, 1234,
		longComm,
		12345, 80,
		net.IPv4(192, 168, 1, 10), net.IPv4(93, 184, 216, 34),
		6, 0,
	)
	m.handleProcessEvent(record)

	assert.LessOrEqual(t, len(received.Comm), 15)
}

func TestHandleProcessEvent_InvalidData(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var count int
	m.SetProcessHandler(func(e models.ProcessEvent) { count++ })

	m.handleProcessEvent([]byte{1, 2, 3})
	assert.Equal(t, 0, count)
}

func TestFlushLoop(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var count int
	m.SetSampleHandler(func(s models.BandwidthSample) { count++ })

	m.handleSample(makeSampleRecord(1, 100, 1))
	m.handleSample(makeSampleRecord(2, 200, 2))

	// Test flushPendingSamples directly since flushLoop uses a 1-second ticker
	m.flushPendingSamples()

	assert.Equal(t, 2, count)
}

func TestGetInterfaceName(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	assert.Equal(t, "if999", m.getInterfaceName(999))

	m.ifaceMu.Lock()
	m.interfaces[5] = &InterfaceInfo{Name: "eth0", Index: 5}
	m.ifaceMu.Unlock()

	assert.Equal(t, "eth0", m.getInterfaceName(5))
}

func TestConcurrentSampleHandling(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, err := NewManager(logger)
	require.NoError(t, err)

	var wg sync.WaitGroup
	numGoroutines := 10
	samplesPerGoroutine := 100

	m.SetSampleHandler(func(s models.BandwidthSample) {})

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(ifindex uint32) {
			defer wg.Done()
			for j := 0; j < samplesPerGoroutine; j++ {
				m.handleSample(makeSampleRecord(ifindex, uint64(j), 1))
			}
		}(uint32(i))
	}

	wg.Wait()

	m.ifaceMu.RLock()
	defer m.ifaceMu.RUnlock()
	for i := 0; i < numGoroutines; i++ {
		sample := m.pendingSamples[i][models.DirectionRx]
		assert.NotNil(t, sample)
	}
}

func BenchmarkHandleSample(b *testing.B) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, _ := NewManager(logger)
	m.SetSampleHandler(func(s models.BandwidthSample) {})

	record := makeSampleRecord(1, 1024, 10)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.handleSample(record)
	}
}

func BenchmarkHandleProcessEvent(b *testing.B) {
	logger := slog.New(slog.NewTextHandler(nil, nil))
	m, _ := NewManager(logger)
	m.SetProcessHandler(func(e models.ProcessEvent) {})

	record := makeProcessRecord(
		1234, 1234, "test", 12345, 80,
		net.IPv4(192, 168, 1, 1), net.IPv4(8, 8, 8, 8),
		6, 0,
	)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.handleProcessEvent(record)
	}
}