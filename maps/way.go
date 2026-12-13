package maps

import (
	"math"
	"strings"
	"time"

	"github.com/pkg/errors"

	"pfeifer.dev/mapd/cereal/log"
	"pfeifer.dev/mapd/cereal/offline"
	m "pfeifer.dev/mapd/math"
	ms "pfeifer.dev/mapd/settings"
	u "pfeifer.dev/mapd/utils"
)

const motorwayTag = "motorway"

// RoadContext distinguishes freeway and city driving for connection ranking.
type RoadContext int

// ContextFreeway and the other contexts select road-specific matching heuristics.
const (
	ContextFreeway RoadContext = iota
	ContextCity
	ContextUnknown
)

// HighwayRank assigns lower ranks to major roads.
var HighwayRank = map[string]int{
	motorwayTag:      0,
	"motorway_link":  1,
	"trunk":          10,
	"trunk_link":     11,
	"primary":        20,
	"primary_link":   21,
	"secondary":      30,
	"secondary_link": 31,
	"tertiary":       40,
	"tertiary_link":  41,
	"unclassified":   50,
	"residential":    60,
	"living_street":  61,
}

// HighwayTagToClass maps OSM highway tags to offline classes.
var HighwayTagToClass = map[string]offline.HighwayClass{
	motorwayTag:      offline.HighwayClass_motorway,
	"motorway_link":  offline.HighwayClass_motorwayLink,
	"trunk":          offline.HighwayClass_trunk,
	"trunk_link":     offline.HighwayClass_trunkLink,
	"primary":        offline.HighwayClass_primary,
	"primary_link":   offline.HighwayClass_primaryLink,
	"secondary":      offline.HighwayClass_secondary,
	"secondary_link": offline.HighwayClass_secondaryLink,
	"tertiary":       offline.HighwayClass_tertiary,
	"tertiary_link":  offline.HighwayClass_tertiaryLink,
	"unclassified":   offline.HighwayClass_unclassified,
	"residential":    offline.HighwayClass_residential,
	"living_street":  offline.HighwayClass_livingStreet,
}

// HighwayClassFromTag maps an OSM highway value to its offline class.
func HighwayClassFromTag(tag string) offline.HighwayClass {
	if class, ok := HighwayTagToClass[tag]; ok {
		return class
	}
	return offline.HighwayClass_unknown
}

// LaneCountPriority weights lane counts when comparing roads.
var LaneCountPriority = map[uint8]int{
	8: 110, // Major freeway
	6: 100, // Freeway
	5: 95,
	4: 90, // Major arterial
	3: 70, // Arterial
	2: 50, // Collector/local
	1: 40, // Local street
	0: 30, // Unknown
}

// OnWayResult describes a GPS match, direction and closest road segment.
type OnWayResult struct {
	OnWay     bool
	Distance  DistanceResult
	IsForward bool
}

// DistanceResult locates the closest segment and the projection onto it.
type DistanceResult struct {
	LineStart    m.Position
	LineEnd      m.Position
	LinePosition m.LinePosition
	Distance     float32
}

// NextWayResult describes a connecting road oriented in the direction of travel.
type NextWayResult struct {
	Way           Way
	IsForward     bool
	StartPosition m.Position
	EndPosition   m.Position
}

// Way exposes a tile road with lazily computed properties and geometry.
type Way struct {
	Way offline.Way

	// calculated values
	width              u.Curry[float32]
	context            u.Curry[RoadContext]
	isFreeway          u.Curry[bool]
	name               u.Curry[string]
	distance           u.Curry[float32]
	rank               u.Curry[int]
	priority           u.Curry[int]
	distanceMultiplier u.Curry[float32]

	// values from offline file
	oneWay           u.Curry[bool]
	highwayClass     u.Curry[offline.HighwayClass]
	wayName          u.Curry[string]
	wayRef           u.Curry[string]
	maxSpeed         u.Curry[float64]
	box              u.Curry[m.Box]
	Nodes            u.CurryList[m.Position]
	lanes            u.Curry[int]
	advisorySpeed    u.Curry[float64]
	hazard           u.Curry[string]
	maxSpeedForward  u.Curry[float64]
	maxSpeedBackward u.Curry[float64]

	maxSpeedConditional           u.Curry[string]
	maxSpeedForwardConditional    u.Curry[string]
	maxSpeedBackwardConditional   u.Curry[string]
	conditionalSpeedRulesForward  u.Curry[[]ConditionalSpeedRule]
	conditionalSpeedRulesBackward u.Curry[[]ConditionalSpeedRule]

	id u.Curry[int64]
}

