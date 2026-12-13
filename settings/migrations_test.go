package settings

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestMigrateLegacySettings(t *testing.T) {
	legacy := []byte(`{
		"settings_version": 1,
		"map_curve_speed_control_enabled": true,
		"speed_limit_control_enabled": true,
		"default_lane_width": 3.25,
		"log_level": "debug", "log_json": true,
		"speed_limit_change_requires_accept": true,
		"accept_speed_limit_timeout": 1.5,
		"speed_limit_offset": -1,
		"target_speed_jerk": 0.75,
		"target_speed_accel": 2,
		"target_speed_time_offset": 1.25,
		"vision_curve_target_lat_a": 1.75,
		"vision_curve_min_target_v": 6,
		"map_curve_target_lat_a": 2.5,
		"slow_down_for_next_speed_limit": true,
		"speed_up_for_next_speed_limit": false
	}`)
	data, err := migrateSettings(legacy)
	if err != nil {
		t.Fatal(err)
	}
	var s MapdSettings
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	if s.SettingsVersion != SettingsVersion || !s.MapCurveSpeedControlEnabled || !s.SpeedLimitControlEnabled || s.DefaultLaneWidth != 3.25 {
		t.Errorf("unexpected top-level settings: %s", data)
	}
	checkLegacyPreferences(t, &s)
	again, err := migrateSettings(data)
	if err != nil || !bytes.Equal(data, again) {
		t.Errorf("second migration changed settings: %s, err=%v", again, err)
	}
}

func checkLegacyPreferences(t *testing.T, s *MapdSettings) {
	t.Helper()
	if s.LogSettings.LogLevel != "debug" || !s.LogSettings.LogJSON {
		t.Errorf("logger = %+v", s.LogSettings)
	}
	limit := s.SpeedLimitSettings
	if !limit.SpeedLimitChangeRequiresAccept || limit.AcceptSpeedLimitTimeout != 1.5 || limit.SpeedLimitOffset != -1 {
		t.Errorf("speed limit = %+v", limit)
	}
	want := PersonalitySettings{
		TargetSpeedJerk:                         0.75,
		TargetSpeedAccel:                        2,
		CurveTargetSpeedTimeOffset:              1.25,
		SpeedLimitIncreaseTargetSpeedTimeOffset: 1.25,
		SpeedLimitDecreaseTargetSpeedTimeOffset: 1.25,
		VisionCurveTargetLatA:                   1.75,
		VisionCurveMinTargetV:                   6,
		MapCurveTargetLatA:                      2.5,
		SlowDownForNextSpeedLimit:               true,
	}
	for name, got := range map[string]PersonalitySettings{
		"relaxed":    s.Personalities.Relaxed,
		"standard":   s.Personalities.Standard,
		"aggressive": s.Personalities.Aggressive,
	} {
		if got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}

func TestMigrationPreservesOverrides(t *testing.T) {
	for _, input := range []string{
		`{"default_lane_width": 3.5}`,
		`{"settings_version": 2, "speed_limit": {"speed_limit_offset": -2}, "custom": true}`,
	} {
		got, err := migrateSettings([]byte(input))
		if err != nil || string(got) != input {
			t.Errorf("override %s became %s, err=%v", input, got, err)
		}
	}
}

func TestMigrationRejectsInvalidSettings(t *testing.T) {
	for name, input := range map[string]string{
		"invalid JSON":       `{"settings_version":`,
		"invalid v1 field":   `{"settings_version":1,"enable_speed":"fast"}`,
		"fractional version": `{"settings_version":1.5}`,
		"future version":     `{"settings_version":3}`,
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("migration panicked instead of returning an error: %v", r)
				}
			}()
			if _, err := migrateSettings([]byte(input)); err == nil {
				t.Errorf("expected an error for %s", input)
			}
		})
	}
}
