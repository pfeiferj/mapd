package cereal

import (
	"os"
	"path/filepath"
	"testing"

	"pfeifer.dev/mapd/settings"
)

func TestDetectQueueSizes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if sizes := detectQueueSizes(dir); len(sizes) != 0 {
		t.Fatalf("missing files: %v", sizes)
	}
	write("services.py", `class QueueSize(IntEnum):
  SMALL = 512 * 1024  # fork default
  BIG = 12 * 1024 * 1024

class Service:
  def __init__(self, should_log, frequency, decimation=None,
               queue_size: QueueSize = QueueSize.SMALL):
    self.queue_size = queue_size

_services = {
  "can": (True, 100., 2053),
  'mapdOut': (True, 20., None, QueueSize.BIG), # explicit
  "gpsLocation": (True, 1.),
  "custom": (False, 20., 1, 409600),
  "unknown": (True, 1., 1, QueueSize.INVALID),
  "invalid": (True, 1., 1, 0),
  "overflow": (True, 1., 1, 9223372036854775807 * 2),
  # "comment": (True, 1.),
}`)
	write("services.h", `
  { "can", {"can", true, 100.000000, 2053, 3145728}},
  { "modelV2", {"modelV2", true, 20.000000, -1, 4194304}},
  { "custom", {"custom", false, 20, 1, 0}},
  { "legacy", {"legacy", true, 10, 100}},`)
	sizes := detectQueueSizes(dir)
	for name, want := range map[string]int64{
		"can": 3145728, "modelV2": 4194304, "mapdOut": 12 * 1024 * 1024,
		"gpsLocation": 512 * 1024, "custom": 409600,
	} {
		if got := sizes.segmentSize(name); got != want {
			t.Errorf("%s: got %d, want %d", name, got, want)
		}
	}
	for _, name := range []string{"legacy", "unknown", "invalid", "overflow", "comment", "mapdIn"} {
		if got, want := sizes.segmentSize(name), settings.GetSegmentSize(name); got != want {
			t.Errorf("%s: got %d, want fallback %d", name, got, want)
		}
	}
}

func TestLegacyServiceTuples(t *testing.T) {
	sizes := make(queueSizes)
	parseServiceTuples(`  "can": (True, 100., 2053),`, sizes)
	if len(sizes) != 0 {
		t.Fatalf("unexpected sizes from legacy service: %v", sizes)
	}
}
