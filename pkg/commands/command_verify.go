package commands

import (
	"context"

	"github.com/urfave/cli/v3"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

// CommandVerify returns the command metadata for the verify command.
func CommandVerify() *cli.Command {
	return &cli.Command{
		Name:   "verify",
		Usage:  "Check recorded links and hashes without modifying files.",
		Action: commandVerifyAction,
		Flags: []cli.Flag{
			FlagDirectory,
			FlagParallelLimit,
			FlagJSON,
		},
	}
}

// commandVerifyAction is the primary entrypoint for the verify command.
func commandVerifyAction(ctx context.Context, cmd *cli.Command) error {
	return run(ctx, cmd, cmd.String(FlagNameDirectory), "", (*optimizer.Optimizer).Verify)
}
