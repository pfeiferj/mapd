// Package math provides geographic geometry, motion profiles and smoothing for mapd.
package math

import "math"

// Abs returns the magnitude of a floating-point value as a float64.
func Abs[T float64 | float32](val T) float64 {
	return math.Abs(float64(val))
}
