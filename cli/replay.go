package cli

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/urfave/cli/v3"
	"pfeifer.dev/mapd/cereal/car"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
	ms "pfeifer.dev/mapd/settings"
)

const (
	modeRecorded   = "recorded"
	modeRecomputed = "recomputed"
	modeBoth       = "both"
	autoLog        = "auto"
)

// ReplayInputs holds the latest new sample from each service for one daemon tick.
type ReplayInputs struct {
	Time      time.Time
	Car       car.CarState
	GPS       log.GpsLocationData
	Model     log.ModelDataV2
	Selfdrive log.SelfdriveState
}

// ReplayEngine runs the daemon's calculations without opening message queues.
type ReplayEngine func(ReplayInputs) (custom.MapdOut, custom.MapdExtendedOut, error)

func replayCommand(newEngine func() ReplayEngine) *cli.Command {
	return &cli.Command{
		Name: "replay", Usage: "Replay openpilot logs offline", ArgsUsage: "FILE_OR_DIRECTORY ...",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "mode", Value: modeRecorded, Usage: "recorded, recomputed or both"},
			&cli.StringFlag{Name: "log", Value: autoLog, Usage: "directory selection: auto (prefer rlog), rlog or qlog"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			m := &replayModel{ctx: ctx, mode: cmd.String("mode"), speed: 1}
			switch m.mode {
			case modeRecorded:
			case modeRecomputed, modeBoth:
				m.engine = newEngine()
			default:
				return fmt.Errorf("expected --mode recorded, recomputed or both")
			}
			files, err := replayFiles(cmd.Args().Slice(), cmd.String("log"))
			if err != nil {
				return err
			}
			m.files = files
			if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx)).Run(); err != nil {
				return err
			}
			return m.err
		},
	}
}

type replayModel struct {
	ctx              context.Context
	mode             string
	engine           ReplayEngine
	files            []string
	events           []log.Event
	start, target    time.Duration
	lastTick         time.Time
	speed            float64
	paused, external bool
	width, height    int
	err              error
	history          []replayFrame
	replayFrame
}

// Rewind the display without replaying inputs twice through the stateful engine.
type replayFrame struct {
	index              int
	now                time.Duration
	recorded, computed replayOutput
	car                car.CarState
	gps                log.GpsLocationData
	trail              []mapPoint
}

type segmentReady struct {
	events []log.Event
	err    error
}

func (m *replayModel) Init() tea.Cmd {
	ctx, path := m.ctx, m.files[m.index]
	return func() tea.Msg {
		events, err := readSegment(ctx, path)
		return segmentReady{events, err}
	}
}

func (m *replayModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		return m, m.key(msg.String())
	case segmentReady:
		if msg.err != nil {
			m.err = fmt.Errorf("%s: %w", m.files[m.index], msg.err)
			return m, tea.Quit
		}
		if len(msg.events) == 0 {
			return m, m.next()
		}
		m.events = msg.events
		m.now = max(m.now, time.Duration(m.events[0].LogMonoTime()))
		if len(m.history) == 0 {
			m.start = m.now
			m.target += m.start
		}
		m.lastTick = time.Now()
		return m, m.advance()
	case TickMsg:
		now := time.Now()
		if !m.paused {
			m.target += time.Duration(float64(now.Sub(m.lastTick)) * m.speed)
		}
		m.lastTick = now
		return m, m.advance()
	}
	return m, nil
}

var seekSteps = map[string]time.Duration{
	"left": -10 * time.Second, "right": 10 * time.Second,
	"down": -time.Minute, "up": time.Minute,
}

func (m *replayModel) finished() bool {
	return m.index == len(m.files) && m.target >= m.now
}

func (m *replayModel) key(key string) tea.Cmd {
	if delta := seekSteps[key]; delta != 0 {
		finished := m.finished()
		m.target = max(m.start, m.target+delta)
		m.lastTick = time.Now()
		if finished {
			return m.advance()
		}
		return nil
	}
	switch key {
	case "q", "esc", "ctrl+c":
		return tea.Quit
	case " ":
		m.paused = !m.paused
		m.lastTick = time.Now()
	case "+", "=":
		m.speed = min(8, m.speed*2)
	case "-":
		m.speed = max(0.25, m.speed/2)
	}
	return nil
}

func (m *replayModel) next() tea.Cmd {
	m.index++
	if m.index < len(m.files) {
		return m.Init()
	}
	if len(m.history) == 0 {
		m.err = fmt.Errorf("no valid mapd, car, GPS, model or selfdrive events found")
		return tea.Quit
	}
	m.target = m.now
	return nil
}

func (m *replayModel) advance() tea.Cmd {
	if m.finished() {
		m.target = m.now
		return nil
	}
	for len(m.events) > 0 && m.now <= m.target {
		if err := m.sample(); err != nil {
			m.err = fmt.Errorf("%s: %w", m.files[m.index], err)
			return tea.Quit
		}
		m.history = append(m.history, m.replayFrame)
		if len(m.events) == 0 {
			m.events = nil
			return m.next()
		}
		m.now += ms.LoopDelay
	}
	return tickEvery()
}

func (m *replayModel) sample() error {
	in := ReplayInputs{Time: time.Unix(0, int64(m.now))}
	for len(m.events) > 0 && time.Duration(m.events[0].LogMonoTime()) <= m.now {
		e := m.events[0]
		m.events = m.events[1:]
		if err := m.collect(e, &in); err != nil {
			return err
		}
	}
	return m.apply(in)
}

func (m *replayModel) collect(e log.Event, in *ReplayInputs) error {
	var err error
	switch e.Which() {
	case log.Event_Which_carState:
		in.Car, err = e.CarState()
	case log.Event_Which_modelV2:
		in.Model, err = e.ModelV2()
	case log.Event_Which_selfdriveState:
		in.Selfdrive, err = e.SelfdriveState()
	case log.Event_Which_gpsLocationExternal:
		in.GPS, err = e.GpsLocationExternal()
		m.external = true
	case log.Event_Which_gpsLocation:
		if !m.external {
			in.GPS, err = e.GpsLocation()
		}
	case log.Event_Which_mapdOut:
		m.recorded.out, err = e.MapdOut()
	case log.Event_Which_mapdExtendedOut:
		m.recorded.ext, err = e.MapdExtendedOut()
	}
	return err
}

func (m *replayModel) apply(in ReplayInputs) error {
	if in.Car.IsValid() {
		m.car = in.Car
	}
	if in.GPS.IsValid() {
		m.gps = in.GPS
		m.trail = append(m.trail, mapPoint{m.gps.Latitude(), m.gps.Longitude()})
		if len(m.trail) > 600 {
			m.trail = m.trail[1:]
		}
	}
	if m.engine != nil && (in.Car.IsValid() || in.GPS.IsValid() || in.Model.IsValid() || in.Selfdrive.IsValid()) {
		var err error
		m.computed.out, m.computed.ext, err = m.engine(in)
		return err
	}
	return nil
}
