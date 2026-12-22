package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/pkg/errors"
	"pfeifer.dev/mapd/cereal"
	"pfeifer.dev/mapd/cereal/custom"
	"pfeifer.dev/mapd/cereal/log"
	"pfeifer.dev/mapd/cli"
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
	"pfeifer.dev/mapd/params"
	ms "pfeifer.dev/mapd/settings"
	"pfeifer.dev/mapd/utils"
)

const mapLoadRetryDelay = time.Second

func main() {
	loadSettings()
	state := State{}
	state.Init()
	var lastMapLoadAttempt time.Time

	extendedState := ExtendedState{
		Pub:   cereal.NewPublisher("mapdExtendedOut", cereal.MapdExtendedOutCreator),
		state: &state,
	}
	extendedState.Pub.StartAutoPublish(time.Second)
	defer utils.CloseAndLog(extendedState.Pub.Pub.Msgq.Close, "mapdExtendedOut")
	defer extendedState.Pub.Stop()

	pub := cereal.NewPublisher("mapdOut", cereal.MapdOutCreator)
	pub.StartAutoPublish(ms.LoopDelay)
	defer utils.CloseAndLog(pub.Pub.Msgq.Close, "mapdOut")
	defer pub.Stop()
	state.Publisher = &pub

	sub := cereal.NewSubscriber("mapdIn", cereal.MapdInReader, false, false)
	defer utils.CloseAndLog(sub.Sub.Msgq.Close, "mapdIn")

	cli := cereal.NewSubscriber("mapdCli", cereal.MapdInReader, false, false)
	defer utils.CloseAndLog(cli.Sub.Msgq.Close, "mapdCli")

	gps := cereal.GetGpsSub()
	defer gps.Close()

	car := cereal.NewSubscriber("carState", cereal.CarStateReader, true, ms.Settings.SubscriberSettings.ShadowCarState)
	defer utils.CloseAndLog(car.Sub.Msgq.Close, "carState")

	model := cereal.NewSubscriber("modelV2", cereal.ModelV2Reader, true, ms.Settings.SubscriberSettings.ShadowModelV2)
	defer utils.CloseAndLog(model.Sub.Msgq.Close, "modelV2")

	selfdriveState := cereal.NewSubscriber("selfdriveState", cereal.SelfdriveStateReader, true, ms.Settings.SubscriberSettings.ShadowSelfdriveState)
	defer utils.CloseAndLog(selfdriveState.Sub.Msgq.Close, "selfdriveState")

	lastLoopTime := time.Now()

	for {
		lastLoopDuration := time.Since(lastLoopTime)
		time.Sleep(max(ms.LoopDelay-lastLoopDuration, 0))
		now := time.Now()
		extendedState.LoopRate.Add(now.Sub(lastLoopTime))
		lastLoopTime = now

		publishUpdates(&state, &extendedState)

		extendedState.readSettings(&sub, &cli)
		consumeOSMDownloadRequest()
		carData, carStateSuccess := car.Read()
		if carStateSuccess {
			state.UpdateCarState(carData)
			UpdateCurveSpeed(&state)
		}

		modelData, modelSuccess := model.Read()
		if modelSuccess {
			state.VisionCurveSpeed = calcVisionCurveSpeed(modelData, &state)
		}

		selfdriveData, selfdriveSuccess := selfdriveState.Read()
		if selfdriveSuccess {
			ms.Settings.SetPersonality(selfdriveData.Personality())
		}

		location, gpsSuccess := gps.Read()
		if gpsSuccess {
			state.updatePosition(location, &lastMapLoadAttempt)
		}

		// send at beginning of next loop
	}
}

func (state *State) updatePosition(location log.GpsLocationData, lastMapLoadAttempt *time.Time) {
	state.updatePositionAt(location, lastMapLoadAttempt, time.Now())
}

