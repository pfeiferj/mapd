package cli

import (
	"testing"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/custom"
)

func TestLiveMapGrid(t *testing.T) {
	_, seg := capnp.NewSingleSegmentMessage(nil)
	out, err := custom.NewRootMapdExtendedOut(seg)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := out.NewPosition()
	if err != nil {
		t.Fatal(err)
	}
	pos.SetLatitude(60)
	pos.SetLongitude(-100)
	m := outputModel{extendedOutput: out, width: 10, height: 20}
	if got := string(m.renderGrid(custom.MapdPathPoint_List{})); got != "         \n         \n    X    \n         \n         " {
		t.Fatalf("empty path:\n%s", got)
	}

	// At 60 degrees latitude, 0.00137 degrees longitude is about 250 feet.
	points := [][2]float64{{60, -100}, {60.00136, -100}, {60, -99.99863}, {60, -100.0028}}
	path, err := out.NewPath(int32(len(points)))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range points {
		path.At(i).SetLatitude(p[0])
		path.At(i).SetLongitude(p[1])
	}
	want := "    #    \n         \n    X #  \n         \n         "
	if got := string(m.renderGrid(path)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
