package commands

import "github.com/urfave/cli/v2"

const (
	FlagNameDirectory = "directory"
)

var FlagDirectory = &cli.PathFlag{
	Name:     FlagNameDirectory,
	Aliases:  []string{"d"},
	Usage:    "The directory to run this operation against.",
	Required: true,
}
