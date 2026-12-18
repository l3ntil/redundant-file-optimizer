package commands

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer"
	"golang.org/x/term"
)

// LinkWarning explains the effect of an in-place edit on hard links.
const LinkWarning = "In-place edits affect all links to the same file."

// color adds terminal colors unless the user has disabled them.
func color(code, text string) string {
	terminal := os.Getenv("TERM")
	if os.Getenv("NO_COLOR") != "" || terminal == "dumb" || (runtime.GOOS == "windows" && terminal == "") {
		return text
	}

	return "\033[" + code + "m" + text + "\033[0m"
}

// displayPath quotes paths containing whitespace, quotes or nonprinting characters.
func displayPath(path string) string {
	for _, r := range path {
		if r == '"' || unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return strconv.Quote(path)
		}
	}

	return path
}

// count returns the given number of items in singular or plural form.
func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}

	return strconv.Itoa(n) + " " + noun
}

// size formats a byte count in binary units.
func size(bytes uint64) string {
	value := float64(bytes)
	unit := "B"

	for _, next := range []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		if value < 1024 {
			break
		}

		value /= 1024
		unit = next
	}

	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64) + " " + unit
}

// printSummary prints the results of the given operation to the terminal.
func printSummary(w io.Writer, report optimizer.Report, err error) {
	for _, warning := range report.Warnings {
		fmt.Fprintln(w, color("33", warning))
	}

	if err != nil {
		if report.Completed > 0 {
			fmt.Fprintf(w, "Completed %d of %d changes before the error.\n", report.Completed, report.Planned)
		}

		return
	}

	if report.DryRun {
		printPreview(w, report)
		return
	}

	switch report.Operation {
	case "optimize":
		switch {
		case report.Completed > 0:
			fmt.Fprintf(w, "Created %s.\n%s\n", count(report.Completed, "hard link"), LinkWarning)
		case report.Linked > 0:
			fmt.Fprintf(w, "No new links. %s already linked.\n", count(report.Linked, "file"))
		default:
			fmt.Fprintln(w, "No files to link.")
		}

	case "clone":
		if report.Completed == 0 {
			fmt.Fprintln(w, "No files to clone.")
			return
		}

		fmt.Fprintf(w, "Cloned %s.\n", count(report.Completed, "file"))

	case "restore":
		if report.Completed == 0 {
			fmt.Fprintln(w, "No links to restore.")
			return
		}

		fmt.Fprintf(w, "Restored %s.\n", count(report.Completed, "independent file"))

	case "copy":
		fmt.Fprintf(w, "Copied %s.\n", copySummary(report))

	case "verify":
		if report.Linked > 0 {
			fmt.Fprintf(w, "Verified %s.\n", count(report.Linked, "hard link"))
		} else if report.Hashed > 0 {
			fmt.Fprintf(w, "Verified %s.\n", count(report.Hashed, "file hash"))
		}
	}
}

// copySummary describes the entries created at the destination.
func copySummary(report optimizer.Report) string {
	var entries []string

	if report.Planned > 0 {
		files := count(report.Planned, "file")
		if report.DryRun {
			files += " (" + size(uint64(report.Bytes)) + ")"
		}

		entries = append(entries, files)
	}

	if report.Linked > 0 {
		entries = append(entries, count(report.Linked, "hard link"))
	}

	if report.Directories == 1 {
		entries = append(entries, "1 directory")
	} else if report.Directories > 1 {
		entries = append(entries, strconv.Itoa(report.Directories)+" directories")
	}

	if report.Symlinks > 0 {
		entries = append(entries, count(report.Symlinks, "symlink"))
	}

	switch len(entries) {
	case 0:
		return "an empty directory"
	case 1:
		return entries[0]
	default:
		last := len(entries) - 1

		return strings.Join(entries[:last], ", ") + " and " + entries[last]
	}
}

