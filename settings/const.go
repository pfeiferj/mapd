// Package settings manages mapd configuration, migrations and offline map downloads.
package settings

import (
	_ "embed"
	"math"
	"time"

	"github.com/pfeiferj/gomsgq"
)

// Queue capacities follow openpilot services.py; speeds are in meters per second unless converted.
const (
	QueueSizeLegacy    = 10 * 1024 * 1024 // 10MB - Used by all services in previous versions of msgq/openpilot
	QueueSizeBig       = 10 * 1024 * 1024 // 10MB - modelV2, video encoders
	QueueSizeMedium    = 2 * 1024 * 1024  // 2MB - CAN, controlsState
	QueueSizeSmall     = 250 * 1024       // 250KB - most services
	DefaultSegmentSize = 1 * 1024 * 1024  // 1MB - services not in openpilot list

	LoopDelay                 = 50 * time.Millisecond
	MPSToKPH                  = 3.6
	MPSToMPH                  = 2.237
	MPSToKnots                = 1.944
	KPHToMPS                  = 1 / MPSToKPH
	MPHToMPS                  = 1 / MPSToMPH
	KnotsToMPS                = 1 / MPSToKnots
	EnableSpeedRange          = 0.2       // m/s
	R                         = 6373000.0 // approximate radius of earth in meters
	ToRadians                 = math.Pi / 180
	ToDegrees                 = 180 / math.Pi
	QueryRadius               = float64(3000)      // meters
	PADDING                   = 10 / R * ToDegrees // 10 meters in degrees
	GroupAreaBoxDegrees       = 2
	AreaBoxDegrees            = float64(1.0 / 4) // Must be 1.0 divided by an integer number
	WaysPerFile               = 2000
	MaxOPSpeed                = 90 * MPHToMPS
	AcceptableBearingDeltaSin = 0.7071067811865475 // sin(45°) - max acceptable bearing mismatch
	MinWayDist                = 500                // meters. how many meters to look ahead before stopping gathering next ways.
	CurveCalcOffset           = 10 * MPHToMPS
)

// ServiceQueueSize maps service names to their queue sizes from openpilot's services.py
var ServiceQueueSize = map[string]int64{
	// BIG (10MB)
	"modelV2":            QueueSizeBig,
	"modelDataV2SP":      QueueSizeBig,
	"can":                QueueSizeBig,
	"procLog":            QueueSizeBig,
	"roadEncodeData":     QueueSizeBig,
	"driverEncodeData":   QueueSizeBig,
	"wideRoadEncodeData": QueueSizeBig,
	"qRoadEncodeData":    QueueSizeBig,

	// MEDIUM (2MB)
	"controlsState": QueueSizeMedium,
	"sendcan":       QueueSizeMedium,

	// SMALL (250KB) - most services
	"carState":            QueueSizeSmall,
	"carControl":          QueueSizeSmall,
	"carOutput":           QueueSizeSmall,
	"selfdriveState":      QueueSizeSmall,
	"gpsLocation":         QueueSizeSmall,
	"gpsLocationExternal": QueueSizeSmall,
	"liveLocationKalman":  QueueSizeSmall,
	"gpsNMEA":             QueueSizeSmall,
	"ubloxGnss":           QueueSizeSmall,
	"qcomGnss":            QueueSizeSmall,
	"gnssMeasurements":    QueueSizeSmall,

	// mapd
	"mapdOut":         QueueSizeMedium,
	"mapdExtendedOut": QueueSizeMedium,
	"mapdIn":          QueueSizeMedium,
	"mapdCli":         QueueSizeMedium,
}

// GetSegmentSize returns the appropriate segment size for a service
func GetSegmentSize(service string) int64 {
	isPrefixed := gomsgq.IsPrefixedMsgq()
	if !isPrefixed {
		return QueueSizeLegacy
	}
	if size, ok := ServiceQueueSize[service]; ok {
		return size
	}
	// Default to SMALL (250KB) to matches op default queue size
	return QueueSizeSmall
}

//go:embed download_menu.json
var boundingBoxesJSON []byte

//go:embed defaults.json
var defaultsJSON []byte

//go:embed recommended.json
var recommendedJSON []byte
