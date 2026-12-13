package main

import m "pfeifer.dev/mapd/math"

// the current way's nodes followed by each next way's, in the direction of
// travel, with each junction node listed once
func GetStatePath(state *State) []m.Position {
	positions := state.CurrentWay.Way.NodesInTravelOrder(state.CurrentWay.OnWay.IsForward)
	for _, nextWay := range state.NextWays {
		nodes := nextWay.Way.NodesInTravelOrder(nextWay.IsForward)
		if len(nodes) > 0 {
			positions = append(positions, nodes[1:]...)
		}
	}
	return positions
}

func laneTransitions(state *State) []int {
	junctions := []int{}
	index := state.CurrentWay.Way.Nodes.Len() - 1
	lastWay := state.CurrentWay.Way
	for _, nextWay := range state.NextWays {
		if lastWay.Lanes() < nextWay.Way.Lanes() || (lastWay.Lanes() > nextWay.Way.Lanes() && !lastWay.OneWay() && nextWay.Way.OneWay()) {
			junctions = append(junctions, index)
		}
		index += nextWay.Way.Nodes.Len() - 1
		lastWay = nextWay.Way
	}

	return junctions
}
