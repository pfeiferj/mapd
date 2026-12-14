package utils

import (
	"math"
	"time"
)

// Float32Tracker records changes and optionally retains the last nonzero, non-NaN value.
type Float32Tracker struct {
	LastValue          float32
	Value              float32
	UpdatedTime        time.Time
	AllowNullLastValue bool
}

// Update reports whether the value changed and records the time of the change.
func (t *Float32Tracker) Update(val float32) (updated bool) {
	return t.UpdateAt(val, time.Now())
}

// UpdateAt records changes on the supplied clock.
func (t *Float32Tracker) UpdateAt(val float32, now time.Time) bool {
	if t.Value != val {
		if t.AllowNullLastValue || !(math.IsNaN(float64(t.Value)) || t.Value == 0) {
			t.LastValue = t.Value
		}
		t.UpdatedTime = now
		t.Value = val
		return true
	}
	return false
}