// NewWay wraps an encoded road without eagerly decoding all of its nodes.
func NewWay(way offline.Way) Way {
	nodes, _ := way.Nodes()
	w := Way{
		Way: way,
	}
	w.Nodes.Init(func(index int) m.Position {
		node := nodes.At(index)
		return m.NewPosition(node.Latitude(), node.Longitude())
	}, nodes.Len())
	return w
}

// IsForwardFrom reports whether travel from matchNode follows stored node order.
func (w *Way) IsForwardFrom(matchNode m.Position) bool {
	if w.Nodes.Len() == 0 {
		return true
	}
	if w.Nodes.Len() < 2 {
		return true
	}

	lastNode := w.Nodes.At(w.Nodes.Len() - 1)
	if lastNode.Equals(matchNode) {
		// A closed one-way can be entered at its repeated endpoint in stored order.
		return w.OneWay() && matchNode.Equals(w.Nodes.At(0))
	}
	return true
}

// IsForward compares the segment direction with a GPS bearing in degrees.
func IsForward(lineStart m.Position, lineEnd m.Position, bearing float64) bool {
	vec := lineStart.VectorTo(lineEnd)
	wayBearing := vec.Bearing()
	bearingDelta := math.Abs(bearing*ms.ToRadians - wayBearing)
	return math.Cos(bearingDelta) >= 0
}

func (w *Way) _oneWay() bool {
	return w.Way.OneWay()
}

// OneWay reports whether travel is restricted to stored node order.
func (w *Way) OneWay() bool {
	return w.oneWay.Value(w._oneWay)
}

func (w *Way) _highwayClass() offline.HighwayClass {
	return w.Way.HighwayClass()
}

// HighwayClass returns the road classification encoded in the tile.
func (w *Way) HighwayClass() offline.HighwayClass {
	return w.highwayClass.Value(w._highwayClass)
}

func (w *Way) _id() int64 {
	return w.Way.Id()
}

// ID returns the original OpenStreetMap way identifier.
func (w *Way) ID() int64 {
	return w.id.Value(w._id)
}

func (w *Way) _wayName() string {
	wn, err := w.Way.Name()
	if err != nil {
		wn = ""
	}
	return wn
}

// WayName returns the road name without substituting its route reference.
func (w *Way) WayName() string {
	return w.wayName.Value(w._wayName)
}

func (w *Way) _wayRef() string {
	wr, err := w.Way.Ref()
	if err != nil {
		wr = ""
	}
	return wr
}

// WayRef returns the route reference, which can contain multiple route numbers.
func (w *Way) WayRef() string {
	return w.wayRef.Value(w._wayRef)
}

func (w *Way) _maxSpeed() float64 {
	return w.Way.MaxSpeed()
}

// MaxSpeed returns the undirected speed limit in meters per second.
func (w *Way) MaxSpeed() float64 {
	return w.maxSpeed.Value(w._maxSpeed)
}

func (w *Way) _maxSpeedForward() float64 {
	return w.Way.MaxSpeedForward()
}

// MaxSpeedForward returns the limit for travel in stored node order.
func (w *Way) MaxSpeedForward() float64 {
	return w.maxSpeedForward.Value(w._maxSpeedForward)
}

func (w *Way) _maxSpeedBackward() float64 {
	return w.Way.MaxSpeedBackward()
}

