package commands

import (
	"fmt"
	"log/slog"

	"github.com/urfave/cli/v2"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

// CommandRestore returns the command metadata for the restore command.
func CommandRestore() *cli.Command {
	return &cli.Command{
		Name:   "restore",
		Usage:  "Restore an optimized directory to an unoptimized state.",
		Action: commandRestoreAction,
		Flags: []cli.Flag{
			FlagDirectory,
			FlagParallelLimit,
		},
	}
}

// commandRestoreAction is the primary entrypoint for the restore command.
func commandRestoreAction(ctx *cli.Context) error {
	opt, err := optimizer.NewOptimizer(
		ctx.Path(FlagNameDirectory),
		optimizer.WithParallelLimit(ctx.Int(FlagNameParallelLimit)),
		optimizer.WithLogger(ctx.Context.Value("logger").(*slog.Logger)),
	)
	if err != nil {
		return fmt.Errorf("failed to create optimizer: %w", err)
	}

	if err := opt.Restore(); err != nil {
		return fmt.Errorf("failed to restore directory: %w", err)
	}

	return nil
}
