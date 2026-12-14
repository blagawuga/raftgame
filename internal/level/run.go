package level

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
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

func command(dir string) *exec.Cmd {
	cmd := exec.Command("go", "test", "-race", "-count=1", "-timeout", "180s", ".")
	cmd.Dir = dir
	return cmd
}

// RunTest runs the level's acceptance test, copying output to out as it
// arrives (out may be nil).
func RunTest(dir string, out io.Writer) (Result, error) {
	cmd := command(dir)

	var buf bytes.Buffer
	var w io.Writer = &buf
	if out != nil {
		w = io.MultiWriter(out, &buf)
	}
	cmd.Stdout = w
	cmd.Stderr = w

	start := time.Now()
	err := cmd.Run()
	res := Result{Output: buf.String(), Duration: time.Since(start)}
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

		cmd := command(dir)
		pr, pw, err := os.Pipe()
		if err != nil {
			ch <- Event{Done: true, Err: err.Error()}
			return
		}
		cmd.Stdout = pw
		cmd.Stderr = pw

		if err := cmd.Start(); err != nil {
			pw.Close()
			pr.Close()
			ch <- Event{Done: true, Err: fmt.Sprintf("could not run go test: %v", err)}
			return
		}
		// The child owns the write end now; close ours so the reader sees EOF.
		pw.Close()

		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			ch <- Event{Line: scanner.Text()}
		}
		pr.Close()

		err = cmd.Wait()
		ch <- Event{Done: true, Passed: err == nil}
	}()
	return ch
}
