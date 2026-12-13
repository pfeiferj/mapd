package cereal

import (
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
)

// MapdInCreator initializes the settings input payload on an event.
func MapdInCreator(evt log.Event) (custom.MapdIn, error) {
	return evt.NewMapdIn()
}

// MapdOutCreator initializes the driving suggestions payload on an event.
func MapdOutCreator(evt log.Event) (custom.MapdOut, error) {
	return evt.NewMapdOut()
}

// MapdExtendedOutCreator initializes the diagnostics payload on an event.
func MapdExtendedOutCreator(evt log.Event) (custom.MapdExtendedOut, error) {
	return evt.NewMapdExtendedOut()
}
