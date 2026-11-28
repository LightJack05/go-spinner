//go:build unix

package spinner

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRunReturnsError(t *testing.T) {
	want := errors.New("boom")
	if got := Run("x", func() error { return want }); got != want {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := Run("x", func() error { return nil }); got != nil {
		t.Fatalf("got %v want nil", got)
	}
}

func TestNestedRun(t *testing.T) {
	inner := errors.New("inner")
	err := Run("outer", func() error {
		return Run("inner", func() error { return inner })
	})
	if err != inner {
		t.Fatalf("got %v", err)
	}
}

func inode(t *testing.T, fd int) uint64 {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		t.Fatal(err)
	}
	return uint64(st.Ino)
}

func TestPanicRestoresFds(t *testing.T) {
	before1, before2 := inode(t, 1), inode(t, 2)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic swallowed")
			}
		}()
		Run("x", func() error { panic("bad") })
	}()
	if inode(t, 1) != before1 || inode(t, 2) != before2 {
		t.Fatal("fds not restored after panic")
	}
	if !active.CompareAndSwap(false, false) {
		t.Fatal("active flag left set")
	}
}

// TestHelperProcess is run as a child under a pseudo-terminal by
// TestUnderPTY; it is a no-op otherwise.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("SPINNER_HELPER") != "1" {
		t.Skip("helper")
	}
	err := Run("waiting", func() error {
		os.Stdout.WriteString("from-stdout\n")
		os.Stderr.WriteString("from-stderr\n")
		cmd := exec.Command("sh", "-c", "echo from-child; echo child-err >&2; sleep 0.3")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}, WithFinalMessage("all-done", "failed"))
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("after-run\n")
}

func TestUnderPTY(t *testing.T) {
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script(1) not available")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	inner := exe + " -test.run=^TestHelperProcess$ -test.v"
	var cmd *exec.Cmd
	if out, _ := exec.Command(script, "--version").CombinedOutput(); strings.Contains(string(out), "util-linux") {
		cmd = exec.Command(script, "-qec", inner, "/dev/null")
	} else { // BSD / macOS script
		cmd = exec.Command(script, "-q", "/dev/null", "sh", "-c", inner)
	}
	cmd.Env = append(os.Environ(), "SPINNER_HELPER=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	s := string(out)
	for _, want := range []string{"from-stdout", "from-stderr", "from-child", "child-err", "all-done", "after-run", "⠋ waiting"} {
		if !strings.Contains(s, want) {
			t.Errorf("output missing %q:\n%q", want, s)
		}
	}
	// Every line of real output must start at column 0 after a clear, never
	// glued to the end of a spinner frame.
	if strings.Contains(s, "waitingfrom") {
		t.Errorf("output spliced into spinner line:\n%q", s)
	}
	if i, j := strings.Index(s, "all-done"), strings.Index(s, "after-run"); i > j {
		t.Errorf("final message after later output:\n%q", s)
	}
}
