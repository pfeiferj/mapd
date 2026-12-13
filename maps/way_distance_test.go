package maps

import (
	"math"
	"testing"

	m "pfeifer.dev/mapd/math"
)

func TestWayDistancesAroundBend(t *testing.T) {
	west := m.NewPosition(0, -0.001)
	bend := m.NewPosition(0, 0)
	north := m.NewPosition(0.001, 0)
	nodes := []m.Position{west, bend, north}
	var w Way
	w.Nodes.Init(func(i int) m.Position { return nodes[i] }, len(nodes))
	// The fix is about 11 m off the road, halfway along the first leg.
	fix := m.NewPosition(-0.0001, -0.0005)
	check := func(label string, got float32, want float64) {
		t.Helper()
		if !(math.Abs(float64(got)-want) < 0.3) {
			t.Errorf("%s: got %g m, want about %g m", label, got, want)
		}
	}
	projection, err := w.DistanceFrom(fix)
	if err != nil {
		t.Fatal(err)
	}
	check("lateral distance", projection.Distance, 11.1)
	check("full road", w.Distance(), 222.4)
	for _, tc := range []struct {
		forward     bool
		end, behind m.Position
		meters      float64
	}{
		{true, north, west, 166.8},
		{false, west, north, 55.6},
	} {
		d, err := w.DistanceToEnd(fix, tc.forward)
		if err != nil {
			t.Fatal(err)
		}
		check("remaining road", d, tc.meters)
		if _, found, err := w.DistanceToNode(fix, tc.forward, tc.behind); err != nil || found {
			t.Errorf("node behind fix: found=%t, err=%v", found, err)
		}
		distances := make(map[m.Position]float32)
		length, err := w.NodeDistances(fix, tc.forward, 30, distances)
		if err != nil {
			t.Fatal(err)
		}
		check("length excluding offset", length, tc.meters)
		check("end including offset", distances[tc.end], tc.meters+30)
		if _, ok := distances[tc.behind]; ok {
			t.Error("recorded a distance to a node behind the fix")
		}
	}
}

func TestWayDistanceNeedsSegment(t *testing.T) {
	for _, n := range []int{0, 1} {
		var w Way
		w.Nodes.Init(func(int) m.Position { return m.NewPosition(0, 0) }, n)
		if _, err := w.DistanceFrom(m.NewPosition(0, 0)); err == nil {
			t.Errorf("accepted a road with %d nodes", n)
		}
	}
}
