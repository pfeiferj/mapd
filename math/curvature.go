package math

import (
	"errors"
	"fmt"
	m "math"
)

// Curvature associates a path position with the local bend in the road.
type Curvature struct {
	Curvature, ArcLength, Angle float64
	Pos                         Position
}

// CalculateCurvature estimates the bend at b using adjacent positions a and c.
func CalculateCurvature(a Position, b Position, c Position) Curvature {
	distanceAB := a.distanceTo(b)
	distanceAC := a.distanceTo(c)
	distanceBC := b.distanceTo(c)
	distanceProduct := distanceAB * distanceAC * distanceBC
	if distanceProduct == 0 {
		return Curvature{Pos: b}
	}

	longestSide, middleSide, shortestSide := distanceAB, distanceAC, distanceBC
	if longestSide < middleSide {
		longestSide, middleSide = middleSide, longestSide
	}
	if longestSide < shortestSide {
		longestSide, shortestSide = shortestSide, longestSide
	}
	if middleSide < shortestSide {
		middleSide, shortestSide = shortestSide, middleSide
	}

	// Sorted-side Heron arithmetic reduces cancellation for nearly straight roads.
	areaProduct := (longestSide + (middleSide + shortestSide)) *
		(shortestSide - (longestSide - middleSide)) *
		(shortestSide + (longestSide - middleSide)) *
		(longestSide + (middleSide - shortestSide))
	res := Curvature{Pos: b}
	res.Curvature = m.Sqrt(max(0, areaProduct)) / distanceProduct
	if res.Curvature == 0 {
		res.ArcLength = distanceAC
		return res
	}

	res.Angle = 2 * m.Asin(min(1, distanceAC*res.Curvature/2))
	res.ArcLength = res.Angle / res.Curvature
	return res
}

// CalculateCurvatures computes a curvature for each interior position.
func CalculateCurvatures(positions []Position) (curvatures []Curvature, err error) {
	if len(positions) < 3 {
		return []Curvature{}, fmt.Errorf("not enough points to calculate curvatures. len(points): %d", len(positions))
	}
	curvatures = make([]Curvature, len(positions)-2)

	for i := 0; i < len(positions)-2; i++ {
		curvature := CalculateCurvature(positions[i], positions[i+1], positions[i+2])

		curvatures[i] = curvature
	}

	return curvatures, nil
}

// AverageCurvatures smooths three-sample windows using arc length as the weight.
func AverageCurvatures(curvatures []Curvature) (averageCurvatures []Curvature, err error) {
	if len(curvatures) < 3 {
		return []Curvature{}, errors.New("not enough curvatures to average")
	}

	averageCurvatures = make([]Curvature, len(curvatures)-2)

	for i := 0; i < len(curvatures)-2; i++ {
		a := curvatures[i].Curvature
		b := curvatures[i+1].Curvature
		c := curvatures[i+2].Curvature
		al := curvatures[i].ArcLength
		bl := curvatures[i+1].ArcLength
		cl := curvatures[i+2].ArcLength

		if al+bl+cl == 0 {
			averageCurvatures[i] = curvatures[i+2]
			continue
		}

		avg := Curvature{Pos: curvatures[i+1].Pos}
		avg.Curvature = (a*al + b*bl + c*cl) / (al + bl + cl)
		avg.ArcLength = (curvatures[i].ArcLength + curvatures[i+1].ArcLength + curvatures[i+2].ArcLength) / 3
		avg.Angle = (curvatures[i].Angle + curvatures[i+1].Angle + curvatures[i+2].Angle) / 3
		averageCurvatures[i] = avg
	}

	return averageCurvatures, nil
}
