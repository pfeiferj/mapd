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

func GetStateCurvatures(state *State) ([]m.Curvature, error) {
	positions := GetStatePath(state)

	curvatures, err := m.CalculateCurvatures(positions)
	if err != nil {
		return []m.Curvature{}, errors.Wrap(err, "could not get curvatures from points")
	}

	// set the merge nodes to be straight to help balance out issues with map representation
	for _, junction := range laneTransitions(state) {
		if junction >= 2 {
			curvatures[junction-2].Curvature = 0.0015
			curvatures[junction-1].Curvature = 0.0015
		}
		// also include nodes within 15 meters
		for i := junction - 3; i >= 0; i-- {

			if positions[junction].DistanceTo(positions[i]) > 15 {
				break
			}
			curvatures[i].Curvature = 0.0015
		}
		// also include forward nodes within 15 meters
		for i := junction; i < len(curvatures); i++ {
			if positions[junction].DistanceTo(positions[i]) > 15 {
				break
			}
			curvatures[i].Curvature = 0.0015
		}
	}

	averageCurvatures, err := m.AverageCurvatures(curvatures)
	if err != nil {
		return []m.Curvature{}, errors.Wrap(err, "could not get average curvatures from curvatures")
	}
	return averageCurvatures, nil
}

type Velocity struct {
	Pos             m.Position
	Velocity        float64
	TriggerDistance float32
}

func GetTargetVelocities(curvatures []m.Curvature, previousTargets []Velocity) (velocities []Velocity) {
	velocities = make([]Velocity, len(curvatures))
	for i, curv := range curvatures {
		if curv.Curvature == 0 {
			continue
		}
		velocities[i].Velocity = math.Pow(float64(ms.Settings.CurrentPersonality().MapCurveTargetLatA)/curv.Curvature, 1.0/2)
		velocities[i].Pos = curv.Pos
		for _, t := range previousTargets {
			if velocities[i].Pos.Equals(t.Pos) {
				velocities[i].TriggerDistance = t.TriggerDistance
			}
		}
	}
	return velocities
}