// printPreview lists the files that would be modified or skipped.
func printPreview(w io.Writer, report optimizer.Report) {
	out := bufio.NewWriter(w)
	defer out.Flush()

	fmt.Fprintln(out, color("33", "Dry run."), "No files changed.")

	// Quote the paths before calculating the column widths
	for i := range report.Changes {
		change := &report.Changes[i]
		change.Path = displayPath(change.Path)
		change.Reference = displayPath(change.Reference)
	}

	if report.Planned+report.Directories+report.Symlinks > 0 {
		fmt.Fprintln(out)

		if report.Operation == "copy" {
			printCopy(out, report.Changes)
		} else {
			printChanges(out, report, terminalWidth(w))
		}

		fmt.Fprintln(out)
	}

	for _, change := range report.Changes {
		if change.Reason != "" {
			fmt.Fprintf(out, "Skipped %s (%s).\n", change.Path, change.Reason)
		}
	}

	if report.Operation == "copy" {
		fmt.Fprintf(out, "Would copy %s.\n", copySummary(report))
		return
	}

	if report.Planned == 0 {
		return
	}

	total := size(uint64(report.Bytes))

	switch report.Operation {
	case "optimize":
		if report.Planned == 1 {
			fmt.Fprintf(out, "Would replace 1 duplicate (%s) with a hard link.\n", total)
		} else {
			fmt.Fprintf(out, "Would replace %d duplicates (%s) with hard links.\n", report.Planned, total)
		}

		fmt.Fprintln(out, LinkWarning)

	case "clone":
		fmt.Fprintf(out, "Would clone %s (%s). Clones can be edited separately.\n", count(report.Planned, "file"), total)

	case "restore":
		fmt.Fprintf(out, "Restoring %s would take %s.", count(report.Planned, "file"), total)
		if report.Available != nil {
			fmt.Fprintf(out, " %s available.", size(*report.Available))
		}

		fmt.Fprintln(out)
	}
}

// printCopy lists each destination path and the links that will be recreated.
func printCopy(out *bufio.Writer, changes []optimizer.Change) {
	for _, change := range changes {
		if change.Reason != "" {
			continue
		}

		out.WriteString("  ")
		out.WriteString(change.Path)
		if change.Reference != "" {
			out.WriteString("  (hard link to ")
			out.WriteString(change.Reference)
			out.WriteByte(')')
		} else if change.Kind != "" {
			out.WriteString("  (" + change.Kind + ")")
		}

		out.WriteByte('\n')
	}
}

// terminalWidth returns the terminal width in columns or a default of 80.
func terminalWidth(w io.Writer) int {
	if file, ok := w.(*os.File); ok {
		if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
			return width
		}
	}

	return 80
}

// printChanges lists each file and its corresponding reference file.
func printChanges(out *bufio.Writer, report optimizer.Report, width int) {
	left, right := "Replace", "Link to"

	switch report.Operation {
	case "restore":
		left, right = "Make independent", "Currently linked to"
	case "clone":
		right = "Clone from"
	}

	column, reference := 19, len(right)
	for _, change := range report.Changes {
		if change.Reference == "" {
			continue
		}

		column = max(column, len(change.Path))
		reference = max(reference, len(change.Reference))

		// Use separate lines if the paths are too long or contain wide characters
		if column+reference+4 > width || len(change.Path) != utf8.RuneCountInString(change.Path) {
			column = 0
			break
		}
	}

	var padding string
	if column > 0 {
		fmt.Fprintf(out, "  %-*s  %s\n", column, left, right)
		padding = strings.Repeat(" ", column+2)
	}

	for _, change := range report.Changes {
		if change.Reference == "" {
			continue
		}

		if column == 0 {
			fmt.Fprintf(out, "  %s  %s\n  %s  %s\n", left, change.Path, right, change.Reference)
			continue
		}

		out.WriteString("  ")
		out.WriteString(change.Path)
		out.WriteString(padding[len(change.Path):])
		out.WriteString(change.Reference)
		out.WriteByte('\n')
	}
}

// verificationError returns an error describing the files that failed verification.
func verificationError(root string, issues []optimizer.Change) error {
	var message strings.Builder

	for _, issue := range issues {
		if issue.Path == "" {
			fmt.Fprintf(&message, "\n%s", issue.Reason)
			continue
		}

		path := color("31", displayPath(filepath.Join(root, issue.Path)))

		switch issue.Reason {
		case optimizer.MissingOrReplaced:
			fmt.Fprintf(&message, "\n%s is missing or was replaced.", path)
			if issue.Reference != "" {
				fmt.Fprintf(&message, "\nExpected a hard link to %s", displayPath(filepath.Join(root, issue.Reference)))
			}

		case optimizer.GroupSplit:
			if issue.Reference != "" {
				continue
			}

			fmt.Fprintf(&message, "\n%s is no longer linked as recorded.", path)
		case optimizer.ContentChanged:
			fmt.Fprintf(&message, "\nThe contents of %s have changed.", path)
		case optimizer.StaleCache:
			fmt.Fprintf(&message, "\nThe cache entry for %s is out of date.", path)
		default:
			fmt.Fprintf(&message, "\n%s %s", path, issue.Reason)
		}
	}

	return fmt.Errorf("%w%s", optimizer.ErrVerification, message.String())
}
