package main

import (
	"testing"
	"testing/synctest"
	"time"

	ms "pfeifer.dev/mapd/settings"
)

func resetSpeedSettings(t *testing.T) {
	t.Helper()
	previous := ms.Settings
	t.Cleanup(func() { ms.Settings = previous })
	ms.Settings = ms.MapdSettings{}
}

func limitedWay(t *testing.T, speed float64) CurrentWay {
	t.Helper()
	w := pathWay(t, 0, 1, 2, 1, false)
	w.Way.SetMaxSpeed(speed)
	return CurrentWay{Way: w}
}

func TestSuggestedSpeed(t *testing.T) {
	resetSpeedSettings(t)
	var s State
	s.Car.VCruise = 108 // 30 m/s
	s.SpeedLimit.AcceptedLimit = 24
	s.VisionCurveSpeed = 19
	s.MapCurveSpeed = 15
	check := func(want float32) {
		t.Helper()
		if got := s.SuggestedSpeed(); !(got >= want-1e-5 && got <= want+1e-5) {
			t.Errorf("suggested speed = %v, want %v", got, want)
		}
	}
	check(30)
	ms.Settings.ExternalSpeedLimitControlEnabled = true
	check(24)
	ms.Settings.ExternalSpeedLimitControlEnabled = false
	ms.Settings.SpeedLimitControlEnabled = true
	ms.Settings.VisionCurveSpeedControlEnabled = true
	ms.Settings.MapCurveSpeedControlEnabled = true
	check(15)
	ms.Settings.MapCurveUseEnableSpeed = true
	check(19)
	ms.Settings.VisionCurveUseEnableSpeed = true
	check(24)
	ms.Settings.SpeedLimitUseEnableSpeed = true
	check(30)
	s.Car.EnableSpeedActive = true
	check(15)
	s.MapCurveSpeed, s.VisionCurveSpeed = 0, -1
	check(24)
	s.Car.VCruise = 36
	check(10)
	s.Car.VCruise = 255
	s.SpeedLimit.AcceptedLimit = 0
	check(ms.MaxOPSpeed)
}

func TestSpeedLimitOverride(t *testing.T) {
	resetSpeedSettings(t)
	ms.Settings.SpeedLimitControlEnabled = true
	ms.Settings.SpeedLimitSettings.PressGasToOverrideSpeedLimit = true
	var s SpeedLimitState
	s.Init()
	way := limitedWay(t, 20)
	s.Update(way, CarState{})
	s.Update(way, CarState{GasPressed: true, VEgo: 23})
	s.Update(way, CarState{VEgo: 22})
	if got := s.SpeedLimitFinalSuggestion(false, false, 22); got != 23 {
		t.Errorf("after releasing gas = %v, want 23", got)
	}
	s.Update(limitedWay(t, 15), CarState{VEgo: 22})
	if got := s.SpeedLimitFinalSuggestion(false, false, 22); got != 15 {
		t.Errorf("after limit change = %v, want 15", got)
	}
}

func TestSpeedLimitMissingData(t *testing.T) {
	resetSpeedSettings(t)
	ms.Settings.SpeedLimitControlEnabled = true
	ms.Settings.SpeedLimitSettings.SpeedLimitOffset = 2
	ms.Settings.SpeedLimitSettings.HoldLastSeenSpeedLimit = true
	var s SpeedLimitState
	s.Init()
	for i, step := range []struct{ limit, want float32 }{
		{0, 0}, {20, 22}, {0, 22}, {0, 22}, {12, 14}, {0, 14},
	} {
		if got := s.SuggestNewSpeedLimit(limitedWay(t, float64(step.limit)), CarState{}); got != step.want {
			t.Errorf("step %d: got %v, want %v", i, got, step.want)
		}
	}
	ms.Settings.SpeedLimitSettings.HoldLastSeenSpeedLimit = false
	if got := s.SuggestNewSpeedLimit(limitedWay(t, 0), CarState{}); got != 0 {
		t.Errorf("missing limit without hold = %v, want 0", got)
	}
}

func TestSetSpeedConfirmation(t *testing.T) {
	resetSpeedSettings(t)
	ms.Settings.SpeedLimitSettings.SpeedLimitChangeRequiresAccept = true
	ms.Settings.SpeedLimitSettings.AdjustSetSpeedToAcceptSpeedLimit = true
	var s SpeedLimitState
	var car CarState
	s.Suggestion.Update(20)
	car.SetSpeed.Value = 80
	car.SetSpeed.UpdatedTime = s.Suggestion.UpdatedTime.Add(-time.Second)
	s.UpdateLimitAcceptedState(car)
	if ms.Settings.SpeedLimitAccepted() {
		t.Error("stale adjustment accepted a new suggestion")
	}
	car.SetSpeed.Value = 81
	car.SetSpeed.UpdatedTime = s.Suggestion.UpdatedTime.Add(time.Second)
	s.UpdateLimitAcceptedState(car)
	s.UpdateLimitAcceptedState(car)
	if !ms.Settings.SpeedLimitAccepted() {
		t.Error("first adjustment should accept until the next change")
	}
	car.SetSpeed.Value = 82
	car.SetSpeed.UpdatedTime = s.Suggestion.UpdatedTime.Add(2 * time.Second)
	s.UpdateLimitAcceptedState(car)
	if ms.Settings.SpeedLimitAccepted() {
		t.Error("second adjustment should reject")
	}
}

func TestSpeedLimitAcceptanceTimeout(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout float32
		delay   time.Duration
		want    float32
	}{
		{"unlimited", 0, time.Hour, 20},
		{"within window", 2, time.Second, 20},
		{"expired", 2, 3 * time.Second, 0},
		{"fractional seconds", 1.5, 1250 * time.Millisecond, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetSpeedSettings(t)
			ms.Settings.SpeedLimitControlEnabled = true
			ms.Settings.SpeedLimitSettings.SpeedLimitChangeRequiresAccept = true
			ms.Settings.SpeedLimitSettings.PressGasToAcceptSpeedLimit = true
			ms.Settings.SpeedLimitSettings.AcceptSpeedLimitTimeout = tc.timeout
			synctest.Test(t, func(t *testing.T) {
				var s SpeedLimitState
				s.Init()
				way := limitedWay(t, 20)
				s.Update(way, CarState{})
				if s.AcceptedLimit != 0 || s.Suggestion.Value != 20 {
					t.Fatal("expected a pending 20 m/s suggestion")
				}
				time.Sleep(tc.delay)
				s.Update(way, CarState{GasPressed: true})
				if s.AcceptedLimit != tc.want {
					t.Errorf("accepted limit after %v = %v, want %v", tc.delay, s.AcceptedLimit, tc.want)
				}
			})
		})
	}
}
