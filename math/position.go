package math

import (
	m "math"

	"pfeifer.dev/mapd/cereal/log"
	ms "pfeifer.dev/mapd/settings"
)

// NewPosition takes latitude followed by longitude, both in degrees.
func NewPosition(latDeg, lonDeg float64) Position {
	return Position{latitudeDeg: latDeg, longitudeDeg: lonDeg}
}

// PosFromLocation extracts coordinates from a GPS fix.
func PosFromLocation(loc log.GpsLocationData) Position {
	return Position{latitudeDeg: loc.Latitude(), longitudeDeg: loc.Longitude()}
}

// Position stores geographic coordinates in degrees.
type Position struct {
	latitudeDeg  float64
	longitudeDeg float64
}

// LatRad returns latitude in radians for trigonometric calculations.
func (p *Position) LatRad() float64 {
	return p.latitudeDeg * ms.ToRadians
}

// LonRad returns longitude in radians for trigonometric calculations.
func (p *Position) LonRad() float64 {
	return p.longitudeDeg * ms.ToRadians
}

// Lat returns latitude in degrees.
func (p *Position) Lat() float64 {
	return p.latitudeDeg
}

// Lon returns longitude in degrees.
func (p *Position) Lon() float64 {
	return p.longitudeDeg
}

// DistanceTo estimates surface distance to end in meters.
func (p *Position) DistanceTo(end Position) float32 {
	return float32(p.distanceTo(end))
}

func (p *Position) distanceTo(end Position) float64 {
	latDiff := end.LatRad() - p.LatRad()
	lonDiff := end.LonRad() - p.LonRad()
	a := m.Pow(m.Sin(latDiff/2), 2) + m.Cos(p.LatRad())*m.Cos(end.LatRad())*m.Pow(m.Sin(lonDiff/2), 2)
	a = min(1, a)
	c := 2 * m.Atan2(m.Sqrt(a), m.Sqrt(1-a))

	return ms.R * c // in metres
}

// Subtract computes a coordinate difference in degrees rather than meters.
func (p *Position) Subtract(other Position) Position {
	return Position{latitudeDeg: p.Lat() - other.Lat(), longitudeDeg: p.Lon() - other.Lon()}
}

// Add sums the latitude and longitude components independently.
func (p *Position) Add(other Position) Position {
	return Position{latitudeDeg: p.Lat() + other.Lat(), longitudeDeg: p.Lon() + other.Lon()}
}

// Scale multiplies both angular coordinates by factor.
func (p *Position) Scale(factor float64) Position {
	return Position{latitudeDeg: p.Lat() * factor, longitudeDeg: p.Lon() * factor}
}

// Dot computes the scalar product in coordinate space.
func (p *Position) Dot(other Position) float64 {
	return p.Lat()*other.Lat() + p.Lon()*other.Lon()
}

// Equals compares both geographic coordinates.
func (p *Position) Equals(other Position) bool {
	return p.Lat() == other.Lat() && p.Lon() == other.Lon()
}

// VectorTo returns the displacement from p toward end.
func (p *Position) VectorTo(end Position) Vector {
	res := Vector{}
	dlon := end.LonRad() - p.LonRad()
	res.X = m.Sin(dlon) * m.Cos(end.LatRad())
	res.Y = m.Cos(p.LatRad())*m.Sin(end.LatRad()) - (m.Sin(p.LatRad()) * m.Cos(end.LatRad()) * m.Cos(dlon))
	return res
}
