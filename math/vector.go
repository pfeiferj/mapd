package math

import (
	m "math"
)

// Vector represents a displacement in the local coordinate plane.
type Vector struct {
	X float64
	Y float64
}

// Bearing returns the angle in radians measured from the positive Y axis toward X.
func (v *Vector) Bearing() float64 {
	return m.Atan2(v.X, v.Y)
}
