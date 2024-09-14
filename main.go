package main

import (
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"

	"gitlab.com/l3ntil/redundant-file-optimizer/version"

	"github.com/urfave/cli/v2"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/commands"
)

const (
	FlagNameLogLevel = "log-level"
)

var levelFlagMapping = map[string]slog.Level{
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
			Action: func(context *cli.Context, s string) error {
				configuredLogLevel := strings.ToLower(context.String(FlagNameLogLevel))

				logLevel, ok := levelFlagMapping[configuredLogLevel]
				if !ok {
					return fmt.Errorf("invalid log level: %s", configuredLogLevel)
				}

				slog.SetLogLoggerLevel(logLevel)

				return nil
			},
		},
	},
	Commands: []*cli.Command{
		commands.CommandOptimize(),
		commands.CommandRestore(),
	},
}

func main() {
	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