// MaxSpeedBackward returns the limit for travel against stored node order.
func (w *Way) MaxSpeedBackward() float64 {
	return w.maxSpeedBackward.Value(w._maxSpeedBackward)
}

// MaxSpeedForDirection uses the directional limit when present, otherwise the general limit.
func (w *Way) MaxSpeedForDirection(isForward bool) float64 {
	maxSpeed := w.MaxSpeed()
	if isForward && w.MaxSpeedForward() > 0 {
		maxSpeed = w.MaxSpeedForward()
	} else if !isForward && w.MaxSpeedBackward() > 0 {
		maxSpeed = w.MaxSpeedBackward()
	}
	return maxSpeed
}

func (w *Way) _maxSpeedConditional() string {
	msc, err := w.Way.MaxSpeedConditional()
	if err != nil {
		msc = ""
	}
	return msc
}

// MaxSpeedConditional returns the raw undirected conditional speed tag.
func (w *Way) MaxSpeedConditional() string {
	return w.maxSpeedConditional.Value(w._maxSpeedConditional)
}

func (w *Way) _maxSpeedForwardConditional() string {
	msc, err := w.Way.MaxSpeedForwardConditional()
	if err != nil {
		msc = ""
	}
	return msc
}

// MaxSpeedForwardConditional returns the conditional tag for travel in node order.
func (w *Way) MaxSpeedForwardConditional() string {
	return w.maxSpeedForwardConditional.Value(w._maxSpeedForwardConditional)
}

func (w *Way) _maxSpeedBackwardConditional() string {
	msc, err := w.Way.MaxSpeedBackwardConditional()
	if err != nil {
		msc = ""
	}
	return msc
}

// MaxSpeedBackwardConditional returns the conditional tag for travel against node order.
func (w *Way) MaxSpeedBackwardConditional() string {
	return w.maxSpeedBackwardConditional.Value(w._maxSpeedBackwardConditional)
}

// ConditionalMaxSpeedRaw returns the raw conditional tag for the direction of travel, falling back to the
// undirected tag like the directional max speeds do
func (w *Way) ConditionalMaxSpeedRaw(isForward bool) string {
	if isForward && w.MaxSpeedForwardConditional() != "" {
		return w.MaxSpeedForwardConditional()
	}
	if !isForward && w.MaxSpeedBackwardConditional() != "" {
		return w.MaxSpeedBackwardConditional()
	}
	return w.MaxSpeedConditional()
}

func (w *Way) _conditionalSpeedRulesForward() []ConditionalSpeedRule {
	return ParseConditionalSpeeds(w.ConditionalMaxSpeedRaw(true))
}

func (w *Way) _conditionalSpeedRulesBackward() []ConditionalSpeedRule {
	return ParseConditionalSpeeds(w.ConditionalMaxSpeedRaw(false))
}

// ConditionalSpeedRules returns the parsed time-based restrictions for the direction of travel.
func (w *Way) ConditionalSpeedRules(isForward bool) []ConditionalSpeedRule {
	if isForward {
		return w.conditionalSpeedRulesForward.Value(w._conditionalSpeedRulesForward)
	}
	return w.conditionalSpeedRulesBackward.Value(w._conditionalSpeedRulesBackward)
}

// EffectiveMaxSpeed returns MaxSpeedForDirection with an applying conditional speed limit folded in when
// conditional speed limit control is enabled. Not memoized because the
// applying rule changes with the time of day.
func (w *Way) EffectiveMaxSpeed(isForward bool) float64 {
	if ms.Settings.ConditionalSpeedLimitControlEnabled {
		rules := w.ConditionalSpeedRules(isForward)
		if conditional := ConditionalSpeedAt(rules, time.Now()); conditional > 0 {
			return conditional
		}
	}
	return w.MaxSpeedForDirection(isForward)
}

