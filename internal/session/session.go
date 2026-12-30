package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"minipilot/internal/automation"
	"minipilot/internal/ipc"
	"minipilot/internal/report"
)

// Execute streams replies to the caller. Only the caller writes reports and image files.
func Execute(port int, idle time.Duration, end time.Time, steps [][]string, batch bool, rep *report.Run, dir string, emit func(any)) error {
	return session(port, idle, request{Steps: steps, End: end, Batch: batch, progress: rep, Capture: dir != "", dir: dir, emit: emit})
}

type request struct {
	emit     func(any)
	Steps    [][]string
	End      time.Time
	Batch    bool
	Control  string
	progress *report.Run
	Capture  bool
	dir      string
}
type reply struct {
	Capture  *automation.CaptureResult `json:",omitempty"`
	Value    any
	Image    string
	Failure  string
	Evidence *automation.Evidence
	Done     bool
}

func Manage(port int, cmd string, idle time.Duration, end time.Time, emit func(any)) error {
	return session(port, idle, request{Control: cmd, End: end, emit: emit})
}

func Reset(port int, end time.Time) error {
	return session(port, 0, request{Control: "reset", End: end})
}

func session(port int, idle time.Duration, r request) error {
	emit := r.emit
	if emit == nil {
		emit = func(any) {}
	}
	path, err := ipc.Path(port)
	if err != nil {
		return err
	}
	connect := func() (net.Conn, error) {
		return ipc.Dial(path, min(250*time.Millisecond, max(time.Millisecond, time.Until(r.End))))
	}
	conn, err := connect()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("session connection failed: %w", err)
		}
		if r.Control == "reset" {
			return nil
		}
		if r.Control == "stop" || r.Control == "status" {
			emit(obj{"running": false})
			return nil
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		child := exec.Command(exe, "_serve", strconv.Itoa(port), idle.String())
		for _, entry := range os.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			if !strings.EqualFold(key, "MINIPILOT_MCP_TOKEN") && !strings.EqualFold(key, "WECHAT_DEVTOOLS_CLI_TOKEN") {
				child.Env = append(child.Env, entry)
			}
		}
		ipc.HideWindow(child)
		if err = child.Start(); err != nil {
			return err
		}
		child.Process.Release()
		limit := min(3*time.Second, time.Until(r.End))
		until := time.Now().Add(limit)
		for time.Now().Before(until) {
			time.Sleep(25 * time.Millisecond)
			conn, err = connect()
			if err == nil {
				break
			}
		}
		if conn == nil {
			return fmt.Errorf("session unavailable at %s (%v); try -direct", path, err)
		}
	}
	defer conn.Close()
	r.End = r.End.UTC()
	conn.SetDeadline(r.End)
	if err = json.NewEncoder(conn).Encode(r); err != nil {
		return err
	}
	dec := json.NewDecoder(conn)
	index := 0
	for {
		var v reply
		if err = dec.Decode(&v); err != nil {
			return fmt.Errorf("session lost, verify state before retry: %w", err)
		}
		if v.Failure != "" {
			return errors.Join(errors.New(v.Failure), v.Evidence.Save(r.dir))
		}
		if v.Done {
			return nil
		}
		if v.Capture != nil {
			if index >= len(r.Steps) || r.Steps[index][0] != "capture" {
				return errors.New("unexpected capture")
			}
			if err = automation.SaveCapture(r.Steps[index][1], r.Steps[index][2], *v.Capture, emit); err != nil {
				return err
			}
		} else if v.Image != "" {
			if index >= len(r.Steps) || (r.Steps[index][0] != "screenshot" && r.Steps[index][0] != "annotate") {
				return errors.New("unexpected image")
			}
			if err = automation.SaveImage(r.Steps[index][1], v.Image, emit); err != nil {
				return err
			}
		} else if r.Control != "reset" {
			emit(v.Value)
		}
		if r.progress != nil && index < len(r.Steps) {
			r.progress.Passed(r.Steps[index])
		}
		index++
		if index < len(r.Steps) {
			if _, err = conn.Write([]byte{1}); err != nil {
				return err
			}
		}
	}
}

type obj map[string]any
