package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"

	"github.com/urfave/cli/v2"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/commands"
	"gitlab.com/l3ntil/redundant-file-optimizer/version"
)

const (
	FlagNameLogLevel = "log-level"
)

var logLevelFlagMapping = map[string]slog.Level{
	"info":  slog.LevelInfo,
	"error": slog.LevelError,
	"warn":  slog.LevelWarn,
	"debug": slog.LevelDebug,
}

var app = &cli.App{
	Name:    "redundant-file-optimizer",
	Usage:   "Optimize redundant files using symbolic links.",
	Version: version.Version,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    FlagNameLogLevel,
			Aliases: []string{"l"},
			Usage:   "The minimum level of logs to display.",
			Value:   "warn",
		},
	},
	Before: func(ctx *cli.Context) error {
		loggerHandlerOptions := &slog.HandlerOptions{
			Level: slog.LevelInfo,
		}

		if ctx.IsSet(FlagNameLogLevel) {
			configuredLogLevel := ctx.String(FlagNameLogLevel)

			logLevel, ok := logLevelFlagMapping[configuredLogLevel]
			if !ok {
				return fmt.Errorf("invalid log level: %s", configuredLogLevel)
			}

			loggerHandlerOptions.Level = logLevel
		}

		ctx.Context = context.WithValue(
			ctx.Context,
			"logger",
			slog.New(
				slog.NewJSONHandler(os.Stderr, loggerHandlerOptions),
			),
		)

		return nil
	},
	Commands: []*cli.Command{
		commands.CommandOptimize(),
		commands.CommandRestore(),
		commands.CommandCopy(),
	},
}

func main() {
	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
