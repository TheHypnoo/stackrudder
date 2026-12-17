// Package editor is a text buffer with undo and redo.
package editor

import "slices"

// change replaces old with new at position at.
type change struct {
	at       int
	old, new []rune
}

// Editor holds the text and its history. Positions count characters.
type Editor struct {
	text    []rune
	history []change
	done    int // changes currently applied
	saved   int // value of done when the text was last saved
}

// New returns an editor with the given text, which counts as saved.
func New(text string) *Editor {
	return &Editor{text: []rune(text)}
}

// Text returns the current text.
func (e *Editor) Text() string { return string(e.text) }

// Replace changes the length characters at position at. Out of range positions
// are moved to the nearest valid one.
func (e *Editor) Replace(at, length int, text string) {
	at = min(max(at, 0), len(e.text))
	length = min(max(length, 0), len(e.text)-at)
	c := change{at: at, old: slices.Clone(e.text[at : at+length]), new: []rune(text)}
	if len(c.old) == 0 && len(c.new) == 0 {
		return
	}
	e.apply(c.at, len(c.old), c.new)
	e.history = append(e.history[:e.done], c)
	e.done++
}

func (e *Editor) apply(at, length int, text []rune) {
	e.text = slices.Concat(e.text[:at], text, e.text[at+length:])
}

// Undo reverts the last change and reports whether there was one.
func (e *Editor) Undo() bool {
	if e.done == 0 {
		return false
	}
	e.done--
	c := e.history[e.done]
	e.apply(c.at, len(c.new), c.old)
	return true
}

// Redo applies the last undone change and reports whether there was one.
func (e *Editor) Redo() bool {
	if e.done == len(e.history) {
		return false
	}
	c := e.history[e.done]
	e.apply(c.at, len(c.old), c.new)
	e.done++
	return true
}

// Save marks the current text as saved.
func (e *Editor) Save() { e.saved = e.done }

// Modified reports whether there are changes since the last save.
func (e *Editor) Modified() bool { return e.done != e.saved }
