// Package cli provides offline map generation and the interactive mapd console.
package cli

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/urfave/cli/v3"
	"pfeifer.dev/mapd/maps"
	m "pfeifer.dev/mapd/math"
	"pfeifer.dev/mapd/params"
	"pfeifer.dev/mapd/settings"
)

const (
	boundsCategory     = "Bounds"
	ioCategory         = "Inputs and Outputs"
	interactiveCommand = "interactive"
)

// Handle runs the requested subcommand or returns to start the daemon.
func Handle(newEngine func() ReplayEngine) {
	shouldExit := true
	cmd := newCommand(&shouldExit)
	cmd.Commands = append(cmd.Commands, replayCommand(newEngine))
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
	if shouldExit {
		os.Exit(0)
	}
}

func generateCommand() *cli.Command {
	return &cli.Command{
		Name:    "generate",
		Aliases: []string{"g"},
		Flags: []cli.Flag{
			&cli.Float64Flag{
				Category: boundsCategory,
				Name:     "minlat",
				Usage:    "Sets the minimum latitude in degrees used while generating offline maps",
				Value:    -90,
			},
			&cli.Float64Flag{
				Category: boundsCategory,
				Name:     "minlon",
				Usage:    "Sets the minimum longitude in degrees used while generating offline maps",
				Value:    -180,
			},
			&cli.Float64Flag{
				Category: boundsCategory,
				Name:     "maxlat",
				Usage:    "Sets the maximum latitude in degrees used while generating offline maps",
				Value:    90,
			},
			&cli.Float64Flag{
				Category: boundsCategory,
				Name:     "maxlon",
				Usage:    "Sets the maximum longitude in degrees used while generating offline maps",
				Value:    180,
			},
			&cli.Float64Flag{
				Category: boundsCategory,
				Name:     "overlap",
				Usage:    "Sets the amount in degrees to overlap each offline tile",
				Value:    0.001,
			},
			&cli.StringFlag{
				Category: ioCategory,
				Name:     "input-file",
				Usage:    "The open street maps pbf file to generate offline map files from",
				Aliases: []string{
					"i",
				},
				Value: "./map.osm.pbf",
			},
			&cli.StringFlag{
				Category: ioCategory,
				Aliases: []string{
					"o",
				},
				Usage: "The base directory to output the offline map files to",
				Name:  "output-directory",
				Value: fmt.Sprintf("%s/offline", params.GetBaseOpPath()),
			},
			&cli.BoolFlag{
				Category: ioCategory,
				Name:     "generate-empty-files",
				Usage:    "Generates map tiles that have no roads",
				Aliases: []string{
					"e",
				},
				Value: false,
			},
		},
		Usage: "Triggers a generation of map data from the pbf given by --input-file",
		Action: func(_ context.Context, cmd *cli.Command) error {
			offlineSettings := maps.OfflineSettings{
				Box: m.Box{
					MinPos: m.NewPosition(cmd.Float64("minlat"), cmd.Float64("minlon")),
					MaxPos: m.NewPosition(cmd.Float64("maxlat"), cmd.Float64("maxlon")),
				},
				Overlap:            cmd.Float64("overlap"),
				InputFile:          cmd.String("input-file"),
				OutputDirectory:    cmd.String("output-directory"),
				GenerateEmptyFiles: cmd.Bool("generate-empty-files"),
			}
			maps.GenerateOffline(offlineSettings)
			return nil
		},
	}
}

func commandList() []*cli.Command {
	return []*cli.Command{
		{
			Name:  "generate-download-menu",
			Usage: "Add archive selections to a download menu using local Natural Earth GeoJSON",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "menu", Value: "settings/download_menu.json"},
				&cli.StringFlag{Name: "countries", Required: true},
				&cli.StringFlag{Name: "states", Required: true},
				&cli.StringFlag{Name: "output", Required: true},
			},
			Action: func(_ context.Context, cmd *cli.Command) error {
				return settings.GenerateDownloadMenu(cmd.String("menu"), cmd.String("countries"), cmd.String("states"), cmd.String("output"))
			},
		},
		{
			Name:    interactiveCommand,
			Aliases: []string{"i"},
			Usage:   "Send commands to an active mapd instance",
			Action: func(context.Context, *cli.Command) error {
				interactive()
				return nil
			},
		},
		generateCommand(),
	}
}

func newCommand(shouldExit *bool) *cli.Command {
	cmd := &cli.Command{
		Flags:    []cli.Flag{msgqQueueSizeFlag()},
		Before:   configureMsgqQueueSize,
		Commands: commandList(),
		Name:     "Mapd",
		Usage:    "Start an instance of mapd",
		Action: func(context.Context, *cli.Command) error {
			*shouldExit = false
			return nil
		},
	}

	return cmd
}
