package maps

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"capnproto.org/go/capnp/v3"
	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"
	"github.com/pkg/errors"
	"pfeifer.dev/mapd/cereal/offline"
	m "pfeifer.dev/mapd/math"
	"pfeifer.dev/mapd/params"
	ms "pfeifer.dev/mapd/settings"
	"pfeifer.dev/mapd/utils"
)

// TmpNode holds a road coordinate in degrees before tile serialization.
type TmpNode struct {
	Latitude  float64
	Longitude float64
}

// TmpWay stores the geometry and speed tags used to build offline ways.
type TmpWay struct {
	Name             string
	Ref              string
	Hazard           string
	MaxSpeed         float64
	MaxSpeedForward  float64
	MaxSpeedBackward float64
	MaxSpeedAdvisory float64
	Lanes            uint8
	Box              m.Box
	OneWay           bool
	HighwayClass     offline.HighwayClass
	Nodes            []TmpNode
	ID               int64

	MaxSpeedConditional         string
	MaxSpeedForwardConditional  string
	MaxSpeedBackwardConditional string
}

// Area groups the ways assigned to one tile, including overlapping roads.
type Area struct {
	Box  m.Box
	Ways []TmpWay
}

// OfflineSettings controls the input extract, output directory and tile coverage.
type OfflineSettings struct {
	Box                m.Box
	OutputDirectory    string
	InputFile          string
	GenerateEmptyFiles bool
	Overlap            float64
}

// DefaultSettings supplies the initial values for offline generation.
var DefaultSettings = OfflineSettings{
	OutputDirectory: fmt.Sprintf("%s/offline", params.GetBaseOpPath()),
}

// EnsureOfflineMapsDirectories prepares the output directory for generated tiles.
func EnsureOfflineMapsDirectories(s OfflineSettings) {
	if err := os.MkdirAll(s.OutputDirectory, 0o775); err != nil {
		slog.Warn("could not make offline maps directory", "error", err, "directory", s.OutputDirectory)
	}
}

// GenerateBoundsDirName returns the archive group directory for a tile.
func GenerateBoundsDirName(a Area, s OfflineSettings) string {
	p := a.Box.GroupPos()
	return fmt.Sprintf("%s/%d/%d", s.OutputDirectory, int(p.Lat()), int(p.Lon()))
}

// GenerateBoundsFileName returns the tile path derived from its bounding coordinates.
func GenerateBoundsFileName(a Area, s OfflineSettings) string {
	dir := GenerateBoundsDirName(a, s)
	return fmt.Sprintf("%s/%f_%f_%f_%f", dir, a.Box.MinPos.Lat(), a.Box.MinPos.Lon(), a.Box.MaxPos.Lat(), a.Box.MaxPos.Lon())
}

const (
	latitudeAreas  = int(180 / ms.AreaBoxDegrees)
	longitudeAreas = int(360 / ms.AreaBoxDegrees)
)

func areaBox(latitudeIndex int, longitudeIndex int) m.Box {
	minLatitude := -90 + float64(latitudeIndex)*ms.AreaBoxDegrees
	minLongitude := -180 + float64(longitudeIndex)*ms.AreaBoxDegrees
	return m.Box{
		MinPos: m.NewPosition(minLatitude, minLongitude),
		MaxPos: m.NewPosition(minLatitude+ms.AreaBoxDegrees, minLongitude+ms.AreaBoxDegrees),
	}
}

func areaIndexRange(minimum float64, maximum float64, origin float64, areaCount int) (int, int) {
	first := int(math.Floor((minimum-origin)/ms.AreaBoxDegrees)) - 1
	last := int(math.Floor((maximum-origin)/ms.AreaBoxDegrees)) + 1
	return max(first, 0), min(last, areaCount-1)
}

// Generates bounding boxes for storing ways
func generateAreas() []Area {
	areas := make([]Area, latitudeAreas*longitudeAreas)
	for i := range latitudeAreas {
		for j := range longitudeAreas {
			areas[i*longitudeAreas+j].Box = areaBox(i, j)
		}
	}
	return areas
}

func panicOnError(err error, message string) {
	if err != nil {
		slog.Error(message, "error", err)
		panic("failed to generate offline maps, exiting")
	}
}

