package cli

import (
	"fmt"
	"math"

	tea "github.com/charmbracelet/bubbletea"
	"pfeifer.dev/mapd/cereal/custom"
)

type outputModel struct {
	output         custom.MapdOut
	extendedOutput custom.MapdExtendedOut
	valid          bool
	extendedValid  bool
	height, width  int
}

func (m outputModel) Update(msg tea.Msg, mm *uiModel) (outputModel, tea.Cmd) {
	out, success := mm.sub.Read()
	if success {
		m.valid = true
		m.output = out
	}
	m.extendedValid = mm.extendedDataValid
	m.extendedOutput = mm.extendedData

	if msg, ok := msg.(tea.WindowSizeMsg); ok {
		h, v := docStyle.GetFrameSize()
		m.width = msg.Width - h
		m.height = msg.Height - v
	}

	return m, nil
}

func (m outputModel) View() string {
	if !m.valid || !m.extendedValid {
		return ""
	}
	path, _ := m.extendedOutput.Path()
	grid := m.renderGrid(path)
	roadname, _ := m.output.RoadName()
	return docStyle.Render(fmt.Sprintf(
		"name: %s\nsuggested speed: %f\nspeed limit: %f\nspeed limit suggested speed: %f\nnext speed limit: %f\nnext speed limit distance: %f\nvision curve speed: %f\nmap curve speed: %f\ndistance from center: %f\nlanes: %d\nhighway class: %s\nselection type: %s\nloop rate average: %f\nloop rate min: %f\n\n%s",
		roadname, m.output.SuggestedSpeed(), m.output.SpeedLimit(), m.output.SpeedLimitSuggestedSpeed(),
		m.output.NextSpeedLimit(), m.output.NextSpeedLimitDistance(), m.output.VisionCurveSpeed(),
		m.output.MapCurveSpeed(), m.output.DistanceFromWayCenter(), m.output.Lanes(),
		m.output.HighwayClass().String(), m.output.WaySelectionType().String(),
		m.extendedOutput.LoopRateAverage(), m.extendedOutput.LoopRateMin(), string(grid)) + "\n")
}

func (m outputModel) renderGrid(path custom.MapdPathPoint_List) []byte {
	minLat, minLon, maxLat, maxLon := pathBounds(path)
	latRange, lonRange := maxLat-minLat, maxLon-minLon
	gHeight, gWidth := m.height-15, m.width
	if gHeight < gWidth/2 {
		gWidth = gHeight * 2
	} else {
		gHeight = gWidth / 2
	}
	grid := make([]byte, gWidth*gHeight+gHeight+1)
	for i := range grid {
		if i%(gWidth+1) == 0 && i != 0 {
			grid[i] = '\n'
		} else {
			grid[i] = ' '
		}
	}
	if latRange == 0 || lonRange == 0 {
		return grid
	}
	aspect := lonRange / latRange
	if latRange > lonRange {
		aspect = latRange / lonRange
	}
	for i := range path.Len() {
		m.plotPoint(grid, path.At(i).Latitude(), path.At(i).Longitude(), minLat, minLon, latRange, lonRange, aspect, gWidth, gHeight, '#')
	}
	if position, err := m.extendedOutput.Position(); err == nil {
		m.plotPoint(grid, position.Latitude(), position.Longitude(), minLat, minLon, latRange, lonRange, aspect, gWidth, gHeight, 'X')
	}
	return grid
}

func pathBounds(path custom.MapdPathPoint_List) (float64, float64, float64, float64) {
	minLat, minLon, maxLat, maxLon := 180.0, 180.0, -180.0, -180.0
	for i := range path.Len() {
		p := path.At(i)
		minLat = min(minLat, p.Latitude())
		minLon = min(minLon, p.Longitude())
		maxLat = max(maxLat, p.Latitude())
		maxLon = max(maxLon, p.Longitude())
	}
	return minLat, minLon, maxLat, maxLon
}

func (m outputModel) plotPoint(grid []byte, latitude, longitude, minLat, minLon, latRange, lonRange, aspect float64, width, height int, marker byte) {
	y := (latitude - minLat) / latRange
	x := (lonRange - (longitude - minLon)) / lonRange
	if latRange > lonRange {
		x /= aspect
	} else {
		y /= aspect
	}
	idx := int(math.Floor(x*float64(width)) + math.Floor(y*float64(height-1))*(float64(width)+1))
	if idx%(width+1) == 0 {
		idx++
	}
	if idx >= 0 && idx < len(grid) {
		grid[idx] = marker
	}
}
