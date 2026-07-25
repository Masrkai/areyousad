package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Masrkai/areyousad/pkg/models"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			Padding(0, 1)

	statusUpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42")).
			Bold(true)

	statusDownStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("63")).
			Padding(1, 2)

	activeBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("205")).
			Padding(1, 2)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			Italic(true)
)

func (m Model) View() string {
	header := m.renderHeader()
	targetsContent := m.renderTargets()
	servicesContent := m.renderServices()
	bandwidthContent := m.renderBandwidth()
	helpContent := m.renderHelp()

	tStyle := boxStyle
	sStyle := boxStyle
	if m.focus == FocusTargets {
		tStyle = activeBoxStyle
	} else if m.focus == FocusBandwidth {
		sStyle = activeBoxStyle
	}

	leftCol := lipgloss.JoinVertical(lipgloss.Left, tStyle.Render(targetsContent))
	rightCol := lipgloss.JoinVertical(lipgloss.Left, sStyle.Render(servicesContent))
	topRow := lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol)

	bottomRow := boxStyle.Render(bandwidthContent)

	return lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(header),
		topRow,
		bottomRow,
		helpStyle.Render(" "+helpContent),
	)
}

func (m Model) renderHeader() string {
	statusStr := "LIVE"
	if m.paused {
		statusStr = "PAUSED"
	}
	errStr := ""
	if m.dbErr != nil {
		errStr = errorStyle.Render(fmt.Sprintf(" │ DB Err: %v", m.dbErr))
	}
	return fmt.Sprintf(" 🛡️ areyousad-tui  │ Service: %s │ Status: [%s] │ Refresh: %ds%s",
		m.selectedSvc, statusStr, m.refreshSec, errStr)
}

func (m Model) renderTargets() string {
	var lines []string
	lines = append(lines, "📍 DOWN DETECTOR TARGETS")
	lines = append(lines, strings.Repeat("─", 30))
	if len(m.targets) == 0 {
		lines = append(lines, "  No target states recorded yet.")
	} else {
		var names []string
		for name := range m.targets {
			names = append(names, name)
		}
		sort.Strings(names)

		for _, name := range names {
			st := m.targets[name]
			if st == models.StateUP {
				lines = append(lines, fmt.Sprintf("  %s %s", statusUpStyle.Render("● UP"), name))
			} else {
				lines = append(lines, fmt.Sprintf("  %s %s", statusDownStyle.Render("● DOWN"), name))
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderServices() string {
	var lines []string
	lines = append(lines, " 📊 SERVICE BANDWIDTH")
	lines = append(lines, strings.Repeat("─", 40))
	svcBW := make(map[string]map[models.Direction]uint64)
	for _, p := range m.processes {
		if svcBW[p.ServiceName] == nil {
			svcBW[p.ServiceName] = make(map[models.Direction]uint64)
		}
		svcBW[p.ServiceName][p.Direction] += p.Bytes
	}

	if len(svcBW) == 0 {
		lines = append(lines, "  No service bandwidth data.")
	} else {
		lines = append(lines, fmt.Sprintf("  %-25s  %-8s  %-8s", "SERVICE", "RX", "TX"))
		svcNames := make([]string, 0, len(svcBW))
		for name := range svcBW {
			svcNames = append(svcNames, name)
		}
		sort.Strings(svcNames)
		for _, name := range svcNames {
			rx := svcBW[name][models.DirectionRx]
			tx := svcBW[name][models.DirectionTx]
			lines = append(lines, fmt.Sprintf("  %-25s  %-8s  %-8s",
				truncate(name, 25), humanBytes(rx), humanBytes(tx)))
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderBandwidth() string {
	var lines []string
	lines = append(lines, fmt.Sprintf(" ⚙️ BANDWIDTH PER DIRECTION %s", m.renderSearchIndicator()))
	lines = append(lines, strings.Repeat("─", 65))
	lines = append(lines, fmt.Sprintf("  %-25s  %-10s  %-8s  %-5s", "SERVICE", "DIR", "BYTES", "PKTS"))

	filterQuery := m.searchInput.Value()
	count := 0
	for _, p := range m.processes {
		if filterQuery != "" && !strings.Contains(strings.ToLower(p.ServiceName), strings.ToLower(filterQuery)) {
			continue
		}
		lines = append(lines, fmt.Sprintf("  %-25s  %-10s  %-8s  %-5s",
			truncate(p.ServiceName, 25), p.Direction, humanBytes(p.Bytes), fmt.Sprintf("%d", p.Packets)))
		count++
		if count >= 10 {
			break
		}
	}
	if count == 0 {
		lines = append(lines, "  No service bandwidth data.")
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderHelp() string {
	return "[Tab] Switch Pane  [p] Pause/Resume  [+/-] Speed  [/] Search  [q] Quit"
}

func (m Model) renderSearchIndicator() string {
	if m.searching {
		return fmt.Sprintf("(Filtering: %s)", m.searchInput.View())
	}
	if m.searchInput.Value() != "" {
		return fmt.Sprintf("(Filter: %s)", m.searchInput.Value())
	}
	return ""
}

func humanBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max-2] + ".."
	}
	return s
}