func (w *Way) _box() m.Box {
	return m.Box{
		MinPos: m.NewPosition(w.Way.MinLat(), w.Way.MinLon()),
		MaxPos: m.NewPosition(w.Way.MaxLat(), w.Way.MaxLon()),
	}
}

// Box returns the geographic bounds of the road.
func (w *Way) Box() m.Box {
	return w.box.Value(w._box)
}

func (w *Way) _lanes() int {
	return int(w.Way.Lanes())
}

// Lanes returns the lane count used in width and priority estimates.
func (w *Way) Lanes() int {
	return w.lanes.Value(w._lanes)
}

func (w *Way) _advisorySpeed() float64 {
	return w.Way.AdvisorySpeed()
}

// AdvisorySpeed returns the advisory rather than mandatory speed in meters per second.
func (w *Way) AdvisorySpeed() float64 {
	return w.advisorySpeed.Value(w._advisorySpeed)
}

func (w *Way) _hazard() string {
	hazard, err := w.Way.Hazard()
	if err != nil {
		hazard = ""
	}
	return hazard
}

// Hazard returns the road hazard tag stored in the tile.
func (w *Way) Hazard() string {
	return w.hazard.Value(w._hazard)
}

// OnWay tests proximity and travel direction using GPS accuracy and estimated road width.
func (w *Way) OnWay(location log.GpsLocationData, distanceMultiplier float32) (OnWayResult, error) {
	res := OnWayResult{}
	pos := m.NewPosition(location.Latitude(), location.Longitude())
	box := w.Box()
	oversizedBox := box.Overlap(0.01)
	if !oversizedBox.PosInside(pos) {
		res.OnWay = false
		return res, nil
	}
	d, err := w.DistanceFrom(pos)
	res.Distance = d
	if err != nil {
		res.OnWay = false
		return res, errors.Wrap(err, "could not get distance to way")
	}
	maxDist := max(location.HorizontalAccuracy(), 5) + w.Width()
	maxDist *= distanceMultiplier

	if d.Distance < maxDist {
		res.OnWay = true
		res.IsForward = IsForward(d.LineStart, d.LineEnd, float64(location.BearingDeg()))
		if !res.IsForward && w.OneWay() {
			res.OnWay = false
		}
		return res, nil
	}
	res.OnWay = false
	return res, nil
}

// BearingAlignment measures how closely the GPS bearing follows the road.
func (w *Way) BearingAlignment(location log.GpsLocationData) (float32, error) {
	pos := m.NewPosition(location.Latitude(), location.Longitude())
	d, err := w.DistanceFrom(pos)
	if err != nil {
		return 1.0, err
	}

	lineVec := d.LineStart.VectorTo(d.LineEnd)
	wayBearing := lineVec.Bearing()

	// Calculate bearing delta
	delta := math.Abs(float64(location.BearingDeg())*ms.ToRadians - wayBearing)

	// Normalize to 0-π range
	if delta > math.Pi {
		delta = 2*math.Pi - delta
	}
	return float32(math.Sin(delta)), nil
}

// DistanceFrom finds the closest point on the road and its enclosing segment.
func (w *Way) DistanceFrom(pos m.Position) (DistanceResult, error) {
	res := DistanceResult{}
	var minNodeStart m.Position
	var minNodeEnd m.Position
	minDistance := float32(math.MaxFloat32)
	if w.Nodes.Len() < 2 {
		return res, errors.New("not enough nodes to determine distance")
	}

	minLinePosition := m.LinePosition{}
	for i := 0; i < w.Nodes.Len()-1; i++ {
		nodeStart := w.Nodes.At(i)
		nodeEnd := w.Nodes.At(i + 1)
		line := m.Line{Start: nodeStart, End: nodeEnd}
		linePosition := line.NearestPosition(pos)
		distance := pos.DistanceTo(linePosition.Pos)

		if distance < minDistance {
			minDistance = distance
			minNodeStart = nodeStart
			minNodeEnd = nodeEnd
			minLinePosition = linePosition
		}
	}

	res.Distance = minDistance
	res.LineStart = minNodeStart
	res.LineEnd = minNodeEnd
	res.LinePosition = minLinePosition
	return res, nil
}

