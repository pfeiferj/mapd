// Package cereal reads and publishes openpilot events over message queues.
package cereal

import (
	"log/slog"

	"pfeifer.dev/mapd/cereal/log"
	ms "pfeifer.dev/mapd/settings"
	"pfeifer.dev/mapd/utils"
)

// GpsSub prefers the external GPS stream once it produces a fix.
type GpsSub struct {
	gpsLocation         Subscriber[log.GpsLocationData]
	gpsLocationExternal Subscriber[log.GpsLocationData]
	useExt              bool
}

func (s *GpsSub) Read() (locationData log.GpsLocationData, success bool) {
	if s.useExt {
		return s.gpsLocationExternal.Read()
	}
	locationData, success = s.gpsLocationExternal.Read()
	if success {
		s.useExt = true
		slog.Info("Found gpsLocationExternal, switching to external GPS provider")
		return locationData, success
	}
	return s.gpsLocation.Read()
}

// Close releases both GPS subscriptions, including the inactive one.
func (s *GpsSub) Close() {
	utils.CloseAndLog(s.gpsLocation.Sub.Msgq.Close, "gpsLocation")
	utils.CloseAndLog(s.gpsLocationExternal.Sub.Msgq.Close, "gpsLocationExternal")
}

// GetGpsSub opens both GPS streams using the configured shadow flags.
func GetGpsSub() (gpsSub GpsSub) {
	return GpsSub{
		gpsLocation:         NewSubscriber("gpsLocation", GpsLocationReader, true, ms.Settings.SubscriberSettings.ShadowGpsLocation),
		gpsLocationExternal: NewSubscriber("gpsLocationExternal", GpsLocationExternalReader, true, ms.Settings.SubscriberSettings.ShadowGpsLocationExternal),
		useExt:              false,
	}
}
