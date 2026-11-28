//go:build unix

package spinner

import (
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// capture redirects one file descriptor (1 or 2) into a pipe and feeds what
// arrives there to the renderer.
type capture struct {
	fd    int
	saved int      // duplicate of the original fd, used to restore it
	pr    *os.File // pipe read end, read by the goroutine
	pw    *os.File // pipe write end, now also installed as fd
	s     *stream
	done  chan struct{}
}

// dupCloexec duplicates fd with close-on-exec set, so child processes
// started by fn do not inherit our saved copies.
func dupCloexec(fd int) (int, error) {
	return unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
}

func startCapture(fd int, dst *os.File, r *renderer) (*capture, error) {
	saved, err := dupCloexec(fd)
	if err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		unix.Close(saved)
		return nil, err
	}
	// Fd() switches pw to blocking mode. That is required: fd 1/2 share
	// its file description, and Go's os.Stdout/os.Stderr as well as child
	// processes expect blocking writes.
	if err := dup2(int(pw.Fd()), fd); err != nil {
		pr.Close()
		pw.Close()
		unix.Close(saved)
		return nil, err
	}
	c := &capture{fd: fd, saved: saved, pr: pr, pw: pw, s: &stream{dst: dst}, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		buf := make([]byte, 32*1024)
		for {
			n, err := pr.Read(buf)
			if n > 0 {
				r.write(c.s, buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	return c, nil
}

// stop restores the original fd and drains what is left in the pipe.
func (c *capture) stop() {
	dup2(c.saved, c.fd)
	unix.Close(c.saved)
	c.pw.Close()
	select {
	case <-c.done:
	case <-time.After(drainTimeout):
		// Something fn started still holds the pipe open; stop waiting.
	}
	c.pr.Close()
	<-c.done
}

func run(message string, fn func() error, cfg *config) (err error) {
	if !term.IsTerminal(2) {
		return fn()
	}
	ttyFd, dupErr := dupCloexec(2)
	if dupErr != nil {
		return fn()
	}
	tty := os.NewFile(uintptr(ttyFd), "spinner-tty")
	defer tty.Close()

	width := func() int {
		w, _, err := term.GetSize(ttyFd)
		if err != nil {
			return 0
		}
		return w
	}
	r := newRenderer(tty, width, cfg.frames, message)

	var caps []*capture
	if term.IsTerminal(1) {
		outFd, err := dupCloexec(1)
		if err == nil {
			out := os.NewFile(uintptr(outFd), "spinner-stdout")
			defer out.Close()
			if c, err := startCapture(1, out, r); err == nil {
				caps = append(caps, c)
			}
		}
	}
	if c, err := startCapture(2, tty, r); err == nil {
		caps = append(caps, c)
	}

	r.draw()
	stopTicker := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(cfg.interval)
		defer t.Stop()
		streams := make([]*stream, len(caps))
		for i, c := range caps {
			streams[i] = c.s
		}
		for {
			select {
			case <-stopTicker:
				return
			case <-t.C:
				r.tick(streams...)
			}
		}
	}()

	completed := false
	defer func() {
		close(stopTicker)
		wg.Wait()
		streams := make([]*stream, 0, len(caps))
		for _, c := range caps {
			c.stop()
			streams = append(streams, c.s)
		}
		r.finish(streams...)
		if !completed {
			return
		}
		if msg := cfg.okMsg; err == nil && msg != "" {
			tty.WriteString(msg + "\n")
		} else if msg := cfg.failMsg; err != nil && msg != "" {
			tty.WriteString(msg + "\n")
		}
	}()

	err = fn()
	completed = true
	return err
}
