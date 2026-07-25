package tui

import (
	"context"
	"time"

	"github.com/Masrkai/areyousad/internal/storage"
	"github.com/Masrkai/areyousad/pkg/models"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type FocusPane int

const (
	FocusTargets FocusPane = iota
	FocusBandwidth
	FocusProcesses
)

type Model struct {
	store          storage.Store
	targets        map[string]models.State
	interfaces     []models.InterfaceInfo
	selectedSvc    string
	bwSamples      []models.BandwidthSample
	processes      []models.ProcessBandwidth
	
	// UI state
	focus          FocusPane
	refreshSec     int
	paused         bool
	selectingSvc   bool
	svcCursor      int
	
	// Search/Filter for services
	searchInput    textinput.Model
	searching      bool
	
	width          int
	height         int
	dbErr          error
}

type tickMsg time.Time
type dataMsg struct {
	states    map[string]models.State
	ifaces    []models.InterfaceInfo
	samples   []models.BandwidthSample
	processes []models.ProcessBandwidth
	err       error
}

func selectPrimaryService(procs []models.ProcessBandwidth) string {
	if len(procs) == 0 {
		return ""
	}
	svcs := make(map[string]bool)
	for _, p := range procs {
		if p.ServiceName != "" {
			svcs[p.ServiceName] = true
		}
	}
	for name := range svcs {
		return name
	}
	return ""
}

func NewModel(store storage.Store) Model {
	ti := textinput.New()
	ti.Placeholder = "Filter service..."
	ti.CharLimit = 50
	ti.Width = 30

	return Model{
		store:       store,
		targets:     make(map[string]models.State),
		refreshSec:  2,
		searchInput: ti,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.fetchDataCmd(),
		m.tickCmd(),
	)
}

func (m Model) tickCmd() tea.Cmd {
	if m.paused {
		return nil
	}
	return tea.Tick(time.Duration(m.refreshSec)*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m Model) fetchDataCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		states, err1 := m.store.GetLatestStates(ctx)

		var queryErr error
		if err1 != nil {
			queryErr = err1
		}

		procs, _ := m.store.GetTopProcesses(ctx, time.Now().Add(-2*time.Minute))

		if m.selectedSvc == "" && len(procs) > 0 {
			m.selectedSvc = selectPrimaryService(procs)
		}

		return dataMsg{
			states:    states,
			ifaces:    nil,
			samples:   nil,
			processes: procs,
			err:       queryErr,
		}
	}
}
