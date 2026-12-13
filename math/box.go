package math

import (
	"math"

	ms "pfeifer.dev/mapd/settings"
)

// Box bounds a region by minimum and maximum geographic coordinates.
type Box struct {
	MinPos Position
	MaxPos Position
}

// PosInside includes points on the boundary.
func (b *Box) PosInside(p Position) bool {
	return p.Lat() >= b.MinPos.Lat() && p.Lat() <= b.MaxPos.Lat() && p.Lon() >= b.MinPos.Lon() && p.Lon() <= b.MaxPos.Lon()
}

// GroupPos returns the coordinate used to group tiles into archive directories.
func (b *Box) GroupPos() Position {
	groupLatDirectory := math.Floor(b.MinPos.Lat()/float64(ms.GroupAreaBoxDegrees)) * ms.GroupAreaBoxDegrees
	groupLonDirectory := math.Floor(b.MinPos.Lon()/float64(ms.GroupAreaBoxDegrees)) * ms.GroupAreaBoxDegrees
	return NewPosition(groupLatDirectory, groupLonDirectory)
}

// AreaPos returns the coordinate used to identify an individual map tile.
func (b *Box) AreaPos() Position {
	areaLatDirectory := math.Floor(b.MinPos.Lat()/float64(ms.AreaBoxDegrees)) * ms.AreaBoxDegrees
	areaLonDirectory := math.Floor(b.MinPos.Lon()/float64(ms.AreaBoxDegrees)) * ms.AreaBoxDegrees
	return NewPosition(areaLatDirectory, areaLonDirectory)
}

// Overlapping reports whether the boxes intersect.
func (b *Box) Overlapping(other Box) bool {
	intersect := !(b.MinPos.Lat() > other.MaxPos.Lat() ||
		b.MaxPos.Lat() < other.MinPos.Lat() ||
		b.MinPos.Lon() > other.MaxPos.Lon() ||
		b.MaxPos.Lon() < other.MinPos.Lon())
	minInside := other.PosInside(b.MinPos)
	otherMinInside := b.PosInside(other.MinPos)
	maxInside := other.PosInside(b.MaxPos)
	otherMaxInside := b.PosInside(other.MaxPos)
	return intersect || minInside || otherMinInside || maxInside || otherMaxInside
}

// Contains reports whether both corners of other lie inside b.
func (b *Box) Contains(other Box) bool {
	otherMinInside := b.PosInside(other.MinPos)
	otherMaxInside := b.PosInside(other.MaxPos)
	return otherMinInside && otherMaxInside
}

// Equals compares the minimum and maximum positions of the boxes.
func (b *Box) Equals(other Box) bool {
	return b.MinPos.Equals(other.MinPos) && b.MaxPos.Equals(other.MaxPos)
}

// Overlap adjusts the box margins by the supplied angular distance.
func (b *Box) Overlap(overlap float64) Box {
	return Box{
		MinPos: NewPosition(b.MinPos.Lat()-overlap, b.MinPos.Lon()-overlap),
		MaxPos: NewPosition(b.MaxPos.Lat()+overlap, b.MaxPos.Lon()+overlap),
	}
}
