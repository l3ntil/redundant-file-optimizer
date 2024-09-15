package commands

import "github.com/urfave/cli/v2"

const (
	FlagNameDirectory     = "directory"
	FlagNameParallelLimit = "parallel-limit"
)

var FlagDirectory = &cli.PathFlag{
	Name:     FlagNameDirectory,
	Aliases:  []string{"d"},
	Usage:    "The directory to run this operation against.",
	Required: true,
}

var FlagParallelLimit = &cli.IntFlag{
	Name:    FlagNameParallelLimit,
	Aliases: []string{"p"},
	Usage:   "The maximum number of concurrent operations that can run at a time.",
	Value:   8,
}
