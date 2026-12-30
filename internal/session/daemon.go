package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"minipilot/internal/automation"
	"minipilot/internal/buildinfo"
	"minipilot/internal/ipc"
)

func Serve(port int, idle time.Duration) error {
	path, err := ipc.Path(port)
	if err != nil {
		return err
	}
	ln, err := ipc.Listen(path)
	if err != nil {
		return err
	}
	defer ln.Close()
	d := daemon{port: port}
	defer d.drop()
	for {
		timer := time.AfterFunc(idle, func() { ln.Close() })
		conn, err := ln.Accept()
		if !timer.Stop() {
			if conn != nil {
				conn.Close()
			}
			return nil
		}
		if err != nil {
			return err
		}
		stop := d.handle(conn)
		conn.Close()
		if stop {
			return nil
		}
	}
}

type daemon struct {
	port          int
	x             *automation.Client
	connections   int
	failures      int
	recoveries    int
	previousCalls int
	retryAt       time.Time
}

func (d *daemon) failed(now time.Time) {
	d.failures++
	if d.failures >= 3 {
		d.retryAt = now.Add(10 * time.Second)
	}
}

func (d *daemon) healthy() {
	d.failures = 0
	d.retryAt = time.Time{}
}

func retryRead(r request) bool {
	if r.Batch || len(r.Steps) != 1 || len(r.Steps[0]) != 1 {
		return false
	}
	switch r.Steps[0][0] {
	case "page", "system", "snapshot":
		return true
	}
	return false
}

func (d *daemon) drop() {
	if d.x != nil {
		d.previousCalls += d.x.Calls()
		d.x.Close()
		d.x = nil
	}
}

// The client sends one JSON line, then a byte per acknowledged step. A stream
// read can end exactly at '}', leaving the newline for the next read.
func readRequest(in io.Reader, r *request) (io.Reader, error) {
	dec := json.NewDecoder(io.LimitReader(in, 8<<20))
	if err := dec.Decode(r); err != nil {
		return nil, err
	}
	rest := io.MultiReader(dec.Buffered(), in)
	var end [1]byte
	if _, err := io.ReadFull(rest, end[:]); err != nil {
		return nil, err
	}
	if end[0] != '\n' {
		return nil, errors.New("missing session request terminator")
	}
	return rest, nil
}

func (d *daemon) handle(c net.Conn) bool {
	c.SetDeadline(time.Now().Add(2 * time.Second))
	var r request
	acks, err := readRequest(c, &r)
	if err != nil {
		return false
	}
	if time.Until(r.End) <= 0 || time.Until(r.End) > time.Hour {
		return false
	}
	c.SetDeadline(r.End)
	enc := json.NewEncoder(c)
	fail := func(err error) bool { enc.Encode(reply{Failure: err.Error()}); return false }
	if r.Control != "" {
		if r.Control == "reset" {
			d.drop()
			d.healthy()
		}
		calls := d.previousCalls
		if d.x != nil {
			calls += d.x.Calls()
		}
		enc.Encode(reply{Value: obj{"version": buildinfo.Version, "running": r.Control != "stop", "pid": os.Getpid(), "port": d.port, "connections": d.connections, "rpcCalls": calls, "recoveries": d.recoveries, "consecutiveFailures": d.failures, "retryAfterMs": max(int64(0), time.Until(d.retryAt).Milliseconds())}})
		enc.Encode(reply{Done: true})
		return r.Control == "stop"
	}
	if err := automation.Validate(r.Steps, true); err != nil {
		return fail(err)
	}
	if remaining := time.Until(d.retryAt); remaining > 0 {
		return fail(fmt.Errorf("simulator unavailable after repeated failures; retry in %s", remaining.Round(time.Millisecond)))
	}
	// Leave enough of the caller's IPC deadline to send the error response.
	end := r.End.Add(-min(100*time.Millisecond, time.Until(r.End)/10))
	reused := d.x != nil
	connect := func() error {
		x, err := automation.Dial(d.port, end)
		if err != nil {
			d.failed(time.Now())
			return err
		}
		d.x = x
		d.connections++
		return nil
	}
	if !reused {
		if err := connect(); err != nil {
			return fail(err)
		}
	}
	x := d.x
	x.Reset(end)

	initialSeq := x.Calls()
	defer func() {
		if d.x == nil {
			return
		}

		_ = x.CleanupMock()
		if x.Broken() {
			d.drop()
			d.failed(time.Now())
		} else if x.Calls() > initialSeq {
			d.healthy()
		}
	}()
	if !d.retryAt.IsZero() {
		if !x.Probe() {
			return fail(errors.New("simulator recovery probe failed; no actions sent"))
		}
		d.healthy()
	}
	var sendErr error
	emitted := false
	send := func(v any) {
		emitted = true
		if pair, ok := v.(automation.CaptureResult); ok {
			sendErr = enc.Encode(reply{Capture: &pair})
		} else if img, ok := v.(automation.ImageResult); ok {
			sendErr = enc.Encode(reply{Image: img.Data})
		} else {
			sendErr = enc.Encode(reply{Value: v})
		}
	}
	for i, s := range r.Steps {
		if i > 0 {
			var ack [1]byte
			if _, err := io.ReadFull(acks, ack[:]); err != nil || ack[0] != 1 {
				return false
			}
		}
		err := x.RemoteStep(s, send)
		if err != nil && x.Broken() && reused && !emitted && !x.Streaming() && retryRead(r) && time.Until(end) > 250*time.Millisecond {
			d.drop()
			if reconnectErr := connect(); reconnectErr != nil {
				return fail(errors.Join(err, reconnectErr))
			}
			x = d.x
			initialSeq = 0

			err = x.RemoteStep(s, send)
			if err == nil {
				d.recoveries++
			}
		}
		if err != nil {
			err = errors.Join(err, x.CleanupMock())
			if r.Batch {
				err = fmt.Errorf("step %d: %w", i+1, err)
			}
			if r.Batch && r.Capture {
				enc.Encode(reply{Failure: err.Error(), Evidence: x.Capture(i+1, s[0], err)})
				return false
			}
			return fail(err)
		}
		if sendErr != nil {
			return false
		}
	}
	if err := x.CleanupMock(); err != nil {
		return fail(err)
	}
	enc.Encode(reply{Done: true})
	return false
}