// AppendNodesInTravelOrder skips the shared junction when joining consecutive ways.
func (w *Way) AppendNodesInTravelOrder(dst []m.Position, forward, skipFirst bool) []m.Position {
	n := w.Nodes.Len()
	start := 0
	if skipFirst {
		start = 1
	}
	for i := start; i < n; i++ {
		idx := i
		if !forward {
			idx = n - 1 - i
		}
		dst = append(dst, w.Nodes.At(idx))
	}
	return dst
}

// GetStartEnd orders the terminal nodes in the requested direction of travel.
func (w *Way) GetStartEnd(isForward bool) (m.Position, m.Position) {
	if w.Nodes.Len() == 0 {
		return m.Position{}, m.Position{}
	}

	if w.Nodes.Len() == 1 {
		return w.Nodes.At(0), w.Nodes.At(0)
	}

	if isForward {
		return w.Nodes.At(0), w.Nodes.At(w.Nodes.Len() - 1)
	}
	return w.Nodes.At(w.Nodes.Len() - 1), w.Nodes.At(0)
}

// MatchingWays finds candidate connections at matchNode in the loaded tile.
func (w *Way) MatchingWays(offlineMaps *Offline, matchNode m.Position) ([]Way, error) {
	matchingWays := []Way{}

	for i := range offlineMaps.Ways.Len() {
		way := offlineMaps.Ways.AtPtr(i)
		if way.Nodes.Len() == 0 {
			continue
		}

		box := way.Box()
		if box.Equals(w.Box()) {
			continue
		}

		if way.Nodes.Len() < 2 {
			continue
		}

		fNode := way.Nodes.At(0)
		lNode := way.Nodes.At(way.Nodes.Len() - 1)
		if fNode.Equals(matchNode) || lNode.Equals(matchNode) {
			matchingWays = append(matchingWays, *way)
		}
	}

	return matchingWays, nil
}

func (w *Way) isValidConnection(matchNode, bearingNode m.Position, maxCurvature float64) bool {
	if w.Nodes.Len() < 2 {
		return false
	}

	var nextBearingNode m.Position
	if matchNode.Equals(w.Nodes.At(0)) {
		nextBearingNode = w.Nodes.At(1)
	} else {
		nextBearingNode = w.Nodes.At(w.Nodes.Len() - 2)
	}

	curv := m.CalculateCurvature(bearingNode, matchNode, nextBearingNode)
	return math.Abs(curv.Curvature) <= maxCurvature
}

// DistanceToEnd returns the remaining distance along the road in meters.
func (w *Way) DistanceToEnd(pos m.Position, isForward bool) (float32, error) {
	if w.Nodes.Len() == 0 {
		return 0, nil
	}
	dist, _, err := w.DistanceToNode(pos, isForward, w.Nodes.At(w.Nodes.Len()-1))
	return dist, err
}

// DistanceToNode follows the road from pos and reports whether it reached finalNode.
func (w *Way) DistanceToNode(pos m.Position, isForward bool, finalNode m.Position) (float32, bool, error) {
	found := false
	dist, err := w.walkNodesFrom(pos, isForward, func(node m.Position, _ float32) bool {
		found = node.Equals(finalNode)
		return found
	})
	return dist, found, err
}

// NodeDistances records cumulative distances to nodes using startDistance as the offset.
func (w *Way) NodeDistances(pos m.Position, isForward bool, startDistance float32, distances map[m.Position]float32) (float32, error) {
	return w.walkNodesFrom(pos, isForward, func(node m.Position, distance float32) bool {
		_, seen := distances[node]
		if !seen {
			distances[node] = startDistance + distance
		}
		return false
	})
}

