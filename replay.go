package main

import (
	"time"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cli"
	ms "pfeifer.dev/mapd/settings"
)

func newReplayEngine() cli.ReplayEngine {
	var state State
	state.Init()
	var lastLoad time.Time
	var extended custom.MapdExtendedOut
	firstCar := true
	return func(in cli.ReplayInputs) (custom.MapdOut, custom.MapdExtendedOut, error) {
		if firstCar && in.Car.IsValid() {
			state.Car.UpdateTime.Time = in.Time.Add(-ms.LoopDelay)
			firstCar = false
		}
		if in.Car.IsValid() {
			state.updateCarAt(in.Car, in.Time)
			UpdateCurveSpeed(&state)
		}
		if in.Model.IsValid() {
			state.VisionCurveSpeed = calcVisionCurveSpeed(in.Model, &state)
		}
		if in.Selfdrive.IsValid() {
			ms.Settings.SetPersonality(in.Selfdrive.Personality())
		}
		if in.GPS.IsValid() {
			state.updatePositionAt(in.GPS, &lastLoad, in.Time)
			var err error
			extended, err = replayPath(&state)
			if err != nil {
				return custom.MapdOut{}, extended, err
			}
		}
		out, err := replaySnapshot(&state)
		return out, extended, err
	}
}

func replaySnapshot(state *State) (custom.MapdOut, error) {
	_, seg := capnp.NewSingleSegmentMessage(nil)
	out, err := custom.NewRootMapdOut(seg)
	if err != nil {
		return out, err
	}
	return out, state.fillOutput(out)
}

func replayPath(state *State) (custom.MapdExtendedOut, error) {
	_, seg := capnp.NewSingleSegmentMessage(nil)
	out, err := custom.NewRootMapdExtendedOut(seg)
	if err != nil {
		return out, err
	}
	ext := ExtendedState{state: state}
	if err := ext.setPosition(out); err != nil {
		return out, err
	}
	if state.Data.Loaded {
		ext.setPath(out)
	}
	return out, nil
}
