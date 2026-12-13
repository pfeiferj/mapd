package main

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/pkg/errors"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
	"pfeifer.dev/mapd/cereal/offline"
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
)

type WayCandidate struct {
	Way              offline.Way
	OnWayResult      maps.OnWayResult
	BearingAlignment float32 // sin(bearing_delta) - lower is better
	DistanceToWay    float32
	HierarchyRank    int
	Context          maps.RoadContext
}

// Updated CurrentWay struct with stability fields
type CurrentWay struct {
	Way               maps.Way
	Distance          maps.DistanceResult
	OnWay             maps.OnWayResult
	StartPosition     m.Position
	EndPosition       m.Position
	ConfidenceCounter int
	LastChangeTime    time.Time
	StableDistance    float32
	SelectionType     custom.WaySelectionType
}

// the raw maxspeed:conditional tag for the direction of travel
func (w *CurrentWay) ConditionalMaxSpeedRaw() string {
	return w.Way.ConditionalMaxSpeedRaw(w.OnWay.IsForward)
}

func (w *CurrentWay) EffectiveMaxSpeed() float64 {
	return w.Way.EffectiveMaxSpeed(w.OnWay.IsForward)
}

func selectBestWayAdvanced(possibleWays []maps.Way, location log.GpsLocationData, currentWay maps.Way) maps.Way {
	if len(possibleWays) == 0 {
		return maps.Way{}
	}
	if len(possibleWays) == 1 {
		return possibleWays[0]
	}

	bestWay := possibleWays[0]
	bestScore := float32(-1000)

	for _, way := range possibleWays {
		onWay, err := way.OnWay(location, 1)
		if err != nil || !onWay.OnWay {
			continue
		}

		score := float32(0)

		score += float32(100 - way.Rank())

		bearingAlignment, err := way.BearingAlignment(location)
		if err == nil {
			score += (1.0 - bearingAlignment) * 50
		}

		score -= onWay.Distance.Distance * 0.1

		score = rewardContinuity(score, currentWay, way)
		if score > bestScore {
			bestScore = score
			bestWay = way
		}
	}

	return bestWay
}

func GetCurrentWay(currentWay CurrentWay, nextWays []maps.NextWayResult, offline *maps.Offline, location log.GpsLocationData) (CurrentWay, error) {
	distanceFromCurrentWay := currentWay.OnWay.Distance.Distance
	if currentWay.Way.Nodes.Len() > 1 {
		onWay, err := currentWay.Way.OnWay(location, currentWay.Way.DistanceMultiplier())
		newStableDistance := onWay.Distance.Distance
		distanceFromCurrentWay = newStableDistance
		t := onWay.Distance.LinePosition.T
		isEdge := t == 1 || t == 0
		if err == nil && onWay.OnWay && !isEdge {
			start, end := currentWay.Way.GetStartEnd(onWay.IsForward)
			return CurrentWay{
				Way:               currentWay.Way,
				Distance:          onWay.Distance,
				OnWay:             onWay,
				StartPosition:     start,
				EndPosition:       end,
				ConfidenceCounter: currentWay.ConfidenceCounter + 1,
				LastChangeTime:    currentWay.LastChangeTime,
				StableDistance:    newStableDistance,
				SelectionType:     custom.WaySelectionType_current,
			}, nil
		}
		if err != nil {
			slog.Debug("failed to check if on way", "error", err)
		}
	}

	for _, next := range nextWays {
		if match, ok := matchNewWay(next.Way, location, custom.WaySelectionType_predicted); ok {
			return match, nil
		}
	}
	possible := selectBestWayAdvanced(getPossibleWays(offline, location), location, currentWay.Way)
	if match, ok := matchNewWay(possible, location, custom.WaySelectionType_possible); ok {
		return match, nil
	}
	return extendCurrentWay(currentWay, location, distanceFromCurrentWay)
}

