package finish

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	source   = regexp.MustCompile(`(?i)\.(go|py|rb|rs|java|kt|kts|scala|cs|swift|php|c|cc|cpp|h|hpp|m|ex|exs|dart|[cm]?[jt]sx?|vue|svelte)$`)
	testFile = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|specs?)/|_test\.(go|py|exs)$|(^|/)test_[^/]*\.py$|\.(test|spec)\.[cm]?[jt]sx?$|_spec\.rb$|tests?\.(java|kt|cs|swift|php)$`)
)

// untested reports a change to source code without a change to any test.
func untested(files []string) bool {
	return slices.ContainsFunc(files, source.MatchString) && !slices.ContainsFunc(files, testFile.MatchString)
}

// asks reports whether the agent ended with a question for the user.
func asks(answer string) bool {
	return strings.Contains(answer[max(0, len(answer)-1_000):], "?")
}

var (
	riskLine = regexp.MustCompile(`(?mi)^\W*risk:?\W*high`)
	riskPath = regexp.MustCompile(`(?i)(^|[/_.-])(migrations?|auth|security|permissions?|crypto|payments?|billing)([/_.-]|$)|\.sql$|^\.github/workflows/`)
)

// wanted limits the final check to risky changes, because it costs about as much as the change.
func wanted(answer string, files []string) bool {
	return os.Getenv("STACKRUDDER_CHECK") == "always" || riskLine.MatchString(answer) || slices.ContainsFunc(files, riskyFile)
}

// riskyFile is a path where a defect costs most: built in, or named by the user.
func riskyFile(file string) bool {
	return riskPath.MatchString(file) || matches("STACKRUDDER_RISK_PATHS", file)
}

// counted leaves out the files the user said never count for the check.
func counted(files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return matches("STACKRUDDER_IGNORE_PATHS", file) })
}

// matches reports whether file fits one of the comma-separated patterns in the variable:
// "dir/**" for everything under dir, "**/pattern" at any depth, otherwise a pattern for the
// whole path or for its name.
func matches(variable, file string) bool {
	for _, pattern := range strings.Split(os.Getenv(variable), ",") {
		pattern = strings.TrimSpace(pattern)
		if dir, ok := strings.CutSuffix(pattern, "/**"); ok && strings.HasPrefix(file, dir+"/") {
			return true
		}
		if whole, _ := path.Match(pattern, file); whole && pattern != "" {
			return true
		}
		if rest, ok := strings.CutPrefix(pattern, "**/"); ok { // path.Match has no "**": try each directory depth
			for at := file; ; {
				if m, _ := path.Match(rest, at); m {
					return true
				}
				_, after, more := strings.Cut(at, "/")
				if !more {
					break
				}
				at = after
			}
		}
		if name, _ := path.Match(pattern, path.Base(file)); name && pattern != "" {
			return true
		}
	}
	return false
}

var fileStart = regexp.MustCompile(`(?m)^diff --git `)

// fit shortens only the longest files of a change, usually generated ones, so that they
// do not push out the part that a person or an agent wrote.
func fit(change string, size int) string {
	if len(change) <= size {
		return change
	}
	var files []string
	starts := fileStart.FindAllStringIndex(change, -1)
	for i, start := range starts {
		end := len(change)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		files = append(files, change[start[0]:end])
	}
	share := size
	for total := size + 1; total > size; share /= 2 {
		total = 0
		for _, file := range files {
			total += min(len(file), share)
		}
		if total <= size {
			break
		}
	}
	var short strings.Builder
	for _, file := range files {
		if len(file) <= share {
			short.WriteString(file)
			continue
		}
		kept := strings.ToValidUTF8(file[:share], "")
		kept = kept[:strings.LastIndexByte(kept, '\n')+1]
		fmt.Fprintf(&short, "%s[%d more lines of this file's change are left out here; its current content is in the project]\n", kept, strings.Count(file[len(kept):], "\n"))
	}
	return short.String()
}

// isCode leaves out files that no test can check.
func isCode(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".mdx", ".txt", ".rst", ".adoc", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".pdf", ".lock":
		return false
	}
	return true
}
