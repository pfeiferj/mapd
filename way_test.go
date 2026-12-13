package main

import (
	"testing"
	"time"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
)

func selectionRoad(t *testing.T, id int64, a, b m.Position) maps.Way {
	t.Helper()
	w := pathWay(t, 0, 1, 2, 2, false)
	w.Way.SetId(id)
	w.Way.SetMinLat(min(a.Lat(), b.Lat()))
	w.Way.SetMaxLat(max(a.Lat(), b.Lat()))
	w.Way.SetMinLon(min(a.Lon(), b.Lon()))
	w.Way.SetMaxLon(max(a.Lon(), b.Lon()))
	w.Nodes.Init(func(i int) m.Position { return []m.Position{a, b}[i] }, 2)
	return w
}

func selectionFix(t *testing.T, lat, lon float64, bearing float32) log.GpsLocationData {
	t.Helper()
	previous := ms.Settings.DefaultLaneWidth
	t.Cleanup(func() { ms.Settings.DefaultLaneWidth = previous })
	ms.Settings.DefaultLaneWidth = 3.5
	_, seg, err := capnp.NewMessage(capnp.SingleSegment(nil))
	if err != nil {
		t.Fatal(err)
	}
	fix, err := log.NewRootGpsLocationData(seg)
	if err != nil {
		t.Fatal(err)
	}
	fix.SetLatitude(lat)
	fix.SetLongitude(lon)
	fix.SetBearingDeg(bearing)
	fix.SetHorizontalAccuracy(3)
	return fix
}

func selectionTile(ways ...maps.Way) *maps.Offline {
	tile := &maps.Offline{Loaded: true}
	tile.Ways.Init(func(i int) maps.Way { return ways[i] }, len(ways))
	return tile
}

func requireSelection(t *testing.T, got CurrentWay, err error, strategy custom.WaySelectionType, id int64) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if got.SelectionType != strategy || got.Way.ID() != id {
		t.Fatalf("got %v road %d, want %v road %d", got.SelectionType, got.Way.ID(), strategy, id)
	}
}

func TestCurrentWayTransition(t *testing.T) {
	west, junction, east := m.NewPosition(40, -0.001), m.NewPosition(40, 0), m.NewPosition(40, 0.001)
	current := CurrentWay{Way: selectionRoad(t, 1, west, junction), ConfidenceCounter: 4, LastChangeTime: time.Unix(100, 0)}
	next := selectionRoad(t, 2, junction, east)
	cross := selectionRoad(t, 3, m.NewPosition(39.999, 0), m.NewPosition(40.001, 0))
	predicted := []maps.NextWayResult{{Way: next}}
	tile := selectionTile(cross, current.Way)
	fix := selectionFix(t, 40, -0.00005, 90)
	got, err := GetCurrentWay(current, predicted, tile, fix)
	requireSelection(t, got, err, custom.WaySelectionType_current, 1)
	if got.ConfidenceCounter != 5 || got.LastChangeTime != current.LastChangeTime {
		t.Error("staying on the road should increase confidence without changing the transition time")
	}
	fix.SetLongitude(0)
	got, err = GetCurrentWay(got, predicted, tile, fix)
	requireSelection(t, got, err, custom.WaySelectionType_predicted, 2)
	if got.ConfidenceCounter != 1 || !got.LastChangeTime.After(current.LastChangeTime) || got.StartPosition != junction || got.EndPosition != east {
		t.Error("expected fresh tracking state and eastbound endpoints")
	}
}

