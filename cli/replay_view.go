package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"pfeifer.dev/mapd/cereal/custom"
)

type replayOutput struct {
	out custom.MapdOut
	ext custom.MapdExtendedOut
}

func displayText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (m *replayModel) status() string {
	status := "playing"
	switch {
	case m.finished():
		status = "finished"
	case len(m.events) == 0 && m.index < len(m.files):
		status = "loading"
	case m.paused:
		status = "paused"
	}
	return status
}

func (m *replayModel) header(status string) string {
	i := min(m.index, len(m.files)-1)
	file := m.files[i]
	name := filepath.Join(filepath.Base(filepath.Dir(file)), filepath.Base(file))
	header := fmt.Sprintf("%s  %g×  %s  [%d/%d] %s\n←/→ 10s  ↓/↑ 1m  Space pause  +/- speed  q quit | N up · 1,000 ft\n",
		status, m.speed, (m.target - m.start).Round(time.Millisecond), i+1, len(m.files), displayText(name))
	gps, speed := "GPS unavailable", "carState unavailable"
	if m.gps.IsValid() {
		gps = fmt.Sprintf("GPS %.6f, %.6f", m.gps.Latitude(), m.gps.Longitude())
	}
	if m.car.IsValid() {
		speed = fmt.Sprintf("ego %.1f m/s", m.car.VEgo())
	}
	header += gps + "   " + speed + "\n"
	return header
}

func (m replayModel) View() string {
	status := m.status()
	if len(m.history) > 0 {
		i := sort.Search(len(m.history), func(i int) bool { return m.history[i].now > m.target })
		m.replayFrame = m.history[max(0, i-1)]
	}
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	width := m.width
	if m.mode == modeBoth {
		width = (width - 3) / 2
	}
	if width < 30 || m.height < 12 {
		return "Enlarge terminal · q quit"
	}
	var panels []string
	if m.mode != modeRecomputed {
		panels = append(panels, m.panel("Recorded", m.recorded, width))
	}
	if m.mode == modeBoth {
		panels = append(panels, strings.TrimSuffix(strings.Repeat(" │ \n", m.height-3), "\n"))
	}
	if m.mode != modeRecorded {
		panels = append(panels, m.panel("Recomputed", m.computed, width))
	}
	return lipgloss.NewStyle().MaxWidth(m.width).Render(m.header(status) + lipgloss.JoinHorizontal(lipgloss.Top, panels...))
}

func (m *replayModel) panel(title string, data replayOutput, width int) string {
	out := data.out
	lines := []string{title + " (m/s)"}
	if out.IsValid() {
		name, _ := out.RoadName()
		lines = append(lines, "Road: "+displayText(name),
			fmt.Sprintf("Suggested %.1f   Limit %.1f", out.SuggestedSpeed(), out.SpeedLimit()),
			fmt.Sprintf("Next %.1f in %.0f m", out.NextSpeedLimit(), out.NextSpeedLimitDistance()),
			fmt.Sprintf("Vision %.1f   Map %.1f", out.VisionCurveSpeed(), out.MapCurveSpeed()),
			fmt.Sprintf("Tile %t   %s", out.TileLoaded(), out.WaySelectionType()))
	} else {
		lines = append(lines, "No mapdOut sample", "", "", "", "")
	}
	var grid []byte
	pos, _ := data.ext.Position()
	path, _ := data.ext.Path()
	switch {
	case pos.IsValid():
		lines = append(lines, fmt.Sprintf("Path: %d points", path.Len()))
		grid = mapGrid(width, m.height-10, mapPoint{pos.Latitude(), pos.Longitude()}, pathPoints(path))
	case len(m.trail) > 0:
		lines = append(lines, "GPS trail (no mapd path)")
		grid = mapGrid(width, m.height-10, m.trail[len(m.trail)-1], slices.Values(m.trail))
	default:
		lines = append(lines, "No position sample")
	}
	text := lipgloss.NewStyle().MaxWidth(width).Render(strings.Join(lines, "\n"))
	return lipgloss.NewStyle().Width(width).Render(text + "\n" + string(grid))
}
