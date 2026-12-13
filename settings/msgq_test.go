package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMsgqQueueSizeSettings(t *testing.T) {
	var s MapdSettings
	unmarshalSettings(t, defaultsJSON, &s)
	assertQueueSize(t, &s, 0, "default")
	s.MsgqQueueSize = 31
	unmarshalSettings(t, recommendedJSON, &s)
	assertQueueSize(t, &s, 0, "recommended")
	unmarshalSettings(t, []byte(`{"settings_version":2}`), &s)
	assertQueueSize(t, &s, 0, "older settings without key")
	unmarshalSettings(t, []byte(`{"msgq_queue_size":31}`), &s)
	assertQueueSize(t, &s, 31, "saved setting")
	if err := s.SetMsgqQueueSizeOverride(0); err != nil {
		t.Fatal(err)
	}
	unmarshalSettings(t, []byte(`{"msgq_queue_size":63}`), &s)
	assertQueueSize(t, &s, 0, "explicit auto override")
	data, err := json.Marshal(&s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"msgq_queue_size":63`) {
		t.Fatalf("override changed persisted setting: %s", data)
	}
}

func unmarshalSettings(t *testing.T, data []byte, settings *MapdSettings) {
	t.Helper()
	if err := json.Unmarshal(data, settings); err != nil {
		t.Fatal(err)
	}
}

func assertQueueSize(t *testing.T, settings *MapdSettings, want int64, label string) {
	t.Helper()
	if size, err := settings.EffectiveMsgqQueueSize(); err != nil || size != want {
		t.Fatalf("%s: size=%d, err=%v", label, size, err)
	}
}

func TestInvalidMsgqQueueSize(t *testing.T) {
	s := MapdSettings{MsgqQueueSize: -1}
	if _, err := s.EffectiveMsgqQueueSize(); err == nil {
		t.Fatal("negative setting accepted")
	}
	if err := s.SetMsgqQueueSizeOverride(-1); err == nil {
		t.Fatal("negative override accepted")
	}
	for _, value := range []string{"1.5", "9223372036854775808", `"31"`} {
		if err := json.Unmarshal([]byte(`{"msgq_queue_size":`+value+`}`), &s); err == nil {
			t.Fatalf("invalid value %s accepted", value)
		}
	}
}
