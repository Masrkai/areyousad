package process

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// ProcessInfo holds information about a process
type ProcessInfo struct {
	PID       int
	PPID      int
	Comm      string
	Exe       string
	Cmdline   []string
	StartTime time.Time
	UID       uint32
	GID       uint32
	State     rune
	Threads   int
}

// Mapper maps PIDs to process information
type Mapper struct {
	mu           sync.RWMutex
	cache        map[int]*ProcessInfo
	scanInterval time.Duration
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

// NewMapper creates a new process mapper
func NewMapper(scanInterval time.Duration) *Mapper {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Mapper{
		cache:        make(map[int]*ProcessInfo),
		scanInterval: scanInterval,
		ctx:          ctx,
		cancel:       cancel,
	}
	return m
}

// Start begins periodic process scanning
func (m *Mapper) Start() {
	m.wg.Add(1)
	go m.scanLoop()
}

// Stop stops the mapper
func (m *Mapper) Stop() {
	m.cancel()
	m.wg.Wait()
}

// Get returns process info for a PID
func (m *Mapper) Get(pid int) *ProcessInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if info, ok := m.cache[pid]; ok {
		return info
	}
	return nil
}

// GetComm returns just the command name for a PID
func (m *Mapper) GetComm(pid int) string {
	if info := m.Get(pid); info != nil {
		return info.Comm
	}
	return fmt.Sprintf("pid-%d", pid)
}

// scanLoop periodically rescans /proc
func (m *Mapper) scanLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(m.scanInterval)
	defer ticker.Stop()

	m.scan() // Initial scan

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.scan()
		}
	}
}

// scan reads /proc and updates the cache
func (m *Mapper) scan() {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}

	newCache := make(map[int]*ProcessInfo)

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		pid := parsePID(entry.Name())
		if pid == 0 {
			continue
		}

		info := readProcessInfo(pid)
		if info != nil {
			newCache[pid] = info
		}
	}

	m.mu.Lock()
	m.cache = newCache
	m.mu.Unlock()
}

// parsePID parses a string to PID
func parsePID(s string) int {
	var pid int
	fmt.Sscanf(s, "%d", &pid)
	return pid
}

// readProcessInfo reads process info from /proc/<pid>/
func readProcessInfo(pid int) *ProcessInfo {
	statPath := fmt.Sprintf("/proc/%d/stat", pid)
	data, err := os.ReadFile(statPath)
	if err != nil {
		return nil
	}

	// Parse stat file
	fields := parseStat(string(data))
	if len(fields) < 22 {
		return nil
	}

	comm := fields[1]
	// Remove parentheses from comm
	if len(comm) >= 2 && comm[0] == '(' && comm[len(comm)-1] == ')' {
		comm = comm[1 : len(comm)-1]
	}

	info := &ProcessInfo{
		PID:       pid,
		PPID:      parseInt(fields[3]),
		Comm:      comm,
		State:     rune(fields[2][0]),
		Threads:   parseInt(fields[19]),
		StartTime: parseStartTime(parseInt(fields[21])),
	}

	// Read cmdline
	cmdlinePath := fmt.Sprintf("/proc/%d/cmdline", pid)
	cmdlineData, err := os.ReadFile(cmdlinePath)
	if err == nil {
		info.Cmdline = parseCmdline(string(cmdlineData))
	}

	// Read exe symlink
	exePath := fmt.Sprintf("/proc/%d/exe", pid)
	if exe, err := os.Readlink(exePath); err == nil {
		info.Exe = exe
	}

	return info
}

// parseStat parses /proc/<pid>/stat
func parseStat(s string) []string {
	// Find the last ) to split comm from the rest
	lastParen := -1
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == ')' {
			lastParen = i
			break
		}
	}

	if lastParen == -1 {
		return nil
	}

	comm := s[:lastParen+1]
	rest := strings.Fields(s[lastParen+1:])

	// Combine comm and rest
	result := []string{comm}
	result = append(result, rest...)
	return result
}

// parseCmdline parses /proc/<pid>/cmdline (null-separated)
func parseCmdline(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\x00")
	// Remove trailing empty string
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// parseInt parses a string to int
func parseInt(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

// parseStartTime converts clock ticks to time.Time
func parseStartTime(ticks int) time.Time {
	// Get boot time
	bootTime, err := getBootTime()
	if err != nil {
		return time.Time{}
	}

	// Clock ticks per second
	clkTck := getClockTicks()
	if clkTck == 0 {
		return time.Time{}
	}

	startTime := bootTime.Add(time.Duration(ticks/clkTck) * time.Second)
	return startTime
}

// getBootTime reads system boot time from /proc/stat
func getBootTime() (time.Time, error) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}, err
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "btime ") {
			var btime int64
			fmt.Sscanf(line, "btime %d", &btime)
			return time.Unix(btime, 0), nil
		}
	}
	return time.Time{}, fmt.Errorf("btime not found")
}

// getClockTicks returns clock ticks per second
func getClockTicks() int {
	// Use sysconf(_SC_CLK_TCK) equivalent
	// On Linux it's typically 100
	return 100
}
