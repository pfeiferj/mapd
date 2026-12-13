package math

import (
	"math"
	"testing"
)

func TestSurfaceDistance(t *testing.T) {
	origin := NewPosition(0, 0)
	for _, tc := range []struct {
		name              string
		a, b              Position
		meters, tolerance float64
	}{
		{"same point", origin, origin, 0, 0},
		{"equator", origin, NewPosition(0, 0.001), 111.2, 0.2},
		{"high latitude", NewPosition(60, 0), NewPosition(60, 0.001), 55.6, 0.1},
		{"date line", NewPosition(0, 179.999), NewPosition(0, -179.999), 222.4, 0.4},
		{"antipodes", origin, NewPosition(0, 180), 20015000, 30000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.a.DistanceTo(tc.b)
			if !(math.Abs(float64(got)-tc.meters) <= tc.tolerance) || got != tc.b.DistanceTo(tc.a) {
				t.Errorf("distances %g and %g m, want %g ± %g m", got, tc.b.DistanceTo(tc.a), tc.meters, tc.tolerance)
			}
		})
	}
}

func TestInitialBearing(t *testing.T) {
	origin := NewPosition(0, 0)
	for _, tc := range []struct {
		from, to Position
		degrees  float64
	}{
		{origin, NewPosition(1, 0), 0},
		{origin, NewPosition(0, 1), 90},
		{origin, NewPosition(-1, 0), 180},
		{origin, NewPosition(0, -1), -90},
		{NewPosition(0, 179.9), NewPosition(0, -179.9), 90},
		{NewPosition(0, -179.9), NewPosition(0, 179.9), -90},
	} {
		v := tc.from.VectorTo(tc.to)
		if got := v.Bearing() * 180 / math.Pi; !(math.Abs(got-tc.degrees) < 1e-6) {
			t.Errorf("%v to %v: got %g°, want %g°", tc.from, tc.to, got, tc.degrees)
		}
	}
}

func TestSegmentProjection(t *testing.T) {
	a, b := NewPosition(0, -1), NewPosition(0, 1)
	line := Line{Start: a, End: b}
	for _, tc := range []struct {
		query, want Position
		fraction    float64
	}{
		{NewPosition(1, -2), a, 0},
		{NewPosition(1, -0.5), NewPosition(0, -0.5), 0.25},
		{NewPosition(-1, 2), b, 1},
	} {
		got := line.NearestPosition(tc.query)
		if got.Pos != tc.want || got.T != tc.fraction {
			t.Errorf("projection of %v = %+v, want %v at %g", tc.query, got, tc.want, tc.fraction)
		}
	}
}

func TestCoincidentEndpoints(t *testing.T) {
	p := NewPosition(40, -73)
	line := Line{Start: p, End: p}
	got := line.NearestPosition(NewPosition(40.001, -73))
	if got.Pos != p || !(got.T >= 0 && got.T <= 1) {
		t.Errorf("only possible projection is %v with a bounded fraction, got %+v", p, got)
	}
}

func TestBoxBoundaries(t *testing.T) {
	box := Box{MinPos: NewPosition(-1, -1), MaxPos: NewPosition(1, 1)}
	for _, tc := range []struct {
		other               Box
		overlaps, contained bool
	}{
		{box, true, true},
		{Box{NewPosition(-1, 0), NewPosition(0, 1)}, true, true},
		{Box{NewPosition(1, 1), NewPosition(2, 2)}, true, false},
		{Box{NewPosition(-2, -0.5), NewPosition(2, 0.5)}, true, false},
		{Box{NewPosition(-1, 1.01), NewPosition(1, 2)}, false, false},
	} {
		if box.Overlapping(tc.other) != tc.overlaps || tc.other.Overlapping(box) != tc.overlaps || box.Contains(tc.other) != tc.contained {
			t.Errorf("box %v: want symmetric overlap %t, containment %t", tc.other, tc.overlaps, tc.contained)
		}
	}
}
