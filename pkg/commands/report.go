package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
	"golang.org/x/term"
)

// IsTerminal reports whether the writer is connected to a terminal.
func IsTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)

	return ok && term.IsTerminal(int(file.Fd()))
}

type progress struct {
	verb     string
	out      io.Writer
	width    int
	previous int

	started time.Time
	last    time.Time
}

// newProgress returns a progress display for the given operation.
func newProgress(writer io.Writer, verb string) *progress {
	started := time.Now()

	return &progress{
		verb:    verb,
		out:     writer,
		width:   terminalWidth(writer),
		started: started,
		last:    started,
	}
}

// update displays the number of files processed so far.
func (p *progress) update(done, total int) {
	if done == total || time.Since(p.last) < 250*time.Millisecond {
		return
	}

	p.last = time.Now()
	line := fmt.Sprintf("%s %d of %d files", p.verb, done, total)

	if len(line) >= p.width {
		line = fmt.Sprintf("%d/%d", done, total)
	} else if p.width > len(line)+len("  (0.0 files/s, about 1s left)") {
		elapsed := p.last.Sub(p.started)
		remaining := (elapsed / time.Duration(done) * time.Duration(total-done)).Round(time.Second)

		if remaining > 0 {
			details := fmt.Sprintf("  (%.1f files/s, about %s left)", float64(done)/elapsed.Seconds(), remaining)

			if len(line)+len(details) < p.width {
				line += details
			}
		}
	}

	fmt.Fprintf(p.out, "\r%-*s", p.previous, line)
	p.previous = len(line)
}

// clear removes the last progress line before the final report.
func (p *progress) clear() {
	if p.previous > 0 {
		fmt.Fprintf(p.out, "\r%*s\r", p.previous, "")
	}
}

// writeJSON writes the operation report and any error as a single JSON object.
func writeJSON(w io.Writer, report optimizer.Report, err error) error {
	output := struct {
		optimizer.Report
		Error string `json:"error,omitempty"`
	}{Report: report}

	if err != nil {
		output.Error = err.Error()
	}

	return json.NewEncoder(w).Encode(output)
}

// printReport prints the results of the given operation in plain text.
func printReport(w io.Writer, report optimizer.Report) {
	for _, warning := range report.Warnings {
		fmt.Fprintln(w, warning)
	}

	for _, change := range report.Changes {
		switch {
		case change.Reason != "":
			fmt.Fprintf(w, "Skip %q (%s)\n", change.Path, change.Reason)
		case change.Kind != "":
			fmt.Fprintf(w, "copy %s %q", change.Kind, change.Path)
			if change.Reference != "" {
				fmt.Fprintf(w, " <- %q", change.Reference)
			}

			fmt.Fprintln(w)
		case change.Reference != "":
			fmt.Fprintf(w, "%q <- %q\n", change.Path, change.Reference)
		default:
			fmt.Fprintf(w, "%s %q\n", report.Operation, change.Path)
		}
	}

	fmt.Fprintf(w, "%s  %d files, %d skipped, %d already linked, %d hashed, %d cache hits\n",
		report.Operation, report.Files, report.Skipped, report.Linked, report.Hashed, report.Hits)

	if report.Operation == "verify" {
		return
	}

	if report.DryRun {
		fmt.Fprintf(w, "%d changes proposed", report.Planned)
	} else {
		fmt.Fprintf(w, "%d of %d changes applied", report.Completed, report.Planned)
	}

	switch report.Operation {
	case "optimize":
		fmt.Fprintf(w, ", %d logical bytes reclaimable\n", report.Bytes)
	case "restore":
		fmt.Fprintf(w, ", %d bytes needed to restore\n", report.Bytes)
	default:
		fmt.Fprintf(w, ", %d logical bytes planned\n", report.Bytes)
	}

	if report.Available != nil {
		fmt.Fprintf(w, "%d bytes available for restore\n", *report.Available)
	}

	if report.Operation == "optimize" && report.Planned > 0 {
		fmt.Fprintln(w, "In-place edits affect every hard link to a file.")
	}

	if report.DryRun {
		fmt.Fprintln(w, "Dry run. No files changed.")
	}
}