func rewardContinuity(score float32, currentWay, way maps.Way) float32 {
	if currentWay.Nodes.Len() > 0 {
		currentName := currentWay.WayName()
		currentRef := currentWay.WayRef()
		wayName := way.WayName()
		wayRef := way.WayRef()

		if len(currentName) > 0 && currentName == wayName {
			score += 30.0
		}
		if len(currentRef) > 0 && currentRef == wayRef {
			score += 25.0
		}
	}

	return score
}

func matchNewWay(way maps.Way, location log.GpsLocationData, source custom.WaySelectionType) (CurrentWay, bool) {
	if way.Nodes.Len() == 0 {
		return CurrentWay{}, false
	}
	match, err := way.OnWay(location, way.DistanceMultiplier())
	if err != nil {
		slog.Debug("failed to check if on way", "error", err)
		return CurrentWay{}, false
	}
	if !match.OnWay {
		return CurrentWay{}, false
	}
	start, end := way.GetStartEnd(match.IsForward)
	return CurrentWay{Way: way, Distance: match.Distance, OnWay: match, StartPosition: start, EndPosition: end, ConfidenceCounter: 1, LastChangeTime: time.Now(), StableDistance: match.Distance.Distance, SelectionType: source}, true
}

func extendCurrentWay(currentWay CurrentWay, location log.GpsLocationData, distanceFromCurrentWay float32) (CurrentWay, error) {
	if currentWay.Way.Nodes.Len() > 0 {
		onWay, err := currentWay.Way.OnWay(location, 2)
		if err == nil && onWay.OnWay {
			start, end := currentWay.Way.GetStartEnd(onWay.IsForward)
			return CurrentWay{
				Way:               currentWay.Way,
				Distance:          onWay.Distance,
				OnWay:             onWay,
				StartPosition:     start,
				EndPosition:       end,
				ConfidenceCounter: currentWay.ConfidenceCounter,
				LastChangeTime:    currentWay.LastChangeTime,
				StableDistance:    currentWay.StableDistance,
				SelectionType:     custom.WaySelectionType_extended,
			}, nil
		}
		if err != nil {
			slog.Debug("failed to check if on way", "error", err)
		}
	}

	return CurrentWay{SelectionType: custom.WaySelectionType_fail}, errors.New(fmt.Sprintf("could not find a current way, distance from last way=%f", distanceFromCurrentWay))
}

func getPossibleWays(offlineMaps *maps.Offline, location log.GpsLocationData) []maps.Way {
	possibleWays := []maps.Way{}

	for i := range offlineMaps.Ways.Len() {
		way := offlineMaps.Ways.At(i)
		onWay, err := way.OnWay(location, 2)
		if err != nil {
			slog.Debug("failed to check if on way", "error", err)
		}
		if onWay.OnWay {
			possibleWays = append(possibleWays, way)
		}
	}
	return possibleWays
}

func NextWays(location log.GpsLocationData, currentWay CurrentWay, offlineMaps *maps.Offline, isForward bool) ([]maps.NextWayResult, error) {
	nextWays := []maps.NextWayResult{}
	dist := float32(0.0)
	wayIdx := currentWay.Way
	forward := isForward
	startPos := m.NewPosition(location.Latitude(), location.Longitude())
	for dist < ms.MIN_WAY_DIST {
		d, err := wayIdx.DistanceToEnd(startPos, forward)
		if err != nil || d <= 0 {
			break
		}
		dist += d
		nw, err := wayIdx.NextWay(offlineMaps, forward)
		if err != nil {
			break
		}
		nextWays = append(nextWays, nw)
		wayIdx = nw.Way

		startPos = nw.StartPosition
		forward = nw.IsForward
	}

	if len(nextWays) == 0 {
		nextWay, err := currentWay.Way.NextWay(offlineMaps, isForward)
		if err != nil {
			return []maps.NextWayResult{}, err
		}
		nextWays = append(nextWays, nextWay)
	}

	return nextWays, nil
}
