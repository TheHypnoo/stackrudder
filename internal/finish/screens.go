package finish

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"time"
)

// screen matches files that change what users see, outside tests and stories.
var (
	screen = regexp.MustCompile(`(?i)\.(tsx|jsx|vue|svelte|astro|html|css|scss|sass|less)$`)
	story  = regexp.MustCompile(`(?i)\.stories\.[cm]?[jt]sx?$`)
)

func screens(files []string) bool {
	return slices.ContainsFunc(files, func(f string) bool {
		return screen.MatchString(f) && !testFile.MatchString(f) && !story.MatchString(f)
	})
}

// lookAt is what the agent hears when it changed a screen without looking at it.
const lookAt = "You changed what users see. Open it in the browser at a desktop and a phone width, compare it with the screens next to it, and fix what looks off; if you cannot run it, say why in one sentence. Then stop again with your answer to the user."

// browserTool names the tools that show a page, in Claude Code's and Codex's transcripts.
var browserTool = regexp.MustCompile(`(?i)claude-in-chrome|chrome-devtools|playwright|puppeteer|screenshot|orca browser|agent-browser`)

// looked reports whether the transcript shows a browser tool used since the request came.
func looked(transcript string, since time.Time) bool {
	f, err := os.Open(transcript)
	if err != nil {
		return false
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for lines.Scan() {
		b := lines.Bytes()
		if !browserTool.Match(b) || !bytes.Contains(b, []byte(`"tool_use"`)) && !bytes.Contains(b, []byte(`function_call"`)) {
			continue
		}
		var line struct{ Timestamp time.Time }
		if json.Unmarshal(b, &line) == nil && line.Timestamp.After(since) {
			return true
		}
	}
	return false
}