func TestCurrentWayIntersection(t *testing.T) {
	west, east := m.NewPosition(40, -0.001), m.NewPosition(40, 0.001)
	north := selectionRoad(t, 1, m.NewPosition(39.999, 0), m.NewPosition(40.001, 0))
	horizontal := selectionRoad(t, 2, west, east)
	fix := selectionFix(t, 40, 0, 270)
	tile := selectionTile(north, horizontal)
	got, err := GetCurrentWay(CurrentWay{}, nil, tile, fix)
	if err != nil || got.SelectionType != custom.WaySelectionType_possible || got.Way.ID() != 2 || got.OnWay.IsForward || got.StartPosition != east || got.EndPosition != west {
		t.Fatalf("expected westbound match, got %v forward=%v, %v", got.SelectionType, got.OnWay.IsForward, err)
	}
	horizontal = selectionRoad(t, 3, west, east)
	horizontal.Way.SetOneWay(true)
	_, err = GetCurrentWay(CurrentWay{}, []maps.NextWayResult{{Way: horizontal}}, selectionTile(horizontal), fix)
	if err == nil {
		t.Error("accepted wrong-way travel on an eastbound one-way road")
	}
}

func TestCurrentWayParallelRoads(t *testing.T) {
	fix := selectionFix(t, 40, 0, 90)
	near := selectionRoad(t, 1, m.NewPosition(40, -0.001), m.NewPosition(40, 0.001))
	far := selectionRoad(t, 2, m.NewPosition(40.00005, -0.001), m.NewPosition(40.00005, 0.001))
	previous := selectionRoad(t, 3, m.NewPosition(40, -0.002), m.NewPosition(40, -0.001))
	for _, w := range []maps.Way{previous, far} {
		if err := w.Way.SetName("Main Street"); err != nil {
			t.Fatal(err)
		}
	}
	for _, tile := range []*maps.Offline{selectionTile(far, near), selectionTile(near, far)} {
		got, err := GetCurrentWay(CurrentWay{}, nil, tile, fix)
		if err != nil || got.Way.ID() != 1 {
			t.Errorf("expected closest road without history: %v, %v", got.SelectionType, err)
		}
		got, err = GetCurrentWay(CurrentWay{Way: previous}, nil, tile, fix)
		if err != nil || got.Way.ID() != 2 {
			t.Errorf("expected Main Street continuity despite slight GPS offset: %v, %v", got.SelectionType, err)
		}
	}
}

func TestCurrentWayEligibleAlternative(t *testing.T) {
	fix := selectionFix(t, 40, 0, 90)
	// A parallel city road about 10 m away is outside its 9 m matching tolerance.
	parallel := selectionRoad(t, 1, m.NewPosition(40.00009, -0.001), m.NewPosition(40.00009, 0.001))
	crossing := selectionRoad(t, 2, m.NewPosition(39.999, 0), m.NewPosition(40.001, 0))
	for _, tile := range []*maps.Offline{selectionTile(crossing), selectionTile(parallel, crossing)} {
		got, err := GetCurrentWay(CurrentWay{}, nil, tile, fix)
		if err != nil || got.Way.ID() != 2 {
			t.Errorf("expected crossing road with %d candidates: %v, %v", tile.Ways.Len(), got.SelectionType, err)
		}
	}
}

func TestCurrentWayGPSDrift(t *testing.T) {
	road := selectionRoad(t, 1, m.NewPosition(40, -0.001), m.NewPosition(40, 0.001))
	current := CurrentWay{Way: road, ConfidenceCounter: 4, StableDistance: 2, LastChangeTime: time.Unix(100, 0)}
	fix := selectionFix(t, 40.00014, 0, 90) // About 16 m off center, inside the extended 24 m tolerance.
	got, err := GetCurrentWay(current, nil, selectionTile(road), fix)
	requireSelection(t, got, err, custom.WaySelectionType_extended, 1)
	if got.ConfidenceCounter != 4 || got.LastChangeTime != current.LastChangeTime || got.StableDistance != 2 || !(got.Distance.Distance > 15 && got.Distance.Distance < 16) {
		t.Error("drift should update measured distance but preserve stable tracking state")
	}
	fix.SetLatitude(40.0004)
	lost, err := GetCurrentWay(got, nil, selectionTile(road), fix)
	if err == nil || lost.SelectionType != custom.WaySelectionType_fail || lost.Way.Nodes.Len() != 0 {
		t.Error("expected no match beyond extended tolerance")
	}
}
