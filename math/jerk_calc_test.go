package math

import "testing"

func TestJerkLimitedPhases(t *testing.T) {
	for _, tc := range []struct {
		name                                                 string
		initialAccel, target, rampTime, steadyTime, distance float32
	}{
		{"accelerate during ramp", 0, 11, 1, 0, 10 + 1.0/3},
		{"decelerate during ramp", 0, 9, 1, 0, 10 - 1.0/3},
		{"ramp then hold", 0, 18, 2, 1, 36 + 8.0/3},
		{"already at target acceleration", 4, 18, 0, 2, 28},
		{"already at target deceleration", -4, 2, 0, 2, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			distance, profile := CalculateJerkLimitedDistance(10, tc.initialAccel, tc.target, 4, 2)
			if profile.T1 != tc.rampTime || profile.T2 != tc.steadyTime || profile.V2 != tc.target || Abs(distance-tc.distance) > 0.00001 {
				t.Fatalf("profile %+v, want ramp %g, steady %g, final velocity %g, distance %g", profile, tc.rampTime, tc.steadyTime, tc.target, tc.distance)
			}
		})
	}
}
