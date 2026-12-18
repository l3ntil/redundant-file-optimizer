package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
)

const (
	FlagNameIncludePattern = "include-pattern"
	FlagNameExcludePattern = "exclude-pattern"
	FlagNameNoCache        = "no-cache"
	FlagNameMinSize        = "min-size"
	FlagNameClone          = "clone"
	FlagNameFullSync       = "full-sync"
)

// CommandOptimize returns the command metadata for the optimize command.
func CommandOptimize() *cli.Command {
	return &cli.Command{
		Name:   "optimize",
		Usage:  "Share duplicate files using hard links. In-place edits affect all links.",
		Action: commandOptimizeAction,

		DisableSliceFlagSeparator: true,

		Flags: []cli.Flag{
			FlagDirectory,
			&cli.Int64Flag{
				Name:  FlagNameMinSize,
				Value: 1,
				Usage: "Skip files smaller than this many bytes.",
				Validator: func(size int64) error {
					if size < 0 {
						return errors.New("cannot be negative")
					}

					return nil
				},
			},
			&cli.BoolFlag{
				Name:  FlagNameClone,
				Usage: "Use copy-on-write clones for independent edits. Requires filesystem support.",
			},
			&cli.BoolFlag{
				Name:  FlagNameFullSync,
				Usage: "Flush the drive cache at each recovery step on macOS.",
			},
			FlagParallelLimit,
			FlagDryRun,
			FlagJSON,
			&cli.StringSliceFlag{
				Name:    FlagNameIncludePattern,
				Aliases: []string{"i"},
				Usage:   "Only include files matching one of the given regex patterns. Repeat -i for each pattern.",
			},
			&cli.StringSliceFlag{
				Name:    FlagNameExcludePattern,
				Aliases: []string{"e"},
				Usage:   "Exclude files matching the given regex pattern. Repeat -e for each pattern.",
			},
			&cli.BoolFlag{
				Name:    FlagNameNoCache,
				Aliases: []string{"c"},
				Usage:   "Whether the file cache should be ignored when building the file hash table.",
				Value:   false,
			},
		},
	}
}

// commandOptimizeAction is the primary entrypoint for the optimize command.
func commandOptimizeAction(ctx context.Context, cmd *cli.Command) error {
	options := []optimizer.Option{
		optimizer.WithMinSize(cmd.Int64(FlagNameMinSize)),
	}

	if cmd.IsSet(FlagNameIncludePattern) {
		patterns, err := util.BulkCompile(cmd.StringSlice(FlagNameIncludePattern))
		if err != nil {
			return fmt.Errorf("%w: %w", ErrUsage, err)
		}

		options = append(options, optimizer.WithIncludes(patterns...))
	}

	if cmd.IsSet(FlagNameExcludePattern) {
		patterns, err := util.BulkCompile(cmd.StringSlice(FlagNameExcludePattern))
		if err != nil {
			return fmt.Errorf("%w: %w", ErrUsage, err)
		}

		options = append(options, optimizer.WithExcludes(patterns...))
	}

	if cmd.Bool(FlagNameNoCache) {
		options = append(options, optimizer.WithCacheDisabled())
	}

	if cmd.Bool(FlagNameFullSync) {
		options = append(options, optimizer.WithFullSync())
	}

	verb := "Linking"
	if cmd.Bool(FlagNameClone) {
		verb = "Cloning"
		options = append(options, optimizer.WithClone())
	}

	return run(ctx, cmd, cmd.String(FlagNameDirectory), verb, (*optimizer.Optimizer).Optimize, options...)
}