// GenerateOffline scans the PBF extract and writes packed Cap’n Proto tiles.
func GenerateOffline(s OfflineSettings) {
	slog.Info("Generating Offline Map")
	EnsureOfflineMapsDirectories(s)
	file, err := os.Open(s.InputFile)
	panicOnError(err, "could not open map pbf file")
	defer func() {
		if err := file.Close(); err != nil {
			slog.Warn("Failed to close map pbf file", "error", err)
		}
	}()

	// The third parameter is the number of parallel decoders to use.
	scanner := osmpbf.New(context.Background(), file, runtime.GOMAXPROCS(-1))
	scanner.SkipRelations = true
	defer func() {
		if err := scanner.Close(); err != nil {
			slog.Warn("Failed to close map pbf scanner", "error", err)
		}
	}()

	scannedWays := []TmpWay{}
	areas := generateAreas()
	slog.Info("Scanning Ways")
	for scanner.Scan() {
		way, _ := scanner.Object().(*osm.Way)
		if way != nil && len(way.Nodes) > 1 {
			scannedWays = append(scannedWays, offlineWay(way))
		}
	}
	panicOnError(scanner.Err(), "could not scan map pbf file")

	slog.Info("Finding Bounds")
	areaWays := indexAreaWays(s, areas, scannedWays)
	writeAreas(s, areas, areaWays, scannedWays)
	f, err := os.Open(s.OutputDirectory)
	panicOnError(err, "could not open bounds directory")
	panicOnError(f.Sync(), "could not fsync bounds directory")
	panicOnError(f.Close(), "could not close bounds directory")

	slog.Info("Done Generating Offline Map")
}

func offlineWay(way *osm.Way) TmpWay {
	tags := way.TagMap()
	lanes, _ := strconv.ParseUint(tags["lanes"], 10, 8)
	tmpWay := TmpWay{
		Nodes:            make([]TmpNode, len(way.Nodes)),
		Name:             tags["name"],
		Ref:              tags["ref"],
		Hazard:           tags["hazard"],
		MaxSpeed:         parseWayMaxSpeed(tags),
		MaxSpeedForward:  parseOfflineMaxSpeed(tags["maxspeed:forward"]),
		MaxSpeedBackward: parseOfflineMaxSpeed(tags["maxspeed:backward"]),
		MaxSpeedAdvisory: ParseMaxSpeed(tags["maxspeed:advisory"]),
		Lanes:            uint8(lanes),
		ID:               int64(way.ID),
		HighwayClass:     HighwayClassFromTag(tags["highway"]),

		MaxSpeedConditional:         tags["maxspeed:conditional"],
		MaxSpeedForwardConditional:  tags["maxspeed:forward:conditional"],
		MaxSpeedBackwardConditional: tags["maxspeed:backward:conditional"],
	}

	minLat := float64(90)
	minLon := float64(180)
	maxLat := float64(-90)
	maxLon := float64(-180)
	for i, n := range way.Nodes {
		if n.Lat < minLat {
			minLat = n.Lat
		}
		if n.Lon < minLon {
			minLon = n.Lon
		}
		if n.Lat > maxLat {
			maxLat = n.Lat
		}
		if n.Lon > maxLon {
			maxLon = n.Lon
		}
		tmpWay.Nodes[i].Latitude = n.Lat
		tmpWay.Nodes[i].Longitude = n.Lon
	}
	switch tags["oneway"] {
	case "yes", "1":
		tmpWay.OneWay = true
	case "-1":
		tmpWay.OneWay = true
		slices.Reverse(tmpWay.Nodes)
		tmpWay.MaxSpeedForward, tmpWay.MaxSpeedBackward = tmpWay.MaxSpeedBackward, tmpWay.MaxSpeedForward
		tmpWay.MaxSpeedForwardConditional, tmpWay.MaxSpeedBackwardConditional = tmpWay.MaxSpeedBackwardConditional, tmpWay.MaxSpeedForwardConditional
	case "":
		tmpWay.OneWay = tags["junction"] == "roundabout" || tags["highway"] == motorwayTag
	}
	tmpWay.Box.MinPos = m.NewPosition(minLat, minLon)
	tmpWay.Box.MaxPos = m.NewPosition(maxLat, maxLon)
	return tmpWay
}

