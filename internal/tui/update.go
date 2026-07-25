package tui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tickMsg:
		if !m.paused {
			cmds = append(cmds, m.fetchDataCmd(), m.tickCmd())
		}

	case dataMsg:
		m.targets = msg.states
		m.processes = msg.processes
		m.dbErr = msg.err
		if m.selectedSvc == "" && len(msg.processes) > 0 {
			m.selectedSvc = selectPrimaryService(msg.processes)
		}

	case tea.KeyMsg:
		if m.searching {
			switch msg.Type {
			case tea.KeyEnter, tea.KeyEsc:
				m.searching = false
			default:
				var cmd tea.Cmd
				m.searchInput, cmd = m.searchInput.Update(msg)
				return m, cmd
			}
			return m, nil
		}

		if m.selectingSvc {
			switch msg.String() {
			case "esc", "i":
				m.selectingSvc = false
			case "up", "k":
				if m.svcCursor > 0 {
					m.svcCursor--
				}
			case "down", "j":
				if m.svcCursor < len(m.processes)-1 {
					m.svcCursor++
				}
			case "enter":
				if len(m.processes) > 0 && m.svcCursor < len(m.processes) {
					m.selectedSvc = m.processes[m.svcCursor].ServiceName
					cmds = append(cmds, m.fetchDataCmd())
				}
				m.selectingSvc = false
			}
			return m, tea.Batch(cmds...)
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit

		case "tab":
			m.focus = (m.focus + 1) % 3

		case "p":
			m.paused = !m.paused
			if !m.paused {
				cmds = append(cmds, m.tickCmd(), m.fetchDataCmd())
			}

		case "+", "=":
			if m.refreshSec < 5 {
				m.refreshSec++
			}

		case "-":
			if m.refreshSec > 1 {
				m.refreshSec--
			}

		case "r":
			cmds = append(cmds, m.fetchDataCmd())

		case "/":
			m.searching = true
			m.searchInput.Focus()
			return m, textinput.Blink
		}
	}

	return m, tea.Batch(cmds...)
}
