package main

import (
	"testing"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/log"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
)

func TestVisionTargetSpeed(t *testing.T) {
	resetSpeedSettings(t)
	ms.Settings.Personalities = ms.Personalities{
		Relaxed:    ms.PersonalitySettings{VisionCurveTargetLatA: 1, VisionCurveMinTargetV: 6},
		Standard:   ms.PersonalitySettings{VisionCurveTargetLatA: 2.25, VisionCurveMinTargetV: 7},
		Aggressive: ms.PersonalitySettings{VisionCurveTargetLatA: 4, VisionCurveMinTargetV: 8},
	}
	for _, tc := range []struct {
		profile         log.LongitudinalPersonality
		normal, minimum float32
	}{
		{log.LongitudinalPersonality_relaxed, 10, 6},
		{log.LongitudinalPersonality_standard, 15, 7},
		{log.LongitudinalPersonality_aggressive, 20, 8},
		{99, 15, 7}, // Unknown profiles fall back to standard.
	} {
		ms.Settings.SetPersonality(tc.profile)
		for curvature, want := range map[float32]float32{0: 90 * ms.MPHToMPS, 0.01: tc.normal, 1: tc.minimum} {
			if got := visionTargetSpeed(curvature); got != want {
				t.Errorf("profile %d, curvature %g: got %g, want %g", tc.profile, curvature, got, want)
			}
		}
	}
}

func curveModel(t *testing.T, yaw, speed []float32) log.ModelDataV2 {
	t.Helper()
	_, seg, err := capnp.NewMessage(capnp.SingleSegment(nil))
	if err != nil {
		t.Fatal(err)
	}
	model, err := log.NewRootModelDataV2(seg)
	if err != nil {
		t.Fatal(err)
	}
	rate, err := model.NewOrientationRate()
	if err != nil {
		t.Fatal(err)
	}
	z, err := rate.NewZ(int32(len(yaw)))
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range yaw {
		z.Set(i, v)
	}
	velocity, err := model.NewVelocity()
	if err != nil {
		t.Fatal(err)
	}
	x, err := velocity.NewX(int32(len(speed)))
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range speed {
		x.Set(i, v)
	}
	return model
}

func TestVisionCurveSpeed(t *testing.T) {
	resetSpeedSettings(t)
	ms.Settings.SetPersonality(log.LongitudinalPersonality_standard)
	ms.Settings.Personalities.Standard.VisionCurveTargetLatA = 1
	var s State
	s.Car.VEgo = 20
	s.VisionCurveMA.Init(2)
	// Paired predictions give peak |yaw rate * speed| of 4 m/s², not 8.
	sharp := curveModel(t, []float32{0.1, -0.4, 0.2}, []float32{20, 10, 5})
	mild := curveModel(t, []float32{0.05}, []float32{20})
	for i, step := range []struct {
		model log.ModelDataV2
		want  float32
	}{{sharp, 10}, {mild, 15}, {mild, 20}} {
		if got := calcVisionCurveSpeed(step.model, &s); got != step.want {
			t.Errorf("sample %d: got %g, want %g", i, got, step.want)
		}
	}
}

func TestVisionCurveIncompletePrediction(t *testing.T) {
	resetSpeedSettings(t)
	ms.Settings.SetPersonality(log.LongitudinalPersonality_standard)
	ms.Settings.Personalities.Standard.VisionCurveTargetLatA = 1
	var s State
	s.Car.VEgo = 20
	s.VisionCurveMA.Init(2)
	if got := calcVisionCurveSpeed(curveModel(t, []float32{0.2}, []float32{20}), &s); got != 10 {
		t.Fatalf("initial speed = %g, want 10", got)
	}
	for _, frame := range []struct{ yaw, speed []float32 }{
		{nil, nil},
		{[]float32{0.2, 0.3}, []float32{20}},
		{[]float32{0.2}, []float32{20, 20}},
	} {
		if got := calcVisionCurveSpeed(curveModel(t, frame.yaw, frame.speed), &s); got != 0 {
			t.Errorf("%d yaw and %d speed samples: got %g, want 0", len(frame.yaw), len(frame.speed), got)
		}
	}
	if got := calcVisionCurveSpeed(curveModel(t, []float32{0.05}, []float32{20}), &s); got != 15 {
		t.Errorf("average after invalid frames = %g, want 15 from valid speeds 10 and 20", got)
	}
}

func TestMapCurveActivation(t *testing.T) {
	var s State
	s.Car.VEgo = 20
	s.Position = m.NewPosition(40, 0)
	s.CurrentWay = CurrentWay{Way: pathWay(t, 0, 1, 5, 2, false)}
	s.CurrentWay.OnWay.IsForward = true
	nodes := s.CurrentWay.Way.Nodes
	// Nodes are about 8.5 m apart. The slower target starts outside its trigger.
	s.TargetVelocities = []Velocity{
		{Pos: nodes.At(1), Velocity: 15, TriggerDistance: 12},
		{Pos: nodes.At(3), Velocity: 10, TriggerDistance: 22},
		{Pos: nodes.At(4), Velocity: 30, TriggerDistance: 50},
	}
	check := func(want float32) {
		t.Helper()
		UpdateCurveSpeed(&s)
		if s.MapCurveSpeed != want {
			t.Errorf("map curve speed = %g, want %g", s.MapCurveSpeed, want)
		}
	}
	check(15)
	s.DistanceSinceLastPosition = 5
	check(10)
	s.TargetVelocities = s.TargetVelocities[2:]
	check(0)
	s.MapCurveSpeed = 10
	s.TargetVelocities = nil
	check(0)
}

func TestMapCurveProfileOffset(t *testing.T) {
	resetSpeedSettings(t)
	profile := ms.PersonalitySettings{TargetSpeedAccel: 2, TargetSpeedJerk: 1}
	ms.Settings.Personalities.Standard = profile
	profile.CurveTargetSpeedTimeOffset = 2
	ms.Settings.Personalities.Relaxed = profile
	var s State
	s.Car.VEgo = 20
	target := Velocity{Velocity: 10}
	ms.Settings.SetPersonality(log.LongitudinalPersonality_standard)
	base := curveTriggerDistance(&s, &target)
	ms.Settings.SetPersonality(log.LongitudinalPersonality_relaxed)
	if got := curveTriggerDistance(&s, &target); !(base > 0 && got == base+20) {
		t.Errorf("two seconds at 10 m/s should add 20 m: standard %g, relaxed %g", base, got)
	}
}
