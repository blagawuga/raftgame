package level

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// This file is the only place in the program that starts a process. The
// source-policy test enforces that.

// Result is the outcome of one check.
type Result struct {
	Passed   bool
	Output   string
	Duration time.Duration
}

// Event is one streamed line from a running check, or its final result.
type Event struct {
	Line   string
	Done   bool
	Passed bool
	Err    string // non-empty when the check could not start
}

func command(dir string, race bool) *exec.Cmd {
	args := []string{"test", "-count=1", "-timeout", "180s"}
	if race {
		args = append(args, "-race")
	}
	cmd := exec.Command("go", append(args, ".")...)
	cmd.Dir = dir
	return cmd
}

// raceOffNotice is printed after the output of a check that ran without -race.
const raceOffNotice = "\nRACE CHECKING IS OFF: this machine cannot run go test -race.\n" +
	"Data races are not checked. Install gcc or clang to turn it on.\n"

// raceUnavailable reports whether go could not build with -race at all: no cgo,
// an unsupported platform, or a C compiler that does not work (the exercises use
// no cgo of their own). Such messages come before any test output, so only the
// first line counts, after any toolchain download notices.
func raceUnavailable(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "go: downloading ") {
			continue
		}
		if strings.HasPrefix(line, "# runtime/cgo") || strings.HasPrefix(line, "cgo: C compiler ") {
			return true
		}
		line = strings.TrimPrefix(line, "go: ")
		return strings.HasPrefix(line, "-race requires cgo") ||
			strings.HasPrefix(line, "-race is not supported on") ||
			strings.HasPrefix(line, "-race is only supported")
	}
	return false
}

// RunTest runs the level's acceptance test, copying output to out as it
// arrives (out may be nil). Where the race detector cannot run, usually for
// lack of a C compiler, it runs the test without it and says so.
func RunTest(dir string, out io.Writer) (Result, error) {
	start := time.Now()
	res, err := runOnce(dir, true, out)
	if err == nil && !res.Passed && raceUnavailable(res.Output) {
		res, err = runOnce(dir, false, out)
		if err == nil {
			res.Output += raceOffNotice
			if out != nil {
				_, _ = io.WriteString(out, raceOffNotice)
			}
		}
	}
	res.Duration = time.Since(start)
	return res, err
}

func runOnce(dir string, race bool, out io.Writer) (Result, error) {
	cmd := command(dir, race)

	var buf bytes.Buffer
	var w io.Writer = &buf
	if out != nil {
		w = io.MultiWriter(out, &buf)
	}
	cmd.Stdout = w
	cmd.Stderr = w

	err := cmd.Run()
	res := Result{Output: buf.String()}
	if err == nil {
		res.Passed = true
		return res, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		// A failing test is a result, not a runner error.
		return res, nil
	}
	return res, err
}

// CaptureTest runs the check without printing, for the review prompt.
func CaptureTest(dir string) (Result, error) {
	return RunTest(dir, nil)
}

// RunStream runs the check and streams every output line over a channel. The
// final Event has Done=true and Passed set. The channel is closed afterwards.
func RunStream(dir string) <-chan Event {
	ch := make(chan Event, 2048)
	go func() {
		defer close(ch)

		w := &lineWriter{ch: ch}
		res, err := RunTest(dir, w)
		w.flush()
		if err != nil {
			ch <- Event{Done: true, Err: fmt.Sprintf("could not run go test: %v", err)}
			return
		}
		ch <- Event{Done: true, Passed: res.Passed}
	}()
	return ch
}

// lineWriter turns a byte stream into one Event per line.
type lineWriter struct {
	ch      chan<- Event
	partial []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.partial = append(w.partial, p...)
	for {
		i := bytes.IndexByte(w.partial, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.ch <- Event{Line: strings.TrimSuffix(string(w.partial[:i]), "\r")}
		w.partial = w.partial[i+1:]
	}
}

func (w *lineWriter) flush() {
	if len(w.partial) > 0 {
		w.ch <- Event{Line: string(w.partial)}
		w.partial = nil
	}
}
