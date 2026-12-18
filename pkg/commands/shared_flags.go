package commands

import (
	"errors"

	"github.com/urfave/cli/v3"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

const (
	FlagNameDirectory     = "directory"
	FlagNameParallelLimit = "parallel-limit"
	FlagNameDryRun        = "dry-run"
	FlagNameJSON          = "json"
)

var ErrUsage = errors.New("invalid arguments")

type LoggerKey struct{}

var FlagDirectory = &cli.StringFlag{
	Name:      FlagNameDirectory,
	Aliases:   []string{"d"},
	Usage:     "The directory to run this operation against.",
	Required:  true,
	TakesFile: true,
}

var FlagParallelLimit = &cli.IntFlag{
	Name:    FlagNameParallelLimit,
	Aliases: []string{"p"},
	Usage:   "The maximum number of concurrent operations that can run at a time.",
	Value:   optimizer.DefaultParallelLimit,
	Validator: func(limit int) error {
		if limit < 1 {
			return errors.New("must be positive")
		}

		return nil
	},
}

var FlagDryRun = &cli.BoolFlag{
	Name:  FlagNameDryRun,
	Usage: "List proposed changes without writing files.",
}

var FlagJSON = &cli.BoolFlag{
	Name:  FlagNameJSON,
	Usage: "Write a JSON report to stdout.",
}
