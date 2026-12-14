package main

import (
	"fmt"
	"time"

	"pfeifer.dev/mapd/cereal"
	"pfeifer.dev/mapd/cereal/car"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
)

type State struct {
	Publisher                 *cereal.Publisher[custom.MapdOut]
	Data                      maps.Offline
	Car                       CarState
	CurrentWay                CurrentWay
	SpeedLimit                SpeedLimitState
	NextWays                  []maps.NextWayResult
	Path                      Path
	Position                  m.Position
	Curvatures                []m.Curvature
	TargetVelocities          []Velocity
	triggerDistances          map[m.Position]float32
	DistanceSinceLastPosition float32
	VisionCurveSpeed          float32
	MapCurveSpeed             float32
	VisionCurveMA             m.MovingAverage
	NextAdvisorySpeed         Upcoming[float32]
	NextHazard                Upcoming[string]
}

func (s *State) Init() {
	s.Car.Init()
	s.VisionCurveMA.Init(20)
	s.NextHazard = NewUpcoming("", checkWayForHazardChange)
	s.NextAdvisorySpeed = NewUpcoming(0, checkWayForAdvisorySpeedChange)
	s.SpeedLimit.Init()
}

func (s *State) SuggestedSpeed() float32 {
	suggestedSpeed := min(s.Car.VCruise*ms.KPHToMPS, ms.MaxOPSpeed)

	if ms.Settings.SpeedLimitControlEnabled || ms.Settings.ExternalSpeedLimitControlEnabled {
		slSuggestedSpeed := s.SpeedLimit.SpeedLimitFinalSuggestion(s.Car.EnableSpeedActive, s.Car.SetSpeedChanging, s.Car.VEgo)
		if suggestedSpeed > slSuggestedSpeed && slSuggestedSpeed > 0 {
			suggestedSpeed = slSuggestedSpeed
		}
	}
	suggestedSpeed = s.applyCurveLimits(suggestedSpeed)
	if suggestedSpeed < 0 {
		suggestedSpeed = 0
	}
	return suggestedSpeed
}

func (s *State) UpdateCarState(carData car.CarState) {
	s.updateCarAt(carData, time.Now())
}

func (s *State) updateCarAt(carData car.CarState, now time.Time) {
	s.Car.updateAt(carData, now)
	s.DistanceSinceLastPosition += float32(s.Car.UpdateTime.DiffMA.Estimate) * s.Car.VEgo
	s.SpeedLimit.NextLimit.Update(s)
	s.NextAdvisorySpeed.Update(s)
	s.NextHazard.Update(s)
	s.SpeedLimit.Update(s.CurrentWay, s.Car)
}

func (s *State) Send() error {
	msg, output := s.Publisher.NewMessage(true)
	if err := s.fillOutput(output); err != nil {
		return err
	}
	s.Publisher.Publish(msg)
	return nil
}

func (s *State) fillOutput(output custom.MapdOut) error {
	id := s.CurrentWay.Way.ID()
	output.SetWayId(id)
	output.SetIsForward(s.CurrentWay.OnWay.IsForward)

	if err := output.SetWayName(s.CurrentWay.Way.WayName()); err != nil {
		return fmt.Errorf("set way name: %w", err)
	}
	if err := output.SetWayRef(s.CurrentWay.Way.WayRef()); err != nil {
		return fmt.Errorf("set way ref: %w", err)
	}
	if err := output.SetRoadName(s.CurrentWay.Way.Name()); err != nil {
		return fmt.Errorf("set road name: %w", err)
	}

	maxSpeed := s.CurrentWay.EffectiveMaxSpeed()
	output.SetSpeedLimit(float32(maxSpeed))

	if err := output.SetConditionalSpeedLimit(s.CurrentWay.ConditionalMaxSpeedRaw()); err != nil {
		return fmt.Errorf("set conditional speed limit: %w", err)
	}

	output.SetSpeedLimitSuggestedSpeed(s.SpeedLimit.Suggestion.Value)

	output.SetNextSpeedLimit(s.SpeedLimit.NextLimit.Value)
	output.SetNextSpeedLimitDistance(s.SpeedLimit.NextLimit.Distance)

	if err := output.SetHazard(s.CurrentWay.Way.Hazard()); err != nil {
		return fmt.Errorf("set hazard: %w", err)
	}
	if err := output.SetNextHazard(s.NextHazard.Value); err != nil {
		return fmt.Errorf("set next hazard: %w", err)
	}
	output.SetNextHazardDistance(s.NextHazard.Distance)

	advisorySpeed := s.CurrentWay.Way.AdvisorySpeed()
	output.SetAdvisorySpeed(float32(advisorySpeed))

	output.SetNextAdvisorySpeed(s.NextAdvisorySpeed.Value)
	output.SetNextAdvisorySpeedDistance(s.NextAdvisorySpeed.Distance)

	oneWay := s.CurrentWay.Way.OneWay()
	output.SetOneWay(oneWay)

	lanes := s.CurrentWay.Way.Lanes()
	output.SetLanes(uint8(lanes))

	output.SetTileLoaded(s.Data.Loaded)

	output.SetRoadContext(custom.RoadContext(s.CurrentWay.Way.Context()))
	output.SetHighwayClass(custom.HighwayClass(s.CurrentWay.Way.HighwayClass()))
	output.SetEstimatedRoadWidth(s.CurrentWay.Way.Width())
	output.SetVisionCurveSpeed(s.VisionCurveSpeed)
	output.SetMapCurveSpeed(s.MapCurveSpeed)

	output.SetSuggestedSpeed(s.SuggestedSpeed())
	output.SetDistanceFromWayCenter(float32(s.CurrentWay.OnWay.Distance.Distance))

	output.SetWaySelectionType(s.CurrentWay.SelectionType)
	output.SetSpeedLimitAccepted(ms.Settings.SpeedLimitAccepted())

	return nil
}

func applyCurveLimit(speed, limit float32) float32 {
	if limit > 0 && (speed == 0 || limit < speed) {
		return limit
	}
	return speed
}

func (s *State) applyCurveLimits(suggestedSpeed float32) float32 {
	if ms.Settings.VisionCurveSpeedControlEnabled && (!ms.Settings.VisionCurveUseEnableSpeed || s.Car.EnableSpeedActive) {
		suggestedSpeed = applyCurveLimit(suggestedSpeed, s.VisionCurveSpeed)
	}
	if ms.Settings.MapCurveSpeedControlEnabled && (!ms.Settings.MapCurveUseEnableSpeed || s.Car.EnableSpeedActive) {
		suggestedSpeed = applyCurveLimit(suggestedSpeed, s.MapCurveSpeed)
	}
	return suggestedSpeed
}