func (w *Way) walkNodesFrom(pos m.Position, isForward bool, visit func(node m.Position, distance float32) bool) (float32, error) {
	distanceResult, err := w.DistanceFrom(pos)
	if err != nil {
		return 0, err
	}
	dist := float32(0.0)
	stopFiltering := false
	lastPos := distanceResult.LinePosition.Pos
	for i := range w.Nodes.Len() {
		index := i
		if !isForward {
			index = w.Nodes.Len() - 1 - i
		}
		node := w.Nodes.At(index)
		if (node.Equals(distanceResult.LineStart) || node.Equals(distanceResult.LineEnd)) && !stopFiltering {
			stopFiltering = true
			continue
		}
		if !stopFiltering {
			continue
		}

		dist += lastPos.DistanceTo(node)
		lastPos = node
		if visit(node, dist) {
			break
		}
	}
	return dist, nil
}

func (w *Way) _distance() float32 {
	if w.Nodes.Len() < 2 {
		return 0
	}

	totalDistance := float32(0.0)
	for i := range w.Nodes.Len() - 1 {
		nodeStart := w.Nodes.At(i)
		nodeEnd := w.Nodes.At(i + 1)
		distance := nodeStart.DistanceTo(nodeEnd)
		totalDistance += distance
	}

	return totalDistance
}

// Distance returns the full length of the road in meters.
func (w *Way) Distance() float32 {
	return w.distance.Value(w._distance)
}

func (w *Way) _name() string {
	name, err := w.Way.Name()
	if err == nil {
		if len(name) > 0 {
			return name
		}
	}
	ref, err := w.Way.Ref()
	if err == nil {
		if len(ref) > 0 {
			return ref
		}
	}
	return ""
}

// Name falls back to the route reference when the road has no name.
func (w *Way) Name() string {
	return w.name.Value(w._name)
}

func (w *Way) _width() float32 {
	lanes := w.Way.Lanes()
	if lanes == 0 {
		lanes = 2
	}
	width := float32(lanes) * ms.Settings.DefaultLaneWidth
	return width
}

// Width estimates road width in meters using lane information.
func (w *Way) Width() float32 {
	return w.width.Value(w._width)
}

func (w *Way) _context() RoadContext {
	lanes := w.Way.Lanes()
	name, _ := w.Way.Name()
	ref, _ := w.Way.Ref()

	if w.IsFreeway() || lanes >= 4 {
		return ContextFreeway
	}

	nameUpper := strings.ToUpper(name)
	if lanes <= 3 && (strings.Contains(nameUpper, "STREET") ||
		strings.Contains(nameUpper, "AVENUE") ||
		strings.Contains(nameUpper, "BOULEVARD") ||
		strings.Contains(nameUpper, "ROAD") ||
		len(ref) == 0) {
		return ContextCity
	}
	return ContextUnknown
}

// Context classifies the road for connection selection.
func (w *Way) Context() RoadContext {
	return w.context.Value(w._context)
}

func (w *Way) _isFreeway() bool {
	lanes := w.Way.Lanes()
	name, _ := w.Way.Name()
	ref, _ := w.Way.Ref()

	if lanes >= 6 {
		return true
	}

	nameUpper := strings.ToUpper(name)
	refUpper := strings.ToUpper(ref)

	return isFreewayName(nameUpper, refUpper) ||
		(lanes >= 4 && len(ref) > 0 && !strings.Contains(nameUpper, "STREET"))
}

func isFreewayName(name, ref string) bool {
	return strings.Contains(name, "INTERSTATE") ||
		strings.Contains(name, "FREEWAY") ||
		strings.Contains(name, "EXPRESSWAY") ||
		strings.Contains(name, "PARKWAY") ||
		strings.HasPrefix(ref, "I-") ||
		strings.HasPrefix(ref, "I ")
}

// IsFreeway reports whether the road matches the freeway heuristics.
func (w *Way) IsFreeway() bool {
	return w.isFreeway.Value(w._isFreeway)
}

