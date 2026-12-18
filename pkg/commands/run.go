package commands

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/urfave/cli/v3"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
)

// run executes the given action and prints the results.
func run(ctx context.Context, cmd *cli.Command, path, verb string, action func(*optimizer.Optimizer) error, options ...optimizer.Option) error {
	if cmd.Args().Present() {
		return fmt.Errorf("%w: unexpected argument %q", ErrUsage, cmd.Args().First())
	}

	options = append(
		options,
		optimizer.WithContext(ctx),
		optimizer.WithParallelLimit(cmd.Int(FlagNameParallelLimit)),
	)

	if logger, ok := ctx.Value(LoggerKey{}).(*slog.Logger); ok {
		options = append(options, optimizer.WithLogger(logger))
	}

	app := cmd.Root()
	asJSON := cmd.Bool(FlagNameJSON)

	var display *progress

	if cmd.Bool(FlagNameDryRun) {
		options = append(options, optimizer.WithDryRun())
	} else if verb != "" && !asJSON && IsTerminal(app.ErrWriter) {
		display = newProgress(app.ErrWriter, verb)
		options = append(options, optimizer.WithProgress(display.update))
	}

	opt, err := optimizer.NewOptimizer(path, options...)
	if err != nil {
		return err
	}

	err = action(opt)

	if display != nil {
		display.clear()
	}

	report := opt.Report()

	switch {
	case asJSON:
		if writeErr := writeJSON(app.Writer, report, err); writeErr != nil {
			return writeErr
		}

	case IsTerminal(app.Writer):
		printSummary(app.Writer, report, err)

	default:
		printReport(app.Writer, report)
	}

	if err == nil {
		return nil
	}

	if issues, ok := err.(*optimizer.VerificationError); ok && IsTerminal(app.ErrWriter) {
		return verificationError(path, issues.Changes)
	}

	return fmt.Errorf("%s %s: %w", cmd.Name, path, err)
}