func indexAreaWays(s OfflineSettings, areas []Area, scannedWays []TmpWay) [][]int {
	overlap := math.Abs(s.Overlap)
	areaWays := make([][]int, len(areas))

	for wayIndex, way := range scannedWays {
		firstLatitude, lastLatitude := areaIndexRange(way.Box.MinPos.Lat()-overlap, way.Box.MaxPos.Lat()+overlap, -90, latitudeAreas)
		firstLongitude, lastLongitude := areaIndexRange(way.Box.MinPos.Lon()-overlap, way.Box.MaxPos.Lon()+overlap, -180, longitudeAreas)

		for i := firstLatitude; i <= lastLatitude; i++ {
			for j := firstLongitude; j <= lastLongitude; j++ {
				areaIndex := i*longitudeAreas + j

				if way.Box.Overlapping(areas[areaIndex].Box.Overlap(s.Overlap)) {
					areaWays[areaIndex] = append(areaWays[areaIndex], wayIndex)
				}
			}
		}
	}

	return areaWays
}

func writeArea(s OfflineSettings, area Area) {
	arena := capnp.MultiSegment(nil)
	msg, seg, err := capnp.NewMessage(arena)
	panicOnError(err, "could not create capnp arena for offline data")
	rootOffline, err := offline.NewRootOffline(seg)
	panicOnError(err, "could not create capnp root for offline data")

	slog.Info("Writing Area")
	ways, err := rootOffline.NewWays(int32(len(area.Ways)))
	panicOnError(err, "could not create ways in offline data")
	rootOffline.SetMinLat(area.Box.MinPos.Lat())
	rootOffline.SetMinLon(area.Box.MinPos.Lon())
	rootOffline.SetMaxLat(area.Box.MaxPos.Lat())
	rootOffline.SetMaxLon(area.Box.MaxPos.Lon())
	rootOffline.SetOverlap(s.Overlap)
	for i, way := range area.Ways {
		writeOfflineWay(ways.At(i), way)
	}
	data, err := msg.MarshalPacked()
	panicOnError(err, "could not marshal offline data")
	panicOnError(os.MkdirAll(GenerateBoundsDirName(area, s), 0o775), "could not create bounds directory")
	panicOnError(os.WriteFile(GenerateBoundsFileName(area, s), data, 0o644), "could not write offline data to file")
}

func writeOfflineWay(w offline.Way, way TmpWay) {
	w.SetId(way.ID)
	w.SetMinLat(way.Box.MinPos.Lat())
	w.SetMinLon(way.Box.MinPos.Lon())
	w.SetMaxLat(way.Box.MaxPos.Lat())
	w.SetMaxLon(way.Box.MaxPos.Lon())
	panicOnError(w.SetName(way.Name), "could not set way name")
	panicOnError(w.SetRef(way.Ref), "could not set way ref")
	panicOnError(w.SetHazard(way.Hazard), "could not set way hazard")
	w.SetMaxSpeed(way.MaxSpeed)
	w.SetMaxSpeedForward(way.MaxSpeedForward)
	w.SetMaxSpeedBackward(way.MaxSpeedBackward)
	panicOnError(w.SetMaxSpeedConditional(way.MaxSpeedConditional), "could not set way conditional max speed")
	panicOnError(w.SetMaxSpeedForwardConditional(way.MaxSpeedForwardConditional), "could not set way forward conditional max speed")
	panicOnError(w.SetMaxSpeedBackwardConditional(way.MaxSpeedBackwardConditional), "could not set way backward conditional max speed")
	w.SetAdvisorySpeed(way.MaxSpeedAdvisory)
	w.SetLanes(way.Lanes)
	w.SetOneWay(way.OneWay)
	w.SetHighwayClass(way.HighwayClass)
	nodes, err := w.NewNodes(int32(len(way.Nodes)))
	panicOnError(err, "could not create way nodes")
	for j, node := range way.Nodes {
		n := nodes.At(j)
		n.SetLatitude(node.Latitude)
		n.SetLongitude(node.Longitude)
	}
}

