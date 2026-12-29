package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// fin is the logo of docs/assets/logo-dark.png sampled into pixels, two per line of text:
// 1, 2 and 3 are its three tones, darkest first.
var fin = []string{
	"           1111111111111111 ",
	"        11111111111111111111",
	"       11111111111111111111 ",
	"      111111111111111111111 ",
	"      11111111111111111111  ",
	"     1111111111111111112    ",
	"     11111111111111222221   ",
	"    11111111111122222222    ",
	"    11111111222222222221    ",
	"   11111122222222222211     ",
	"   111222222222222233       ",
	"   112222222222333333       ",
	"  1122222222333333331       ",
	"  122222333333333333        ",
	"  22233333333333331         ",
	" 123333333333321            ",
	" 133333333311               ",
	" 23333321                   ",
	"133321                      ",
	" 11                         ",
}

var tones = map[byte]lipgloss.Color{'1': "#5F48B9", '2': "#9164F8", '3': "#B691F8"}

// logo draws the fin with half blocks: the upper pixel in the foreground, the lower one behind.
func logo() string {
	var lines []string
	for r := 0; r+1 < len(fin); r += 2 {
		var b strings.Builder
		for c := range fin[r] {
			top, bottom := fin[r][c], fin[r+1][c]
			switch {
			case top == ' ' && bottom == ' ':
				b.WriteByte(' ')
			case top == ' ':
				b.WriteString(lipgloss.NewStyle().Foreground(tones[bottom]).Render("▄"))
			case bottom == ' ' || bottom == top:
				glyph := "▀"
				if bottom == top {
					glyph = "█"
				}
				b.WriteString(lipgloss.NewStyle().Foreground(tones[top]).Render(glyph))
			default:
				b.WriteString(lipgloss.NewStyle().Foreground(tones[top]).Background(tones[bottom]).Render("▀"))
			}
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}
