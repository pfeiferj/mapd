package utils

import (
	"math"
	"testing"
	"testing/synctest"
	"time"
)

func TestFloat32Tracker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var tracker Float32Tracker
		start := time.Now()
		if !tracker.Update(12) || tracker.UpdatedTime != start {
			t.Fatal("first change not recorded")
		}
		time.Sleep(time.Second)
		if tracker.Update(12) || tracker.UpdatedTime != start {
			t.Error("unchanged reading refreshed timestamp")
		}
		tracker.Update(0)
		tracker.Update(float32(math.NaN()))
		if !tracker.Update(15) || tracker.Value != 15 || tracker.LastValue != 12 || tracker.UpdatedTime != time.Now() {
			t.Errorf("expected previous valid reading of 12, got %+v", tracker)
		}
	})
}

func TestFloat32TrackerAllowsNullHistory(t *testing.T) {
	tracker := Float32Tracker{AllowNullLastValue: true}
	tracker.Update(15)
	tracker.Update(0)
	tracker.Update(20)
	if tracker.LastValue != 0 {
		t.Error("zero not retained when allowed")
	}
	tracker.Update(float32(math.NaN()))
	tracker.Update(25)
	if !math.IsNaN(float64(tracker.LastValue)) {
		t.Error("NaN not retained when allowed")
	}
}

func TestUpdateTrackerIntervals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var tracker UpdateTracker
		tracker.Init(2)
		for _, step := range []struct {
			delay time.Duration
			mean  float64
		}{{250 * time.Millisecond, 0.25}, {750 * time.Millisecond, 0.5}, {time.Second, 0.875}} {
			previous := time.Now()
			time.Sleep(step.delay)
			tracker.Update()
			if tracker.LastTime != previous || tracker.Time != time.Now() || tracker.DiffMA.Estimate != step.mean {
				t.Errorf("after %v: got %+v, want mean %g seconds", step.delay, tracker, step.mean)
			}
		}
	})
}

func TestLoopRateTracker(t *testing.T) {
	var rates LoopRateTracker
	check := func(mean, slowest float64) {
		t.Helper()
		if rates.AverageRate() != mean || rates.MinRate() != slowest {
			t.Errorf("average/minimum = %g/%g Hz, want %g/%g", rates.AverageRate(), rates.MinRate(), mean, slowest)
		}
	}
	check(0, 0)
	rates.Add(150 * time.Millisecond)
	rates.Add(50 * time.Millisecond)
	check(10, 1/0.15)
	for range LoopRateTrackerSize - 2 {
		rates.Add(50 * time.Millisecond)
	}
	check(1/0.055, 1/0.15)
	rates.Add(50 * time.Millisecond)
	check(20, 20)
	rates = LoopRateTracker{}
	rates.Add(0)
	check(0, 0)
}
