package spinner

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// shared records writes from both the terminal and stream destinations in
// order, tagging each so interleaving can be asserted.
type shared struct {
	b   *strings.Builder
	tag string
}

func (s shared) Write(p []byte) (int, error) {
	s.b.WriteString("[" + s.tag + ":" + string(p) + "]")
	return len(p), nil
}

func newTestRenderer(width int) (*renderer, *strings.Builder, *time.Time) {
	b := &strings.Builder{}
	now := time.Unix(0, 0)
	r := newRenderer(shared{b, "tty"}, func() int { return width }, []string{"A", "B"}, "working")
	r.now = func() time.Time { return now }
	return r, b, &now
}

func TestCompleteLinesPrintedAboveSpinner(t *testing.T) {
	r, b, _ := newTestRenderer(80)
	s := &stream{dst: shared{b, "out"}}
	r.draw()
	r.write(s, []byte("hello\nworld\n"))
	want := "[tty:" + clearLine + "A working]" +
		"[tty:" + clearLine + "]" +
		"[out:hello\nworld\n]" +
		"[tty:" + clearLine + "A working]"
	if got := b.String(); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestPartialLineHeldUntilNewline(t *testing.T) {
	r, b, _ := newTestRenderer(80)
	s := &stream{dst: shared{b, "out"}}
	r.draw()
	b.Reset()
	r.write(s, []byte("hel"))
	if b.Len() != 0 {
		t.Fatalf("partial line written early: %q", b.String())
	}
	r.write(s, []byte("lo\nnext"))
	if !strings.Contains(b.String(), "[out:hello\n]") {
		t.Fatalf("joined line missing: %q", b.String())
	}
	if string(s.partial) != "next" {
		t.Fatalf("partial = %q, want %q", s.partial, "next")
	}
}

func TestStalePartialFlushedOnTick(t *testing.T) {
	r, b, now := newTestRenderer(80)
	s := &stream{dst: shared{b, "out"}}
	r.draw()
	r.write(s, []byte("prompt"))
	b.Reset()
	r.tick(s)
	if strings.Contains(b.String(), "prompt") {
		t.Fatalf("fresh partial flushed: %q", b.String())
	}
	*now = now.Add(partialFlushAfter)
	b.Reset()
	r.tick(s)
	want := "[tty:" + clearLine + "][out:prompt\n][tty:" + clearLine + "A working]"
	if got := b.String(); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestFinishClearsAndFlushesRaw(t *testing.T) {
	r, b, _ := newTestRenderer(80)
	out := &stream{dst: shared{b, "out"}}
	errS := &stream{dst: shared{b, "err"}}
	r.draw()
	r.write(out, []byte("no newline"))
	r.write(errS, []byte("e"))
	b.Reset()
	r.finish(out, errS)
	want := "[tty:" + clearLine + "][out:no newline][err:e]"
	if got := b.String(); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	b.Reset()
	r.finish()
	if b.Len() != 0 {
		t.Fatalf("second finish wrote %q", b.String())
	}
}

func TestLineTruncatedToWidth(t *testing.T) {
	r, _, _ := newTestRenderer(6)
	r.frames = []string{"⠋"}
	if got := r.line(); got != "⠋ wor" {
		t.Fatalf("line = %q", got)
	}
	r.width = func() int { return 0 }
	if got := r.line(); got != "⠋ working" {
		t.Fatalf("unknown width: line = %q", got)
	}
}

func TestFramesAdvance(t *testing.T) {
	var buf bytes.Buffer
	r := newRenderer(&buf, nil, []string{"x", "y"}, "m")
	r.tick()
	r.tick()
	if got, want := buf.String(), clearLine+"y m"+clearLine+"x m"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
