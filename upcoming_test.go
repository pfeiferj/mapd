package main

import (
	"testing"

	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
)

func TestUpcomingRoadChanges(t *testing.T) {
	resetSpeedSettings(t)
	var s State
	s.Init()
	s.CurrentWay = limitedWay(t, 20)
	s.CurrentWay.OnWay.IsForward = true
	s.Position = m.NewPosition(40, 0)
	if err := s.CurrentWay.Way.Way.SetHazard("curve"); err != nil {
		t.Fatal(err)
	}
	s.CurrentWay.Way.Way.SetAdvisorySpeed(16)
	first := pathWay(t, 1, 1, 3, 1, false)
	first.Way.SetMaxSpeed(20)
	first.Way.SetAdvisorySpeed(16)
	if err := first.Way.SetHazard("curve"); err != nil {
		t.Fatal(err)
	}
	second := pathWay(t, 4, -1, 2, 1, false)
	second.Way.SetMaxSpeedForward(25)
	second.Way.SetMaxSpeedBackward(12)
	second.Way.SetAdvisorySpeed(10)
	if err := second.Way.SetHazard("dip"); err != nil {
		t.Fatal(err)
	}
	start := m.NewPosition(40, 0.0003)
	s.NextWays = []maps.NextWayResult{
		{Way: first, IsForward: true, StartPosition: m.NewPosition(40, 0.0001)},
		{Way: second, IsForward: false, StartPosition: start},
	}
	s.DistanceSinceLastPosition = 5
	checkUpcomingChanges(t, &s, start)
	checkUpcomingDrift(t, &s)
	checkUpcomingReset(t, &s)
}

func checkUpcomingChanges(t *testing.T, s *State, start m.Position) {
	t.Helper()
	limit := &s.SpeedLimit.NextLimit
	limit.Update(s)
	s.NextHazard.Update(s)
	s.NextAdvisorySpeed.Update(s)
	if limit.Value != 12 || s.NextHazard.Value != "dip" || s.NextAdvisorySpeed.Value != 10 {
		t.Fatalf("next limit, hazard, advisory = %v, %q, %v", limit.Value, s.NextHazard.Value, s.NextAdvisorySpeed.Value)
	}
	// At 40 degrees latitude, 0.0003 degrees longitude is about 25.6 m.
	if limit.Position != start || !(limit.Distance > 20 && limit.Distance < 21) || limit.RawDistance != limit.Distance {
		t.Fatalf("change at %v, distance %v (raw %v)", limit.Position, limit.Distance, limit.RawDistance)
	}
}

func checkUpcomingDrift(t *testing.T, s *State) {
	t.Helper()
	limit := &s.SpeedLimit.NextLimit
	previous := limit.Distance
	limit.TriggerDistance = 30
	s.DistanceSinceLastPosition = 0
	limit.Update(s)
	if limit.Distance != previous || limit.RawDistance <= previous || limit.TriggerDistance != 30 {
		t.Errorf("small GPS regression: distance %v, raw %v, trigger %v", limit.Distance, limit.RawDistance, limit.TriggerDistance)
	}
}

func checkUpcomingReset(t *testing.T, s *State) {
	t.Helper()
	limit := &s.SpeedLimit.NextLimit
	s.NextWays = s.NextWays[:1]
	limit.Update(s)
	if limit.Value != 0 || limit.Position != (m.Position{}) || limit.Distance != 0 || limit.RawDistance != 0 || limit.TriggerDistance != 0 {
		t.Error("stale speed change retained after reroute")
	}
	s.NextWays = nil
	s.NextHazard.Update(s)
	s.NextAdvisorySpeed.Update(s)
	if s.NextHazard.Value != "" || s.NextAdvisorySpeed.Value != 0 {
		t.Error("stale hazard or advisory retained after losing route")
	}
}
