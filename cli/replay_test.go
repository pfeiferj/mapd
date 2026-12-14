package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"capnproto.org/go/capnp/v3"
	"github.com/klauspost/compress/zstd"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
)

func replayFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReplayDirectories(t *testing.T) {
	for _, prefix := range []string{"000001a3--c20ba54385--", ""} {
		dir := t.TempDir()
		seg := filepath.Join(dir, prefix+"2")
		r := replayFile(t, seg, "rlog.zst", nil)
		q := replayFile(t, seg, "qlog.bz2", nil)
		last := replayFile(t, filepath.Join(dir, prefix+"10"), "qlog", nil)
		for kind, want := range map[string][]string{autoLog: {r, last}, "qlog": {q, last}, "rlog": {r}} {
			got, err := replayFiles([]string{dir}, kind)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("%s: %v, %v; want %v", kind, got, err, want)
			}
		}
	}
}

func replayEvent(t *testing.T, timestamp time.Duration) log.Event {
	t.Helper()
	_, seg := capnp.NewSingleSegmentMessage(nil)
	e, err := log.NewRootEvent(seg)
	if err != nil {
		t.Fatal(err)
	}
	e.SetLogMonoTime(uint64(timestamp))
	e.SetValid(true)
	return e
}

func eventBytes(t *testing.T, events ...log.Event) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := capnp.NewEncoder(&buf)
	for _, e := range events {
		if err := enc.Encode(e.Message()); err != nil {
			t.Fatal(err)
		}
	}
	return buf.Bytes()
}

func replayFixture(t *testing.T) *replayModel {
	t.Helper()
	gps := replayEvent(t, time.Second)
	fix, err := gps.NewGpsLocationExternal()
	if err != nil {
		t.Fatal(err)
	}
	fix.SetLatitude(42)
	recorded := replayEvent(t, time.Second+50*time.Millisecond)
	out, err := recorded.NewMapdOut()
	if err != nil {
		t.Fatal(err)
	}
	out.SetSuggestedSpeed(17)
	internal := replayEvent(t, 2*time.Second)
	if _, err := internal.NewGpsLocation(); err != nil {
		t.Fatal(err)
	}
	z, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := []string{
		replayFile(t, dir, "first.zst", z.EncodeAll(eventBytes(t, recorded, gps), nil)),
		replayFile(t, dir, "second", eventBytes(t, internal)),
	}
	m := &replayModel{ctx: t.Context(), mode: modeBoth, files: files, speed: 1, width: 100, height: 24}
	m.engine = func(in ReplayInputs) (custom.MapdOut, custom.MapdExtendedOut, error) {
		if in.GPS.Latitude() != 42 || in.Time.UnixNano() != int64(time.Second) {
			t.Fatalf("unexpected replay input at %v", in.Time)
		}
		return out, custom.MapdExtendedOut{}, nil
	}
	return m
}

func TestReplaySegments(t *testing.T) {
	m := replayFixture(t)
	m.Update(m.Init()())
	if m.err != nil || m.recorded.out.IsValid() || !m.computed.out.IsValid() {
		t.Fatalf("first frame not in timestamp order: %v", m.err)
	}
	m.key(" ")
	m.Update(TickMsg{})
	if m.recorded.out.IsValid() {
		t.Fatal("advanced while paused")
	}
	m.key(" ")
	m.target += 50 * time.Millisecond
	load := m.advance()
	m.Update(load())
	m.target = 2 * time.Second
	m.advance()
	if m.err != nil || m.index != 2 || m.gps.Latitude() != 42 || m.recorded.out.SuggestedSpeed() != 17 {
		t.Fatalf("segment transition lost state: %v", m.err)
	}
	checkReplayPanels(t, m)
}

func checkReplayPanels(t *testing.T, m *replayModel) {
	t.Helper()
	for _, label := range []string{"Recorded", "Recomputed", "GPS trail", "finished"} {
		if !strings.Contains(m.View(), label) {
			t.Errorf("missing %q: %s", label, m.View())
		}
	}
}

func TestReplaySeek(t *testing.T) {
	m := replayFixture(t)
	m.Update(m.Init()())
	m.key(" ")
	m.key("up")
	load := m.advance()
	last := replayEvent(t, 71*time.Second)
	out, err := last.NewMapdOut()
	if err != nil {
		t.Fatal(err)
	}
	out.SetSuggestedSpeed(25)
	segment := load().(segmentReady)
	segment.events = append(segment.events, last)
	m.Update(segment)
	for _, step := range []struct {
		key     string
		seconds int
		label   string
	}{
		{"left", 50, "Suggested 17.0"},
		{"right", 60, "[2/2]"},
		{"up", 70, "Suggested 25.0"},
		{"down", 10, "Suggested 17.0"},
		{"down", 0, "[1/2]"},
	} {
		m.key(step.key)
		m.Update(TickMsg{})
		if !m.paused || m.target-m.start != time.Duration(step.seconds)*time.Second || !strings.Contains(m.View(), step.label) {
			t.Fatalf("after %s: %s", step.key, m.View())
		}
	}
}

func TestReplayTruncated(t *testing.T) {
	if _, err := decodeEvents(t.Context(), bytes.NewReader([]byte{0, 0, 0})); err == nil {
		t.Fatal("truncated frame accepted")
	}
}