func (w *Way) _rank() int {
	name, _ := w.Way.Name()
	ref, _ := w.Way.Ref()
	lanes := w.Way.Lanes()

	// Infer highway type from characteristics
	if w.IsFreeway() {
		if lanes >= 6 {
			return HighwayRank[motorwayTag]
		}
		return HighwayRank["trunk"]
	}

	nameUpper := strings.ToUpper(name)
	refUpper := strings.ToUpper(ref)

	// Primary roads (usually have ref numbers)
	if len(ref) > 0 && !strings.Contains(nameUpper, "STREET") {
		if strings.HasPrefix(refUpper, "US-") || strings.HasPrefix(refUpper, "SR-") {
			return HighwayRank["primary"]
		}

		return HighwayRank["secondary"]
	}

	// Local roads
	if strings.Contains(nameUpper, "STREET") ||
		strings.Contains(nameUpper, "AVENUE") ||
		strings.Contains(nameUpper, "ROAD") {
		return HighwayRank["residential"]
	}

	// Default to unclassified
	return HighwayRank["unclassified"]
}

// Rank returns the highway hierarchy rank used in candidate scoring.
func (w *Way) Rank() int {
	return w.rank.Value(w._rank)
}

func (w *Way) _priority() int {
	lanes := w.Way.Lanes()
	name, _ := w.Way.Name()
	ref, _ := w.Way.Ref()
	priority := LaneCountPriority[lanes]
	if priority == 0 {
		priority = 30
	}
	priority += w.contextPriority(strings.ToUpper(name))
	if len(ref) > 0 {
		priority += 10
	}
	return priority
}

func (w *Way) contextPriority(name string) int {
	switch w.Context() {
	case ContextFreeway:
		return w.freewayPriority(name)
	case ContextCity:
		return w.cityPriority(name)
	case ContextUnknown:
		if w.IsFreeway() {
			return 20
		}
	}
	return 0
}

func (w *Way) freewayPriority(name string) int {
	priority := 0
	if w.IsFreeway() {
		priority += 30
	}
	if strings.Contains(name, "STREET") || strings.Contains(name, "AVENUE") {
		priority -= 40
	}
	return priority
}

func (w *Way) cityPriority(name string) int {
	priority := 0
	if w.IsFreeway() {
		priority += 10
	}
	if strings.Contains(name, "SERVICE") {
		priority -= 5
	}
	if strings.Contains(name, "STREET") || strings.Contains(name, "AVENUE") || strings.Contains(name, "ROAD") {
		priority += 5
	}
	return priority
}

// Priority scores the road for comparison with other possible continuations.
func (w *Way) Priority() int {
	return w.priority.Value(w._priority)
}

func (w *Way) _distanceMultiplier() float32 {
	switch w.Context() {
	case ContextCity:
		return 0.75
	case ContextFreeway:
		return 1.5
	default:
		return 1
	}
}

// DistanceMultiplier adjusts GPS matching tolerance for this road.
func (w *Way) DistanceMultiplier() float32 {
	return w.distanceMultiplier.Value(w._distanceMultiplier)
}

// NextWay chooses a legal continuation, preferring roads with matching names or references.
func (w *Way) NextWay(offlineMaps *Offline, isForward bool) (NextWayResult, error) {
	if w.Nodes.Len() == 0 {
		return NextWayResult{}, nil
	}

	matchNode, matchBearingNode := w.connectionNodes(isForward)
	box := offlineMaps.OverlapBox()
	if !box.PosInside(matchNode) {
		return NextWayResult{}, nil
	}

	matchingWays, err := w.MatchingWays(offlineMaps, matchNode)
	if err != nil {
		return NextWayResult{StartPosition: matchNode}, errors.Wrap(err, "could not check for next ways")
	}

	matchingWays = legalConnections(matchingWays, matchNode)
	if len(matchingWays) == 0 {
		return NextWayResult{StartPosition: matchNode}, nil
	}
	if w.Context() == ContextFreeway {
		matchingWays = preferThroughRoads(matchingWays)
	}
	best := w.chooseConnection(matchingWays, matchNode, matchBearingNode)
	forward := best.IsForwardFrom(matchNode)
	start, end := best.GetStartEnd(forward)
	return NextWayResult{Way: best, StartPosition: start, EndPosition: end, IsForward: forward}, nil
}

