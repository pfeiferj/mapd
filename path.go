package main

import (
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
)

type Path struct {
	Positions       []m.Position
	LaneTransitions []int
}

// Update reuses both buffers. Readers must finish before the next GPS update.
func (p *Path) Update(current *CurrentWay, next []maps.NextWayResult) {
	last := &current.Way
	p.Positions = last.AppendNodesInTravelOrder(p.Positions[:0], current.OnWay.IsForward, false)
	p.LaneTransitions = p.LaneTransitions[:0]
	for i := range next {
		way := &next[i].Way
		from, to := last.Lanes(), way.Lanes()
		if from < to || (from > to && !last.OneWay() && way.OneWay()) {
			p.LaneTransitions = append(p.LaneTransitions, len(p.Positions)-1)
		}
		p.Positions = way.AppendNodesInTravelOrder(p.Positions, next[i].IsForward, true)
		last = way
	}
}
