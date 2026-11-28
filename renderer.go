package spinner

import (
	"bytes"
	"io"
	"sync"
	"time"
	"unicode/utf8"
)

// clearLine moves the cursor to column 0 and erases the whole line.
const clearLine = "\r\x1b[2K"

// renderer draws the spinner and interleaves captured output above it.
// All terminal writes go through it under one mutex, so output and spinner
// frames never mix.
type renderer struct {
	mu      sync.Mutex
	term    io.Writer  // where the spinner is drawn (original stderr)
	width   func() int // terminal width in columns, <= 0 if unknown
	frames  []string
	message string
	frame   int
	drawn   bool
	now     func() time.Time
}

// stream is one captured output (stdout or stderr) with its pending
// incomplete line.
type stream struct {
	dst     io.Writer // original destination of this stream
	partial []byte
	since   time.Time // when partial became non-empty
}

func newRenderer(term io.Writer, width func() int, frames []string, message string) *renderer {
	return &renderer{
		term:    term,
		width:   width,
		frames:  frames,
		message: message,
		now:     time.Now,
	}
}

// line returns the spinner line for the current frame, truncated so that it
// never wraps (a wrapped line could not be erased with a single clear).
func (r *renderer) line() string {
	s := r.frames[r.frame%len(r.frames)] + " " + r.message
	w := 0
	if r.width != nil {
		w = r.width()
	}
	if w <= 1 {
		return s
	}
	max := w - 1 // keep the last column free to avoid pending-wrap quirks
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	n := 0
	for i := range s {
		if n == max {
			return s[:i]
		}
		n++
	}
	return s
}

func (r *renderer) clearLocked() {
	if r.drawn {
		io.WriteString(r.term, clearLine)
		r.drawn = false
	}
}

func (r *renderer) drawLocked() {
	io.WriteString(r.term, clearLine+r.line())
	r.drawn = true
}

// tick advances the animation and flushes incomplete lines that have been
// waiting too long.
func (r *renderer) tick(streams ...*stream) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	for _, s := range streams {
		if len(s.partial) > 0 && now.Sub(s.since) >= partialFlushAfter {
			r.clearLocked()
			s.dst.Write(append(s.partial, '\n'))
			s.partial = s.partial[:0]
		}
	}
	r.frame++
	r.drawLocked()
}

// draw draws the current frame.
func (r *renderer) draw() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.drawLocked()
}

// write handles a chunk of captured output: complete lines are printed above
// the spinner, a trailing incomplete line is held back.
func (r *renderer) write(s *stream, p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(s.partial) == 0 {
		s.since = r.now()
	}
	s.partial = append(s.partial, p...)
	i := bytes.LastIndexByte(s.partial, '\n')
	if i < 0 {
		return
	}
	wasDrawn := r.drawn
	r.clearLocked()
	s.dst.Write(s.partial[:i+1])
	rest := copy(s.partial, s.partial[i+1:])
	s.partial = s.partial[:rest]
	if len(s.partial) > 0 {
		s.since = r.now()
	}
	if wasDrawn {
		r.drawLocked()
	}
}

// finish removes the spinner and writes out any incomplete lines as-is, so the
// program's further output continues them naturally.
func (r *renderer) finish(streams ...*stream) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clearLocked()
	for _, s := range streams {
		if len(s.partial) > 0 {
			s.dst.Write(s.partial)
			s.partial = s.partial[:0]
		}
	}
}
