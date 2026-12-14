package main

import (
	"testing"
	"time"

	"capnproto.org/go/capnp/v3"
	"pfeifer.dev/mapd/cereal/car"
	"pfeifer.dev/mapd/cereal/log"
	"pfeifer.dev/mapd/cli"
	ms "pfeifer.dev/mapd/settings"
)

func TestReplayEngine(t *testing.T) {
	previous := ms.Settings
	t.Cleanup(func() { ms.Settings = previous })
	ms.Settings.Default()
	_, seg := capnp.NewSingleSegmentMessage(nil)
	cs, err := car.NewRootCarState(seg)
	if err != nil {
		t.Fatal(err)
	}
	cs.SetVCruise(72)
	gps, err := log.NewGpsLocationData(seg)
	if err != nil {
		t.Fatal(err)
	}
	gps.SetLatitude(12)
	gps.SetLongitude(-130)
	engine := newReplayEngine()
	out, ext, err := engine(cli.ReplayInputs{Time: time.Unix(100, 0), Car: cs, GPS: gps})
	if err != nil {
		t.Fatal(err)
	}
	pos, err := ext.Position()
	if err != nil || pos.Latitude() != 12 || pos.Longitude() != -130 || out.SuggestedSpeed() != 20 {
		t.Fatalf("unexpected output: %v, %v, %v", pos, out.SuggestedSpeed(), err)
	}
}
