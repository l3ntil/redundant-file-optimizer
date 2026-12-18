package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"

	"github.com/urfave/cli/v3"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/commands"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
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

var app = &cli.Command{
	Name:         "redundant-file-optimizer",
	Usage:        "Deduplicate files with hard links. In-place edits affect all linked names.",
	Version:      version.Version,
	Suggest:      true,
	OnUsageError: usageError,

	// Let runCLI handle the exit code after the command returns
	ExitErrHandler: func(context.Context, *cli.Command, error) {},

	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    FlagNameLogLevel,
			Aliases: []string{"l"},
			Usage:   "The minimum level of logs to display.",
			Value:   "warn",
		},
	},
	Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		configuredLogLevel := cmd.String(FlagNameLogLevel)
		logLevel, ok := logLevelFlagMapping[configuredLogLevel]
		if !ok {
			return ctx, fmt.Errorf("%w: invalid log level %q", commands.ErrUsage, configuredLogLevel)
		}

		handler := slog.NewJSONHandler(cmd.ErrWriter, &slog.HandlerOptions{
			Level: logLevel,
		})

		return context.WithValue(ctx, commands.LoggerKey{}, slog.New(handler)), nil
	},
	Commands: []*cli.Command{
		commands.CommandOptimize(),
		commands.CommandRestore(),
		commands.CommandCopy(),
		commands.CommandVerify(),
	},
}

const terminalHelp = `Find duplicates and replace them with hard links.

Usage  {{.FullName}} [global options] command [command options]
{{template "visibleCommandTemplate" .}}
{{template "visibleFlagTemplate" .}}

Preview changes with
  {{.FullName}} optimize -d Studio --dry-run

` + commands.LinkWarning + "\n"

// usageError adds a spelling suggestion for an unrecognized flag.
func usageError(_ context.Context, cmd *cli.Command, err error, _ bool) error {
	name, unknown := strings.CutPrefix(err.Error(), "flag provided but not defined: -")
	if !unknown || !cmd.Root().Suggest || cli.SuggestFlag == nil {
		return fmt.Errorf("%w: %w", commands.ErrUsage, err)
	}

	flag := cli.SuggestFlag(cmd.Flags, name, cmd.HideHelp)
	if flag == "" {
		return fmt.Errorf("%w: unknown flag %q", commands.ErrUsage, name)
	}

	return fmt.Errorf("%w: unknown flag %q. Did you mean %s?", commands.ErrUsage, name, flag)
}

// runCLI runs the given command and returns its exit code.
func runCLI(ctx context.Context, args []string) int {
	err := app.Run(ctx, args)
	if err == nil {
		return 0
	}

	fmt.Fprintln(app.ErrWriter, err)

	switch {
	case errors.Is(err, commands.ErrUsage):
		return 2
	case errors.Is(err, optimizer.ErrVerification):
		return 3
	case errors.Is(err, context.Canceled):
		return 130
	}

	// urfave uses exit code 3 for unknown commands and help topics
	if exit, ok := errors.AsType[cli.ExitCoder](err); ok && exit.ExitCode() == 3 {
		return 2
	}

	return 1
}

// main is the primary entrypoint for the application.
func main() {
	if commands.IsTerminal(os.Stdout) {
		app.CustomRootCommandHelpTemplate = terminalHelp
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	status := runCLI(ctx, os.Args)
	stop()

	os.Exit(status)
}
