package settings

import "testing"

func TestPrioritySpeedLimit(t *testing.T) {
	for _, tc := range []struct {
		name, priority         string
		useMap, useExternal    bool
		mapped, external, want float32
	}{
		{"disabled", PriorityHighest, false, false, 20, 25, 0},
		{"map only", PriorityExternal, true, false, 20, 25, 20},
		{"external only", PriorityMap, false, true, 20, 25, 25},
		{"prefer map", PriorityMap, true, true, 20, 25, 20},
		{"prefer external", PriorityExternal, true, true, 20, 25, 25},
		{"missing map", PriorityMap, true, true, 0, 25, 25},
		{"missing external", PriorityExternal, true, true, 20, 0, 20},
		{"higher external", PriorityHighest, true, true, 20, 25, 25},
		{"higher map", PriorityHighest, true, true, 25, 20, 25},
		{"lower external", PriorityLowest, true, true, 25, 20, 20},
		{"lower map", PriorityLowest, true, true, 20, 25, 20},
		{"lowest ignores missing map", PriorityLowest, true, true, 0, 25, 25},
		{"lowest ignores missing external", PriorityLowest, true, true, 20, 0, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := MapdSettings{
				SpeedLimitControlEnabled:         tc.useMap,
				ExternalSpeedLimitControlEnabled: tc.useExternal,
				externalSpeedLimit:               tc.external,
			}
			s.SpeedLimitSettings.SpeedLimitPriority = tc.priority
			if got := s.PrioritySpeedLimit(tc.mapped); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
