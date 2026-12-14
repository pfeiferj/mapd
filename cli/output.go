package cli

import (
	"bytes"
	"fmt"
	"iter"
	"math"

	tea "github.com/charmbracelet/bubbletea"
	"pfeifer.dev/mapd/cereal/custom"
	ms "pfeifer.dev/mapd/settings"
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
	position, err := m.extendedOutput.Position()
	if err != nil || !position.IsValid() {
		return nil
	}
	return mapGrid(m.width, m.height-15, mapPoint{position.Latitude(), position.Longitude()}, pathPoints(path))
}

type mapPoint struct{ lat, lon float64 }

func pathPoints(path custom.MapdPathPoint_List) iter.Seq[mapPoint] {
	return func(yield func(mapPoint) bool) {
		for i := range path.Len() {
			p := path.At(i)
			if !yield(mapPoint{p.Latitude(), p.Longitude()}) {
				return
			}
		}
	}
}

func mapGrid(width, height int, center mapPoint, points iter.Seq[mapPoint]) []byte {
	const spanMeters = 1000 * 0.3048
	if height <= 0 || width <= 0 {
		return nil
	}

	// Use odd dimensions for an exact center and two columns per row of distance.
	cy := min((height-1)/2, (width-1)/4)
	cx := 2 * cy
	stride := 2*cx + 2
	grid := bytes.Repeat([]byte{' '}, (2*cy+1)*stride-1)
	for i := stride - 1; i < len(grid); i += stride {
		grid[i] = '\n'
	}

	const metersPerDegree = ms.R * ms.ToRadians
	metersPerLon := metersPerDegree * math.Cos(center.lat*ms.ToRadians)
	for p := range points {
		north := (p.lat - center.lat) * metersPerDegree
		east := math.Remainder(p.lon-center.lon, 360) * metersPerLon
		if !(math.Abs(north) <= spanMeters/2 && math.Abs(east) <= spanMeters/2) {
			continue
		}
		x := cx + int(math.Round(east*float64(2*cx)/spanMeters))
		y := cy - int(math.Round(north*float64(2*cy)/spanMeters))
		grid[y*stride+x] = '#'
	}
	grid[cy*stride+cx] = 'X'
	return grid
}
