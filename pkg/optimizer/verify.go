package optimizer

import (
	"errors"
	"os"
	"slices"
	"strings"
)

var ErrVerification = errors.New("verification failed")

const (
	Interrupted       Reason = "interrupted operation"
	ContentChanged    Reason = "content changed"
	MissingOrReplaced Reason = "missing or replaced"
	GroupSplit        Reason = "group split"
	StaleCache        Reason = "stale cache"
)

// VerificationError lists the differences between the recorded and current files.
type VerificationError struct {
	Changes []Change
}

// Error returns a list of the files that failed verification and their corresponding errors.
func (e *VerificationError) Error() string {
	issues := make([]string, len(e.Changes))
	for i, change := range e.Changes {
		if change.Path == "" {
			issues[i] = string(change.Reason)
		} else {
			issues[i] = change.Path + " " + string(change.Reason)
		}
	}

	slices.Sort(issues)

	return ErrVerification.Error() + ": " + strings.Join(issues, ", ")
}

// Unwrap identifies the error as a failed verification.
func (e *VerificationError) Unwrap() error {
	return ErrVerification
}

// Verify validates the hard links and file hashes in the data file.
func (o *Optimizer) Verify() error {
	return o.run("verify", o.verify)
}

// verify reports interrupted operations, changed link groups and stale cache entries.
func (o *Optimizer) verify(root *os.Root) error {
	t, err := o.scan(root)
	if err != nil {
		return err
	}

	if len(o.data.SharedFiles) == 0 && len(o.data.FileCache) == 0 && o.data.Pending == "" {
		o.report.Warnings = append(o.report.Warnings, "No recorded links or hashes to verify.")
		return nil
	}

	var files []*file
	for _, f := range t.files {
		_, cached := o.data.FileCache[f.path]
		_, linked := o.data.Origins[f.path]

		if cached || linked {
			files = append(files, f)
		}
	}

	if o.data.Version == 0 {
		for _, paths := range o.data.SharedFiles {
			for _, path := range paths {
				if f := t.byPath[path]; f != nil {
					files = append(files, f)
				}
			}
		}
	}

	if err := o.hashFiles(root, files, false); err != nil {
		return err
	}

	var issues []Change

	if o.data.Pending != "" {
		issues = append(issues, Change{Reason: Interrupted})
	}

	type linkGroup struct {
		reference string
		count     int
	}

	for hash, paths := range o.data.SharedFiles {
		var missing []string
		groups := make(map[fileID]linkGroup)

		for _, path := range paths {
			f := t.byPath[path]
			if f == nil || (o.data.Version != 0 && o.data.Origins[path].ID != f.id) {
				missing = append(missing, path)
				continue
			}

			group := groups[f.id]
			if group.count == 0 {
				group.reference = path
			} else {
				o.report.Linked++
			}

			group.count++
			groups[f.id] = group

			if f.hash != hash {
				issues = append(issues, Change{Path: path, Reason: ContentChanged})
			}
		}

		for _, path := range missing {
			id := o.data.Origins[path].ID
			issues = append(issues, Change{Path: path, Reference: groups[id].reference, Reason: MissingOrReplaced})
		}

		for _, group := range groups {
			if group.count == 1 || (o.data.Version == 0 && len(groups) > 1) {
				split := Change{Path: paths[0], Reason: GroupSplit}
				if len(missing) != 0 && o.data.Version != 0 {
					split.Reference = missing[0]
				}

				issues = append(issues, split)
				break
			}
		}
	}

	for path, entry := range o.data.FileCache {
		f := t.byPath[path]
		if f == nil || !entry.MatchesFileInfo(f.info) ||
			entry.Hash != f.hash.String() || (o.data.Version == 1 && entry.ID != f.id) {
			issues = append(issues, Change{Path: path, Reason: StaleCache})
		}
	}

	if len(issues) > 0 {
		return &VerificationError{Changes: issues}
	}

	return nil
}
