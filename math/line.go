package math

// Line represents a finite segment between geographic positions.
type Line struct {
	Start, End Position
}

// LinePosition pairs a projected point with its fraction along the segment.
type LinePosition struct {
	Pos Position
	T   float64
}

// NearestPosition projects pos onto the segment, clamping to its endpoints.
func (l *Line) NearestPosition(pos Position) LinePosition {
	AB := l.End.Subtract(l.Start)
	lengthSquared := AB.Dot(AB)
	if lengthSquared == 0 {
		return LinePosition{Pos: l.Start, T: 0}
	}
	AP := pos.Subtract(l.Start)
	t := AP.Dot(AB) / lengthSquared

	t = max(0, min(1, t))
	closest := l.Start.Add(AB.Scale(t))
	return LinePosition{Pos: closest, T: t}
}
