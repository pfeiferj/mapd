package cereal

import (
	"log/slog"

	"pfeifer.dev/mapd/cereal/log"
	ms "pfeifer.dev/mapd/settings"
	"pfeifer.dev/mapd/utils"
)

type GpsSub struct {
	gpsLocation         Subscriber[log.GpsLocationData]
	gpsLocationExternal Subscriber[log.GpsLocationData]
	useExt              bool
}

func (s *GpsSub) Read() (locationData log.GpsLocationData, success bool) {
	if s.useExt {
		return s.gpsLocationExternal.Read()
	} else {
		locationData, success = s.gpsLocationExternal.Read()
		if success {
			s.useExt = true
			slog.Info("Found gpsLocationExternal, switching to external GPS provider")
			return locationData, success
		}
	}
	return s.gpsLocation.Read()
}

func (s *GpsSub) Close() {
	utils.CloseAndLog(s.gpsLocation.Sub.Msgq.Close, "gpsLocation")
	utils.CloseAndLog(s.gpsLocationExternal.Sub.Msgq.Close, "gpsLocationExternal")
}

func GetGpsSub() (gpsSub GpsSub) {
	return GpsSub{
		gpsLocation:         NewSubscriber("gpsLocation", GpsLocationReader, true, ms.Settings.SubscriberSettings.ShadowGpsLocation),
		gpsLocationExternal: NewSubscriber("gpsLocationExternal", GpsLocationExternalReader, true, ms.Settings.SubscriberSettings.ShadowGpsLocationExternal),
		useExt:              false,
	}
}
