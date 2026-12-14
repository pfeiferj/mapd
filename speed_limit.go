package main

import (
	"time"

	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
	"pfeifer.dev/mapd/utils"
)

type SpeedLimitState struct {
	Limit                utils.Float32Tracker
	Suggestion           utils.Float32Tracker
	SetSpeedWhenAccepted float32
	OverrideSpeed        float32
	AcceptedLimit        float32
	NextLimit            Upcoming[float32]
}

func (s *SpeedLimitState) Init() {
	s.Limit.AllowNullLastValue = false
	s.Suggestion.AllowNullLastValue = true

	s.NextLimit = NewUpcoming(0, checkWayForSpeedLimitChange)
}

func (s *SpeedLimitState) Update(currentWay CurrentWay, car CarState) {
	if ms.Settings.SpeedLimitSettings.PressGasToOverrideSpeedLimit && car.GasPressed && car.VEgo > s.AcceptedLimit {
		s.OverrideSpeed = car.VEgo
	}
	if s.OverrideSpeed < s.AcceptedLimit {
		s.OverrideSpeed = 0
	}
	if car.SetSpeedChanging {
		s.OverrideSpeed = 0
	}
	s.UpdateLimitAcceptedState(car)
	s.UpdateAcceptedLimitValue(currentWay, car)
}

func (car CarState) sampleTime() time.Time {
	if car.UpdateTime.Time.IsZero() {
		return time.Now()
	}
	return car.UpdateTime.Time
}

func (s *SpeedLimitState) UpdateLimitAcceptedState(car CarState) {
	timeout := ms.Settings.SpeedLimitSettings.AcceptSpeedLimitTimeout
	if timeout > 0 && car.sampleTime().Sub(s.Suggestion.UpdatedTime).Seconds() > float64(timeout) {
		return
	}
	if ms.Settings.SpeedLimitSettings.PressGasToAcceptSpeedLimit && car.GasPressed {
		ms.Settings.AcceptSpeedLimit()
	}
	if ms.Settings.SpeedLimitSettings.AdjustSetSpeedToAcceptSpeedLimit && car.SetSpeed.UpdatedTime.After(s.Suggestion.UpdatedTime) {
		if ms.Settings.SpeedLimitAccepted() && s.SetSpeedWhenAccepted != car.SetSpeed.Value {
			ms.Settings.ResetSpeedLimitAccepted()
		}
		if s.SetSpeedWhenAccepted == 0 {
			s.SetSpeedWhenAccepted = car.SetSpeed.Value
			ms.Settings.AcceptSpeedLimit()
		}
	}
}

func (s *SpeedLimitState) UpdateAcceptedLimitValue(currentWay CurrentWay, car CarState) {
	suggestedSpeedUpdated := s.Suggestion.UpdateAt(s.SuggestNewSpeedLimit(currentWay, car), car.sampleTime())
	if suggestedSpeedUpdated {
		ms.Settings.ResetSpeedLimitAccepted()
		s.SetSpeedWhenAccepted = 0
	}
	if ms.Settings.SpeedLimitAccepted() {
		if s.AcceptedLimit != s.Suggestion.Value {
			s.OverrideSpeed = 0
		}
		s.AcceptedLimit = s.Suggestion.Value
	}
}

func (s *SpeedLimitState) SpeedLimitFinalSuggestion(enableSpeedActive bool, setSpeedChanging bool, vEgo float32) float32 {
	slSuggestedSpeed := s.AcceptedLimit
	if s.OverrideSpeed > 0 && s.OverrideSpeed > slSuggestedSpeed {
		slSuggestedSpeed = s.OverrideSpeed
	}
	if !ms.Settings.SpeedLimitUseEnableSpeed || enableSpeedActive {
		return slSuggestedSpeed
	} else if setSpeedChanging && ms.Settings.SpeedLimitSettings.HoldSpeedLimitWhileChangingSetSpeed && vEgo-1 < s.AcceptedLimit {
		return slSuggestedSpeed
	}
	return 0
}

func (s *SpeedLimitState) SuggestNewSpeedLimit(currentWay CurrentWay, car CarState) float32 {
	currentLimit := s.trackCurrentLimit(currentWay)
	slSuggestedSpeed := currentLimit
	if slSuggestedSpeed > 0 {
		slSuggestedSpeed += ms.Settings.SpeedLimitSettings.SpeedLimitOffset
	}
	if !(s.NextLimit.Value > 0) {
		return slSuggestedSpeed
	}
	offsetNextSpeedLimit := s.NextLimit.Value + ms.Settings.SpeedLimitSettings.SpeedLimitOffset
	nextIsLower := currentLimit > s.NextLimit.Value
	personality := ms.Settings.CurrentPersonality()
	distanceToReachSpeed := m.CalculateJerkLimitedDistanceSimple(car.VEgo, car.AEgo, offsetNextSpeedLimit, personality.TargetSpeedAccel, personality.TargetSpeedJerk)
	if nextIsLower {
		distanceToReachSpeed += personality.SpeedLimitDecreaseTargetSpeedTimeOffset * (s.NextLimit.Value + ms.Settings.SpeedLimitSettings.SpeedLimitOffset)
	} else {
		distanceToReachSpeed += personality.SpeedLimitIncreaseTargetSpeedTimeOffset * (s.NextLimit.Value + ms.Settings.SpeedLimitSettings.SpeedLimitOffset)
	}
	if s.NextLimit.TriggerDistance > distanceToReachSpeed {
		distanceToReachSpeed = s.NextLimit.TriggerDistance
	}
	if distanceToReachSpeed > s.NextLimit.TriggerDistance {
		s.NextLimit.TriggerDistance = distanceToReachSpeed + 10
	}
	enabled := personality.SpeedUpForNextSpeedLimit
	if nextIsLower {
		enabled = personality.SlowDownForNextSpeedLimit
	}
	if enabled && s.NextLimit.Distance < distanceToReachSpeed {
		return offsetNextSpeedLimit
	}
	return slSuggestedSpeed
}

func checkWayForSpeedLimitChange(state *State, parent *Upcoming[float32], way maps.NextWayResult) (valid bool, val float32) {
	nextMaxSpeed := way.Way.EffectiveMaxSpeed(way.IsForward)

	if nextMaxSpeed != state.CurrentWay.EffectiveMaxSpeed() && nextMaxSpeed > 0 {
		return true, float32(nextMaxSpeed)
	}

	return false, parent.DefaultValue
}

func checkWayForAdvisorySpeedChange(state *State, parent *Upcoming[float32], way maps.NextWayResult) (valid bool, val float32) {
	nextAdvisorySpeed := way.Way.AdvisorySpeed()

	if nextAdvisorySpeed != state.CurrentWay.Way.AdvisorySpeed() && nextAdvisorySpeed > 0 {
		return true, float32(nextAdvisorySpeed)
	}

	return false, parent.DefaultValue
}

func (s *SpeedLimitState) trackCurrentLimit(currentWay CurrentWay) float32 {
	currentLimit := ms.Settings.PrioritySpeedLimit(float32(currentWay.EffectiveMaxSpeed()))
	s.Limit.Update(currentLimit)
	if currentLimit == 0 && ms.Settings.SpeedLimitSettings.HoldLastSeenSpeedLimit {
		currentLimit = s.Limit.LastValue
	}
	return currentLimit
}
