package commands

import (
	"context"

	"github.com/urfave/cli/v3"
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
			FlagDryRun,
			FlagJSON,
			&cli.StringFlag{
				Name:      FlagNameCopyFrom,
				Aliases:   []string{"i"},
				Usage:     "The path of the optimized directory to copy.",
				Required:  true,
				TakesFile: true,
			},
			&cli.StringFlag{
				Name:      FlagNameCopyTo,
				Aliases:   []string{"o"},
				Usage:     "The path to copy the optimized directory to.",
				Required:  true,
				TakesFile: true,
			},
		},
	}
}

// commandCopyAction is the primary entrypoint for the copy command.
func commandCopyAction(ctx context.Context, cmd *cli.Command) error {
	fromPath := cmd.String(FlagNameCopyFrom)
	toPath := cmd.String(FlagNameCopyTo)

	return run(ctx, cmd, fromPath, "Copying", func(opt *optimizer.Optimizer) error {
		_, err := opt.Copy(toPath)

		return err
	})
}
