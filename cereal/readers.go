package cereal

import (
	"pfeifer.dev/mapd/cereal/car"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
)

// MapdInReader extracts a settings command from an event.
func MapdInReader(evt log.Event) (custom.MapdIn, error) {
	return evt.MapdIn()
}

// MapdOutReader extracts map-based driving suggestions from an event.
func MapdOutReader(evt log.Event) (custom.MapdOut, error) {
	return evt.MapdOut()
}

// MapdExtendedOutReader extracts mapd diagnostics from an event.
func MapdExtendedOutReader(evt log.Event) (custom.MapdExtendedOut, error) {
	return evt.MapdExtendedOut()
}

// CarStateReader extracts vehicle telemetry from an event.
func CarStateReader(evt log.Event) (car.CarState, error) {
	return evt.CarState()
}

// ModelV2Reader extracts the driving model predictions from an event.
func ModelV2Reader(evt log.Event) (log.ModelDataV2, error) {
	return evt.ModelV2()
}

// GpsLocationReader extracts the internal GPS fix from an event.
func GpsLocationReader(evt log.Event) (log.GpsLocationData, error) {
	return evt.GpsLocation()
}

// GpsLocationExternalReader extracts the external GPS fix from an event.
func GpsLocationExternalReader(evt log.Event) (log.GpsLocationData, error) {
	return evt.GpsLocationExternal()
}

// SelfdriveStateReader extracts the driving state that supplies the current personality.
func SelfdriveStateReader(evt log.Event) (log.SelfdriveState, error) {
	return evt.SelfdriveState()
}