func (state *State) updatePositionAt(location log.GpsLocationData, lastMapLoadAttempt *time.Time, mapLoadTime time.Time) {
	var err error
	state.DistanceSinceLastPosition = 0
	state.Position = m.PosFromLocation(location)
	pos := state.Position
	box := state.Data.Box()
	if !box.PosInside(pos) || (!state.Data.Loaded && mapLoadTime.Sub(*lastMapLoadAttempt) >= mapLoadRetryDelay) {
		state.Data, err = maps.FindWaysAroundPosition(pos)
		*lastMapLoadAttempt = mapLoadTime
		if err != nil {
			slog.Debug("", "error", errors.Wrap(err, "Could not find ways around location"))
			return
		}
	}

	state.CurrentWay, err = GetCurrentWay(state.CurrentWay, state.NextWays, &state.Data, location)
	if err != nil {
		slog.Debug("could not get current way", "error", err)
	}

	state.NextWays, err = NextWays(location, state.CurrentWay, &state.Data, state.CurrentWay.OnWay.IsForward)
	if err != nil {
		slog.Debug("could not get next way", "error", err)
	}

	state.Path.Update(&state.CurrentWay, state.NextWays)
	state.Curvatures, err = GetMapCurvatures(state.Path)
	if err != nil {
		slog.Debug("could not get curvatures from current state", "error", err)
	}
	state.TargetVelocities = state.targetVelocities(state.Curvatures, float64(ms.Settings.CurrentPersonality().MapCurveTargetLatA))
}

func publishUpdates(state *State, extendedState *ExtendedState) {
	// Publish() only queues the latest state; the publisher's own
	// auto-publish loop owns the actual on-wire send rate, resending
	// the last message with a fresh timestamp if this loop stalls.
	err := state.Send()
	if err != nil {
		slog.Error("Failed to send update", "error", err)
	}
	err = extendedState.Send() // rebuilt at most once per second; publisher handles the send cadence
	if err != nil {
		slog.Error("Failed to send extended update", "error", err)
	}
}

func loadSettings() {
	ms.Settings.Default()                // set defaults so settings not already in param are defaulted
	settingsLoaded := ms.Settings.Load() // try loading settings before cli

	cli.Handle(newReplayEngine)

	if !settingsLoaded {
		ms.Settings.LoadWithRetries(5)
	}
}

func (extendedState *ExtendedState) readSettings(sub, cli *cereal.Subscriber[custom.MapdIn]) {
	// handle settings inputs from openpilot/cli
	input, inputSuccess := sub.Read()
	if inputSuccess {
		ms.Settings.Handle(input)
	}
	cliInput, cliSuccess := cli.Read()
	if cliSuccess {
		ms.Settings.Handle(cliInput)
	}

	progress, success := ms.Settings.GetDownloadProgress()
	if success {
		extendedState.DownloadProgress = progress
	}
}


// osmDownloadLocations is the request written by ZoomPilot's mapd_manager.
type osmDownloadLocations struct {
	Nations []string `json:"nations"`
	States  []string `json:"states"`
}

// consumeOSMDownloadRequest bridges ZoomPilot's shared Params request into
// mapd's native download handler. The Python manager writes JSON to the
// /dev/shm Params store; mapdIn is a separate cereal service and is not
// published by that manager.
func consumeOSMDownloadRequest() {
	const requestPath = "/dev/shm/params/d/OSMDownloadLocations"

	data, err := params.GetParam(requestPath)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("failed to read OSM download request", "error", err)
		}
		return
	}

	var request osmDownloadLocations
	if err := json.Unmarshal(data, &request); err != nil {
		slog.Warn("invalid OSM download request; leaving it queued", "error", err)
		return
	}

	paths := make([]string, 0, len(request.Nations)+len(request.States))
	for _, nation := range request.Nations {
		nation = strings.ToUpper(strings.TrimSpace(nation))
		if nation != "" {
			paths = append(paths, "nation."+nation)
		}
	}
	for _, state := range request.States {
		state = strings.ToUpper(strings.TrimSpace(state))
		if state != "" {
			paths = append(paths, "us_state."+state)
		}
	}
	if len(paths) == 0 {
		slog.Warn("OSM download request contains no locations; removing empty request")
		if err := params.RemoveParam(requestPath); err != nil {
			slog.Warn("failed to remove empty OSM download request", "error", err)
		}
		return
	}

	if ms.Settings.StartDownloadPath(strings.Join(paths, ",")) {
		slog.Info("accepted OSM download request", "paths", strings.Join(paths, ","))
		if err := params.RemoveParam(requestPath); err != nil {
			slog.Warn("failed to remove accepted OSM download request", "error", err)
		}
	}
}