func areaForPosition(pos m.Position) (Area, bool) {
	latitude := pos.Lat()
	longitude := pos.Lon()
	if math.IsNaN(latitude) || math.IsNaN(longitude) ||
		latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return Area{}, false
	}

	latitudeIndex := int(math.Ceil(latitude/ms.AreaBoxDegrees)) + latitudeAreas/2 - 1
	longitudeIndex := int(math.Ceil(longitude/ms.AreaBoxDegrees)) + longitudeAreas/2 - 1
	if latitudeIndex < 0 {
		latitudeIndex = 0
	}
	if longitudeIndex < 0 {
		longitudeIndex = 0
	}

	return Area{Box: areaBox(latitudeIndex, longitudeIndex)}, true
}

// FindWaysAroundPosition loads the offline tile containing pos.
func FindWaysAroundPosition(pos m.Position) (Offline, error) {
	area, found := areaForPosition(pos)
	if !found {
		cBox := utils.Curry[m.Box]{}
		cBox.Set(area.Box)
		return Offline{Loaded: false, box: cBox}, nil
	}

	boundsName := GenerateBoundsFileName(area, DefaultSettings)
	slog.Info("Loading bounds file", "filename", boundsName)
	data, err := os.ReadFile(boundsName)
	o := ReadOffline(data)
	if !o.Loaded {
		o.box.Set(area.Box)
	}
	return o, errors.Wrap(err, "could not read current offline data file")
}

const (
	kphToMPS = 0.277778
	mphToMPS = 0.44704
)

func parseWayMaxSpeed(tags map[string]string) float64 {
	for _, key := range [...]string{"maxspeed", "source:maxspeed", "maxspeed:type"} {
		value := tags[key]
		if kph, ok := implicitWayMaxSpeedKPH[value]; ok {
			return kphToMPS * kph
		}
		if mph, ok := implicitWayMaxSpeedMPH[value]; ok {
			return mphToMPS * mph
		}
		if speed := parseOfflineMaxSpeed(value); speed > 0 {
			return speed
		}
	}
	return 0
}

func parseOfflineMaxSpeed(value string) float64 {
	if strings.TrimSpace(value) == "none" {
		// Use openpilot's cruise set-speed ceiling as a normal numeric limit.
		value = "145"
	}
	return ParseMaxSpeed(value)
}

// ParseMaxSpeed converts supported OSM speeds to meters per second and returns zero for unknown values.
func ParseMaxSpeed(maxspeed string) float64 {
	maxspeed = stripZonePrefix(maxspeed)
	splitSpeed := strings.Split(maxspeed, " ")
	if len(splitSpeed) == 0 {
		return 0
	}

	numeric, err := strconv.ParseUint(splitSpeed[0], 10, 64)
	if err != nil {
		return 0
	}

	if len(splitSpeed) == 1 {
		return kphToMPS * float64(numeric)
	}

	switch splitSpeed[1] {
	case "kph", "km/h", "kmh":
		return kphToMPS * float64(numeric)
	case "mph":
		return mphToMPS * float64(numeric)
	case "knots":
		return 0.514444 * float64(numeric)
	}

	return 0
}

func stripZonePrefix(maxspeed string) string {
	if country, taggedSpeed, ok := strings.Cut(maxspeed, ":"); ok && len(country) == 2 &&
		country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z' {
		for _, prefix := range [...]string{"zone", "shared_zone", "city_limit"} {
			if speed, ok := strings.CutPrefix(taggedSpeed, prefix); ok {
				maxspeed = strings.TrimPrefix(speed, ":")
				break
			}
		}
	}

	return maxspeed
}

func writeAreas(s OfflineSettings, areas []Area, areaWays [][]int, scannedWays []TmpWay) {
	for areaIndex, area := range areas {
		overlapBox := s.Box.Overlap(s.Overlap)
		if !overlapBox.Contains(area.Box) {
			continue
		}

		haveWays := overlapBox.Overlapping(area.Box)
		if !haveWays && !s.GenerateEmptyFiles {
			continue
		}

		for _, wayIndex := range areaWays[areaIndex] {
			area.Ways = append(area.Ways, scannedWays[wayIndex])
		}

		writeArea(s, area)
	}
}
