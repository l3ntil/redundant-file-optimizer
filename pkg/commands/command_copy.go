package commands

import (
	"fmt"
	"log/slog"

	"github.com/urfave/cli/v2"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

const (
	FlagNameCopyFrom = "from"
	FlagNameCopyTo   = "to"
)

// CommandCopy returns the command metadata for the copy command.
func CommandCopy() *cli.Command {
	return &cli.Command{
		Name:    "copy",
		Aliases: []string{"cp"},
		Usage:   "Copy an optimized directory to a new path.",
		Action:  commandCopyAction,
		Flags: []cli.Flag{
			FlagParallelLimit,
			&cli.PathFlag{
				Name:     "from",
				Aliases:  []string{"i"},
				Usage:    "The path of the optimized directory to copy.",
				Required: true,
			},
			&cli.PathFlag{
				Name:     "to",
				Aliases:  []string{"o"},
				Usage:    "The path to copy the optimized directory to.",
				Required: true,
			},
		},
	}
}

// commandCopyAction is the primary entrypoint for the copy command.
func commandCopyAction(ctx *cli.Context) error {
	opt, err := optimizer.NewOptimizer(
		ctx.Path(FlagNameCopyFrom),
		optimizer.WithParallelLimit(ctx.Int(FlagNameParallelLimit)),
		optimizer.WithLogger(ctx.Context.Value("logger").(*slog.Logger)),
	)
	if err != nil {
		return fmt.Errorf("failed to create optimizer: %w", err)
	}

	if _, err := opt.Copy(ctx.Path(FlagNameCopyTo)); err != nil {
		return fmt.Errorf("failed to restore directory: %w", err)
	}

	return nil
}
