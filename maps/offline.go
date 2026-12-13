package maps

import (
	"log/slog"
	"math"

	"pfeifer.dev/mapd/cereal/offline"
	m "pfeifer.dev/mapd/math"
	u "pfeifer.dev/mapd/utils"

	"capnproto.org/go/capnp/v3"
)

// ReadOffline decodes a packed tile and prepares lazy access to its ways.
func ReadOffline(data []uint8) Offline {
	msg, err := capnp.UnmarshalPacked(data)
	if err != nil {
		slog.Warn("could not unmarshal offline data", "error", err)
	}
	if err == nil {
		offlineMaps, err := offline.ReadRootOffline(msg)
		if err != nil {
			slog.Warn("could not read offline message", "error", err)
			return Offline{Loaded: false}
		}
		if !offlineMaps.IsValid() {
			slog.Warn("could not read offline message", "reason", "root is not a struct")
			return Offline{Loaded: false}
		}
		// allow us to read as much as we want
		msg.ResetReadLimit(math.MaxUint64)
		ways, err := offlineMaps.Ways()
		if err != nil {
			slog.Warn("Could not read ways from offline maps", "error", err)
		}
		o := Offline{offline: offlineMaps, waysRaw: ways, Loaded: true}
		o.Ways.Init(o._wayAt, ways.Len())
		return o
	}
	return Offline{Loaded: false}
}

// Offline represents one tile and its cached geometry.
type Offline struct {
	Loaded     bool
	offline    offline.Offline
	box        u.Curry[m.Box]
	overlapBox u.Curry[m.Box]
	Ways       u.CurryList[Way]
	waysRaw    offline.Way_List
	overlap    u.Curry[float64]
}

func (o *Offline) _box() m.Box {
	return m.Box{
		MinPos: m.NewPosition(float64(o.offline.MinLat()), float64(o.offline.MinLon())),
		MaxPos: m.NewPosition(float64(o.offline.MaxLat()), float64(o.offline.MaxLon())),
	}
}

// Box returns the nominal tile bounds without the overlap margin.
func (o *Offline) Box() m.Box {
	return o.box.Value(o._box)
}

func (o *Offline) _overlapBox() m.Box {
	box := o.Box()
	return box.Overlap(o.Overlap())
}

// OverlapBox returns the bounds including the neighboring coverage margin.
func (o *Offline) OverlapBox() m.Box {
	return o.overlapBox.Value(o._overlapBox)
}

func (o *Offline) _overlap() float64 {
	return o.offline.Overlap()
}

// Overlap returns the tile margin in degrees.
func (o *Offline) Overlap() float64 {
	return o.overlap.Value(o._overlap)
}

func (o *Offline) _wayAt(index int) Way {
	return NewWay(o.waysRaw.At(index))
}
