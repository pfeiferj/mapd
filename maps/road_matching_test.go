package maps

import (
	"testing"

	m "pfeifer.dev/mapd/math"
)

func junctionTile(ways ...Way) *Offline {
	tile := &Offline{Loaded: true}
	tile.overlapBox.Set(m.Box{MinPos: m.NewPosition(39, -1), MaxPos: m.NewPosition(41, 1)})
	tile.Ways.Init(func(i int) Way { return ways[i] }, len(ways))
	return tile
}

func TestNextWayContinuity(t *testing.T) {
	west, junction := m.NewPosition(40, -0.001), m.NewPosition(40, 0)
	east, north := m.NewPosition(40, 0.001), m.NewPosition(40.001, 0)
	current := NewWay(roadRecord(t, 1, "Main Street", "A1", west, junction))
	other := NewWay(roadRecord(t, 2, "Side Street", "B2", junction, north))
	shared := NewWay(roadRecord(t, 3, "Hill Road", "B2; A1", east, junction))
	exact := NewWay(roadRecord(t, 4, "Oak Street", "A1", junction, north))
	sameName := NewWay(roadRecord(t, 5, "Main Street", "", east, junction))
	for _, tc := range []struct {
		name    string
		ways    []Way
		id      int64
		forward bool
		end     m.Position
	}{
		{"shared route", []Way{other, shared}, 3, false, east},
		{"exact route", []Way{shared, exact}, 4, true, north},
		{"same street", []Way{exact, sameName}, 5, false, east},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := current.NextWay(junctionTile(tc.ways...), true)
			if err != nil || got.Way.Nodes.Len() == 0 {
				t.Fatalf("no continuation: %v", err)
			}
			if got.Way.ID() != tc.id || got.IsForward != tc.forward || got.StartPosition != junction || got.EndPosition != tc.end {
				t.Errorf("got road %d forward=%t, %v to %v; want road %d forward=%t to %v", got.Way.ID(), got.IsForward, got.StartPosition, got.EndPosition, tc.id, tc.forward, tc.end)
			}
		})
	}
}

func TestNextWayOneWayEntry(t *testing.T) {
	j := m.NewPosition(40, 0)
	east, north := m.NewPosition(40, 0.001), m.NewPosition(40.001, 0)
	current := NewWay(roadRecord(t, 1, "Main Street", "", j, m.NewPosition(40, -0.001)))
	incoming := roadRecord(t, 2, "Main Street", "", east, j)
	incoming.SetOneWay(true)
	wrong := NewWay(incoming)
	got, err := current.NextWay(junctionTile(current, wrong), false)
	if err != nil || got.Way.Nodes.Len() != 0 {
		t.Fatalf("expected dead end, got %d nodes, err=%v", got.Way.Nodes.Len(), err)
	}
	loop := roadRecord(t, 3, "Circle", "", j, north, east, j)
	loop.SetOneWay(true)
	got, err = current.NextWay(junctionTile(current, wrong, NewWay(loop)), false)
	if err != nil || !got.IsForward || got.Way.ID() != 3 || got.StartPosition != j || got.EndPosition != j {
		t.Errorf("expected forward entry onto closed one-way loop, forward=%t, err=%v", got.IsForward, err)
	}
}

func TestMatchingWaysSameBounds(t *testing.T) {
	// Two distinct halves of a block share a bounding box and both endpoints.
	sw, ne := m.NewPosition(40, 0), m.NewPosition(40.001, 0.001)
	current := NewWay(roadRecord(t, 1, "", "", sw, m.NewPosition(40, 0.001), ne))
	other := NewWay(roadRecord(t, 2, "", "", ne, m.NewPosition(40.001, 0), sw))
	matches, err := current.MatchingWays(junctionTile(current, other), ne)
	if err != nil || len(matches) != 1 || matches[0].ID() != 2 {
		t.Errorf("expected only road 2 at shared endpoint, got %d matches, err=%v", len(matches), err)
	}
}