func (w *Way) connectionNodes(isForward bool) (m.Position, m.Position) {
	var matchNode m.Position
	var matchBearingNode m.Position
	if isForward {
		matchNode = w.Nodes.At(w.Nodes.Len() - 1)
		if w.Nodes.Len() > 1 {
			matchBearingNode = w.Nodes.At(w.Nodes.Len() - 2)
		}
	} else {
		matchNode = w.Nodes.At(0)
		if w.Nodes.Len() > 1 {
			matchBearingNode = w.Nodes.At(1)
		}
	}

	return matchNode, matchBearingNode
}

func legalConnections(matchingWays []Way, matchNode m.Position) []Way {
	legalWays := []Way{}
	for _, mWay := range matchingWays {
		isForward := mWay.IsForwardFrom(matchNode)
		if !isForward && mWay.OneWay() {
			continue
		}
		legalWays = append(legalWays, mWay)
	}
	return legalWays
}

func preferThroughRoads(matchingWays []Way) []Way {
	filteredWays := []Way{}
	for _, mWay := range matchingWays {
		name := mWay.WayName()
		nameUpper := strings.ToUpper(name)
		if !strings.Contains(nameUpper, "SERVICE") &&
			!strings.Contains(nameUpper, "ACCESS") &&
			(!strings.Contains(nameUpper, "RAMP") || mWay.Lanes() >= 2) {
			filteredWays = append(filteredWays, mWay)
		}
	}
	if len(filteredWays) > 0 {
		return filteredWays
	}
	return matchingWays
}

// Prefer name, exact reference, then shared reference. Preserve source order for ties.
func (w *Way) chooseConnection(ways []Way, node, bearing m.Position) Way {
	if w.Nodes.Len() < 2 {
		return ways[0]
	}
	curvatureThreshold := 0.15
	if w.Context() == ContextCity {
		curvatureThreshold = 0.3
	} else if w.Context() == ContextFreeway {
		curvatureThreshold = 0.1
	}

	name, ref := w.WayName(), w.WayRef()
	var groups [4][]Way
	for _, way := range ways {
		if !way.isValidConnection(node, bearing, curvatureThreshold) {
			continue
		}
		rank := connectionRank(&way, name, ref)
		groups[rank] = append(groups[rank], way)
	}
	for _, group := range groups {
		if len(group) > 0 {
			return selectBestCandidate(group, w.Context())
		}
	}
	return ways[0]
}

func connectionRank(way *Way, name, ref string) int {
	if name != "" && name == way.WayName() {
		return 0
	}
	if ref == "" {
		return 3
	}
	other := way.WayRef()
	if ref == other {
		return 1
	}
	otherRefs := strings.Split(other, ";")
	for _, r := range strings.Split(ref, ";") {
		for _, candidate := range otherRefs {
			if strings.TrimSpace(r) == strings.TrimSpace(candidate) {
				return 2
			}
		}
	}
	return 3
}

func selectBestCandidate(candidates []Way, context RoadContext) Way {
	if len(candidates) == 1 {
		return candidates[0]
	}

	bestWay := candidates[0]
	bestScore := float64(-1000)

	for _, way := range candidates {
		score := float64(way.Priority())

		lanes := way.Lanes()
		if lanes > 0 {
			laneWeight := 2.0
			switch context {
			case ContextFreeway:
				laneWeight = 4.0
			case ContextCity:
				laneWeight = 1.0
			}
			score += float64(lanes) * laneWeight
		}

		if score > bestScore {
			bestScore = score
			bestWay = way
		}
	}

	return bestWay
}
