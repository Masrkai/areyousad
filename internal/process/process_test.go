package process

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewMapper(t *testing.T) {
	m := NewMapper(time.Second)
	require.NotNil(t, m)
	assert.NotNil(t, m.cache)
}

func TestMapper_Get_NonExistent(t *testing.T) {
	m := NewMapper(time.Second)
	info := m.Get(999999)
	assert.Nil(t, info)
}

func TestMapper_GetComm_NonExistent(t *testing.T) {
	m := NewMapper(time.Second)
	comm := m.GetComm(999999)
	assert.Equal(t, "pid-999999", comm)
}

func TestMapper_ScanAndGetSelf(t *testing.T) {
	m := NewMapper(time.Second)
	m.scan()

	myPID := os.Getpid()
	info := m.Get(myPID)
	require.NotNil(t, info)
	assert.Equal(t, myPID, info.PID)
	assert.NotEmpty(t, info.Comm)

	comm := m.GetComm(myPID)
	assert.Equal(t, info.Comm, comm)
}

func TestMapper_StartStop(t *testing.T) {
	m := NewMapper(50 * time.Millisecond)
	m.Start()
	time.Sleep(100 * time.Millisecond)
	m.Stop()

	myPID := os.Getpid()
	info := m.Get(myPID)
	require.NotNil(t, info)
}
