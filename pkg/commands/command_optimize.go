package commands

import (
	"fmt"

	"github.com/urfave/cli/v2"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
)

const (
	FlagNameIncludePattern = "include-pattern"
	FlagNameExcludePattern = "exclude-pattern"
)

// CommandOptimize returns the command metadata for the optimize command.
func CommandOptimize() *cli.Command {
	return &cli.Command{
		Name:   "optimize",
		Usage:  "Optimize the files under the given directory.",
		Action: commandOptimizeAction,
		Flags: []cli.Flag{
			&cli.PathFlag{
				Name:     FlagNameDirectory,
				Aliases:  []string{"d"},
				Usage:    "The directory to optimize files under.",
				Required: true,
			},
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
		},
	}
}

// commandOptimizeAction is the primary entrypoint for the optimize command.
func commandOptimizeAction(ctx *cli.Context) error {
	options := make([]optimizer.Option, 0)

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

	opt, err := optimizer.NewOptimizer(ctx.Path(FlagNameDirectory), options...)
	if err != nil {
		return fmt.Errorf("failed to create optimizer: %w", err)
	}

	if err := opt.Optimize(); err != nil {
		return fmt.Errorf("failed to optimize directory: %w", err)
	}

	return nil
}
