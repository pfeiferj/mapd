package main

import (
	"slices"
	"strconv"
	"testing"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/offline"
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
)

func pathWay(t testing.TB, start, step, count int, lanes uint8, oneWay bool) maps.Way {
	_, seg, err := capnp.NewMessage(capnp.SingleSegment(nil))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := offline.NewRootWay(seg)
	if err != nil {
		t.Fatal(err)
	}
	raw.SetLanes(lanes)
	raw.SetOneWay(oneWay)
	w := maps.NewWay(raw)
	w.Nodes.Init(func(i int) m.Position { return m.NewPosition(40, float64(start+i*step)/10000) }, count)
	return w
}

func TestTravelPath(t *testing.T) {
	var s State
	s.CurrentWay.Way = pathWay(t, 2, -1, 3, 1, false)
	s.NextWays = []maps.NextWayResult{
		{Way: pathWay(t, 5, -1, 4, 3, false)},
		{Way: pathWay(t, 5, 1, 2, 2, true), IsForward: true},
	}
	s.Path.Update(&s.CurrentWay, s.NextWays)
	positions := s.Path.Positions
	if len(positions) != 7 {
		t.Fatal(positions)
	}
	for i, p := range positions {
		if p != m.NewPosition(40, float64(i)/10000) {
			t.Fatalf("position %d: %v", i, p)
		}
	}
	if got := s.Path.LaneTransitions; !slices.Equal(got, []int{2, 5}) {
		t.Fatal(got)
	}
	s.Path.Update(&s.CurrentWay, nil)
	if !slices.Equal(s.Path.Positions, positions[:3]) || len(s.Path.LaneTransitions) != 0 {
		t.Fatal(s.Path)
	}
}

func TestTargetHistory(t *testing.T) {
	for _, n := range []int{2, 250} {
		p := m.NewPosition(1, 2)
		prev := []Velocity{{Pos: p, TriggerDistance: 3}, {Pos: p, TriggerDistance: 5}}
		s := State{TargetVelocities: append(make([]Velocity, n-2), prev...)}
		curves := make([]m.Curvature, n)
		curves[0] = m.Curvature{Pos: p, Curvature: .02}
		got := s.targetVelocities(curves, 2)
		if got[0].Velocity != 10 || got[0].TriggerDistance != 5 || got[1] != (Velocity{}) {
			t.Fatal(got)
		}
		s.TargetVelocities[n-1].TriggerDistance = 0
		if got := s.targetVelocities(curves, 2); got[0].TriggerDistance != 0 {
			t.Fatal(got)
		}
		s.TargetVelocities[n-1] = Velocity{}
		if got := s.targetVelocities(curves, 2); got[0].TriggerDistance != 3 {
			t.Fatal(got)
		}
		clear(s.TargetVelocities)
		if got := s.targetVelocities(curves, 2); got[0].TriggerDistance != 0 {
			t.Fatal(got)
		}
	}
}

func BenchmarkPath(b *testing.B) {
	for _, n := range []int{50, 250, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			var s State
			s.CurrentWay.Way = pathWay(b, 0, 1, 10, 1, false)
			s.CurrentWay.OnWay.IsForward = true
			for i := 10; i < n; i += 10 {
				w := pathWay(b, i+9, -1, 11, uint8(i/10%2+1), false)
				s.NextWays = append(s.NextWays, maps.NextWayResult{Way: w})
			}
			for b.Loop() {
				s.Path.Update(&s.CurrentWay, s.NextWays)
			}
		})
	}
}

func BenchmarkTargetVelocities(b *testing.B) {
	for _, n := range []int{50, 250, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			curves := make([]m.Curvature, n)
			prev := make([]Velocity, n)
			for i := range curves {
				p := m.NewPosition(40, float64(i)/10000)
				curves[i] = m.Curvature{Pos: p, Curvature: .02}
				prev[i] = Velocity{Pos: p, TriggerDistance: float32(i)}
			}
			s := State{TargetVelocities: prev}
			for b.Loop() {
				s.targetVelocities(curves, 2)
			}
		})
	}
}
