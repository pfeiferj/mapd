package main

import (
	"slices"
	"testing"

	m "pfeifer.dev/mapd/math"
)

func straightPath(meters []int, junction int) Path {
	path := Path{LaneTransitions: []int{junction}}
	for _, distance := range meters {
		path.Positions = append(path.Positions, m.NewPosition(0, float64(distance)/111320))
	}
	return path
}

func TestCorrectLaneTransitions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		meters    []int
		junction  int
		corrected []int
	}{
		{"uneven spacing", []int{-60, -35, -12, -5, 0, 8, 40, 65, 90}, 4, []int{-12, -5, 0, 8}},
		{"first interior junction", []int{-30, 0, 8, 40, 60}, 1, []int{0, 8}},
		{"last interior junction", []int{-60, -12, -5, 0, 30}, 3, []int{-12, -5, 0}},
		{"distant predecessor", []int{-60, -40, 0, 30, 60}, 2, []int{0}},
		{"symmetric cutoff", []int{-30, -16, -14, 0, 14, 16, 30}, 3, []int{-14, 0, 14}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := straightPath(tc.meters, tc.junction)
			curves, err := m.CalculateCurvatures(path.Positions)
			if err != nil {
				t.Fatal(err)
			}
			correctLaneTransitions(path, curves)
			var got []int
			for i, curve := range curves {
				if curve.Curvature == 0.0015 {
					got = append(got, tc.meters[i+1])
				}
			}
			if !slices.Equal(got, tc.corrected) {
				t.Errorf("corrected offsets (m): got %v, want %v", got, tc.corrected)
			}
		})
	}
}
