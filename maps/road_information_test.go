package maps

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/offline"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
)

func roadRecord(t *testing.T, id int64, name, ref string, points ...m.Position) offline.Way {
	t.Helper()
	_, seg, err := capnp.NewMessage(capnp.SingleSegment(nil))
	if err != nil {
		t.Fatal(err)
	}
	road, err := offline.NewRootWay(seg)
	if err != nil {
		t.Fatal(err)
	}
	road.SetId(id)
	if err := road.SetName(name); err != nil {
		t.Fatal(err)
	}
	if err := road.SetRef(ref); err != nil {
		t.Fatal(err)
	}
	nodes, err := road.NewNodes(int32(len(points)))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range points {
		nodes.At(i).SetLatitude(p.Lat())
		nodes.At(i).SetLongitude(p.Lon())
		if i == 0 {
			road.SetMinLat(p.Lat())
			road.SetMaxLat(p.Lat())
			road.SetMinLon(p.Lon())
			road.SetMaxLon(p.Lon())
			continue
		}
		road.SetMinLat(min(road.MinLat(), p.Lat()))
		road.SetMaxLat(max(road.MaxLat(), p.Lat()))
		road.SetMinLon(min(road.MinLon(), p.Lon()))
		road.SetMaxLon(max(road.MaxLon(), p.Lon()))
	}
	return road
}

func TestEffectiveRoadSpeed(t *testing.T) {
	old := ms.Settings.ConditionalSpeedLimitControlEnabled
	t.Cleanup(func() { ms.Settings.ConditionalSpeedLimitControlEnabled = old })
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		noon := time.Date(now.Year(), now.Month(), now.Day()+1, 12, 0, 0, 0, now.Location())
		time.Sleep(time.Until(noon) - time.Minute)
		const general = "36 @ (12:00-13:00)"
		const forward = "18 @ (12:00-13:00)"
		const backward = "54 @ (12:00-13:00)"
		record := roadRecord(t, 1, "School Road", "")
		record.SetMaxSpeed(20)
		record.SetMaxSpeedForward(22)
		if err := record.SetMaxSpeedConditional(general); err != nil {
			t.Fatal(err)
		}
		if err := record.SetMaxSpeedForwardConditional(forward); err != nil {
			t.Fatal(err)
		}
		road := NewWay(record)
		if road.ConditionalMaxSpeedRaw(true) != forward || road.ConditionalMaxSpeedRaw(false) != general {
			t.Fatal("directional tag should override the general tag only in its own direction")
		}
		check := func(w *Way, f, b float64) {
			t.Helper()
			gotF, gotB := w.EffectiveMaxSpeed(true), w.EffectiveMaxSpeed(false)
			if !(math.Abs(gotF-f) < 1e-4 && math.Abs(gotB-b) < 1e-4) {
				t.Errorf("at %v: forward/backward = %g/%g m/s, want %g/%g", time.Now(), gotF, gotB, f, b)
			}
		}
		ms.Settings.ConditionalSpeedLimitControlEnabled = true
		check(&road, 22, 20)
		time.Sleep(time.Minute)
		check(&road, 5, 10)
		ms.Settings.ConditionalSpeedLimitControlEnabled = false
		check(&road, 22, 20)
		ms.Settings.ConditionalSpeedLimitControlEnabled = true
		reverse := roadRecord(t, 2, "Hill Road", "")
		reverse.SetMaxSpeedBackward(18)
		if err := reverse.SetMaxSpeedBackwardConditional(backward); err != nil {
			t.Fatal(err)
		}
		hill := NewWay(reverse)
		check(&hill, 0, 15)
		time.Sleep(time.Hour)
		check(&road, 22, 20)
		check(&hill, 0, 18)
	})
}

func TestRoadHierarchy(t *testing.T) {
	for _, tc := range []struct {
		name, ref string
		lanes     uint8
		class     offline.HighwayClass
		context   RoadContext
		rank      string
	}{
		{"Main Street", "", 2, offline.HighwayClass_residential, ContextCity, "residential"},
		{"", "US-20", 2, offline.HighwayClass_primary, ContextUnknown, "primary"},
		{"", "i-80", 3, offline.HighwayClass_motorway, ContextFreeway, "trunk"},
		{"Coastal Freeway", "", 6, offline.HighwayClass_motorway, ContextFreeway, "motorway"},
	} {
		record := roadRecord(t, 1, tc.name, tc.ref)
		record.SetHighwayClass(tc.class)
		record.SetLanes(tc.lanes)
		w := NewWay(record)
		if w.HighwayClass() != tc.class || w.Context() != tc.context || w.Rank() != HighwayRank[tc.rank] {
			t.Errorf("%s %s: class=%v, context=%v, rank=%d", tc.name, tc.ref, w.HighwayClass(), w.Context(), w.Rank())
		}
	}
}
