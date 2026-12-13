package utils

import (
	"time"

	m "pfeifer.dev/mapd/math"
)

// UpdateTracker measures the interval between successive updates.
type UpdateTracker struct {
	LastTime time.Time
	Time     time.Time
	DiffMA   m.MovingAverage
}

// Init configures the averaging window for update intervals.
func (u *UpdateTracker) Init(maLength int) {
	u.LastTime = time.Now()
	u.Time = time.Now()
	u.DiffMA.Init(maLength)
}

// Update records the current timestamp and refreshes the interval estimate.
func (u *UpdateTracker) Update() {
	u.LastTime = u.Time
	u.Time = time.Now()
	u.DiffMA.Update(u.Time.Sub(u.LastTime).Seconds())
}
