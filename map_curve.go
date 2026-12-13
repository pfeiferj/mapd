package main

import (
	"math"

	"github.com/pkg/errors"

	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
)

func UpdateCurveSpeed(s *State) {
	distances := targetDistances(s)
	first := firstForwardTarget(s)
	minValidV := float32(1000)
	for i := first; i < len(distances); i++ {
		tv := &s.TargetVelocities[i]
		d := distances[i] - s.DistanceSinceLastPosition
		if d <= 0 {
			d = distances[i]
		}
		if tv.Velocity > float64(s.Car.VEgo)+ms.CurveCalcOffset {
			continue
		}

		triggerDistance := curveTriggerDistance(s, tv)
		if d < triggerDistance {
			if tv.TriggerDistance != triggerDistance {
				tv.TriggerDistance = triggerDistance + 15
			}
			if float32(tv.Velocity) < minValidV {
				minValidV = float32(tv.Velocity)
			}
		}
	}
	if minValidV == float32(1000) {
		s.MapCurveSpeed = 0
	} else {
		s.MapCurveSpeed = minValidV
	}
}

func targetDistances(s *State) []float32 {
	nodeDistances := map[m.Position]float32{}
	pathDistance, _ := s.CurrentWay.Way.NodeDistances(s.Position, s.CurrentWay.OnWay.IsForward, 0, nodeDistances)
	for _, nextWay := range s.NextWays {
		wayDistance, _ := nextWay.Way.NodeDistances(nextWay.StartPosition, nextWay.IsForward, pathDistance, nodeDistances)
		pathDistance += wayDistance
	}

	distances := make([]float32, len(s.TargetVelocities))
	for i, tv := range s.TargetVelocities {
		d, found := nodeDistances[tv.Pos]
		if !found {
			d = s.CurrentWay.OnWay.Distance.LinePosition.Pos.DistanceTo(tv.Pos)
		}

		distances[i] = d
	}

	return distances
}

func firstForwardTarget(s *State) int {
	nodes := s.CurrentWay.Way.Nodes

	// find index of the most recent node we have driven past based on which node was used to calculate if we are on the way
	for i := 0; i < nodes.Len()-1; i++ {
		nodeStart := nodes.At(i)
		nodeEnd := nodes.At(i + 1)
		if nodeStart.Equals(s.CurrentWay.Distance.LineStart) && nodeEnd.Equals(s.CurrentWay.Distance.LineEnd) {
			passed := i
			if !s.CurrentWay.OnWay.IsForward {
				passed = nodes.Len() - 2 - i
			}
			return min(max(passed-1, 0), len(s.TargetVelocities))

		}
	}

	return 0
}

func curveTriggerDistance(s *State, tv *Velocity) float32 {
	triggerDistance := tv.TriggerDistance
	if triggerDistance == 0 {
		personality := ms.Settings.CurrentPersonality()
		triggerDistance = m.CalculateJerkLimitedDistanceSimple(s.Car.VEgo, s.Car.AEgo, float32(tv.Velocity), personality.TargetSpeedAccel, personality.TargetSpeedJerk)
		triggerDistance += personality.CurveTargetSpeedTimeOffset * float32(tv.Velocity)
	}

	return triggerDistance
}

func GetMapCurvatures(path Path) ([]m.Curvature, error) {
	positions := path.Positions

	curvatures, err := m.CalculateCurvatures(positions)
	if err != nil {
		return []m.Curvature{}, errors.Wrap(err, "could not get curvatures from points")
	}

	correctLaneTransitions(path, curvatures)

	averageCurvatures, err := m.AverageCurvatures(curvatures)
	if err != nil {
		return []m.Curvature{}, errors.Wrap(err, "could not get average curvatures from curvatures")
	}
	return averageCurvatures, nil
}

func correctLaneTransitions(path Path, curvatures []m.Curvature) {
	// Curvature i is centered on path position i+1, not position i.
	for _, junction := range path.LaneTransitions {
		if junction >= 2 {
			curvatures[junction-2].Curvature = 0.0015
			curvatures[junction-1].Curvature = 0.0015
		}
		// also include nodes within 15 meters
		for i := junction - 3; i >= 0; i-- {
			if path.Positions[junction].DistanceTo(curvatures[i].Pos) > 15 {
				break
			}
			curvatures[i].Curvature = 0.0015
		}
		// also include forward nodes within 15 meters
		for i := junction; i < len(curvatures); i++ {
			if path.Positions[junction].DistanceTo(curvatures[i].Pos) > 15 {
				break
			}
			curvatures[i].Curvature = 0.0015
		}
	}
}

type Velocity struct {
	Pos             m.Position
	Velocity        float64
	TriggerDistance float32
}

func (s *State) targetVelocities(curvatures []m.Curvature, targetLatA float64) []Velocity {
	// For short lists, the backward scan costs less than hashing both lists.
	const scanLimit = 128
	indexed := len(s.TargetVelocities) > scanLimit && len(curvatures) > scanLimit
	if indexed {
		s.indexTriggerDistances()
	}
	velocities := make([]Velocity, len(curvatures))
	for i, curv := range curvatures {
		if curv.Curvature == 0 {
			continue
		}
		v := &velocities[i]
		v.Velocity = math.Sqrt(targetLatA / curv.Curvature)
		v.Pos = curv.Pos
		if indexed {
			v.TriggerDistance = s.triggerDistances[curv.Pos]
			continue
		}
		for j := len(s.TargetVelocities) - 1; j >= 0; j-- {
			t := &s.TargetVelocities[j]
			if curv.Pos.Equals(t.Pos) {
				v.TriggerDistance = t.TriggerDistance
				break
			}
		}
	}
	return velocities
}

func (s *State) indexTriggerDistances() {
	clear(s.triggerDistances)
	// Only active triggers need storage. A later zero cancels an earlier
	// trigger at the same position, matching the old backward search.
	for _, t := range s.TargetVelocities {
		if t.TriggerDistance == 0 {
			delete(s.triggerDistances, t.Pos)
			continue
		}
		if s.triggerDistances == nil {
			s.triggerDistances = make(map[m.Position]float32)
		}
		s.triggerDistances[t.Pos] = t.TriggerDistance
	}
}
