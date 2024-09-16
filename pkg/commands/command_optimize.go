package commands

import (
	"fmt"
	"log/slog"

	"github.com/urfave/cli/v2"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
)

const (
	FlagNameIncludePattern = "include-pattern"
	FlagNameExcludePattern = "exclude-pattern"
	FlagNameNoCache        = "no-cache"
)

// CommandOptimize returns the command metadata for the optimize command.
func CommandOptimize() *cli.Command {
	return &cli.Command{
		Name:   "optimize",
		Usage:  "Optimize the files under the given directory.",
		Action: commandOptimizeAction,
		Flags: []cli.Flag{
			FlagDirectory,
			FlagParallelLimit,
			&cli.StringSliceFlag{
				Name:    FlagNameIncludePattern,
				Aliases: []string{"i"},
				Usage: "Regex patterns matching files to explicitly include in this operation. " +
					"If defined, all non-matching files will be excluded.",
			},
			&cli.StringSliceFlag{
				Name:    FlagNameExcludePattern,
				Aliases: []string{"e"},
				Usage:   "Regex patterns matching files to explicitly exclude from this operation.",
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
func commandOptimizeAction(ctx *cli.Context) error {
	options := []optimizer.Option{
		optimizer.WithParallelLimit(ctx.Int(FlagNameParallelLimit)),
		optimizer.WithLogger(ctx.Context.Value("logger").(*slog.Logger)),
	}

	if ctx.IsSet(FlagNameIncludePattern) {
		patterns, err := util.BulkCompile(ctx.StringSlice(FlagNameIncludePattern))
		if err != nil {
			return fmt.Errorf("failed to compile patterns: %w", err)
		}

		options = append(options, optimizer.WithIncludes(patterns...))
	}

	if ctx.IsSet(FlagNameExcludePattern) {
		patterns, err := util.BulkCompile(ctx.StringSlice(FlagNameDirectory))
		if err != nil {
			return fmt.Errorf("failed to compile patterns: %w", err)
		}

		options = append(options, optimizer.WithExcludes(patterns...))
	}

	if ctx.Bool(FlagNameNoCache) {
		options = append(options, optimizer.WithCacheDisabled())
	}

	opt, err := optimizer.NewOptimizer(ctx.Path(FlagNameDirectory), options...)
	if err != nil {
		return fmt.Errorf("failed to create optimizer: %w", err)
	}

	if err := opt.Optimize(); err != nil {
		return fmt.Errorf("failed to optimize directory: %w", err)
	}

	return nil
}
