package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"minipilot/internal/automation"
	"minipilot/internal/devtools"
	"minipilot/internal/session"
)

func ide(port int, args []string, timeout time.Duration, auto int) error {
	cmd := args[0]
	if cmd == "project" {
		start := "."
		if len(args) == 2 {
			start = args[1]
		}
		path, err := devtools.ProjectRoot(start, true)
		if err != nil {
			return err
		}
		emit(obj{"project": path})
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	end, _ := ctx.Deadline()
	if cmd == "launch" {
		return devtools.Launch(ctx, port, emit)
	}
	port, err := devtools.Discover(port)
	if err != nil {
		return fmt.Errorf("IDE discovery: %w", err)
	}
	if cmd == "doctor" {
		r, err := devtools.Get(ctx, port, "islogin")
		if err != nil {
			return err
		}
		r["idePort"] = port
		if exe, e := devtools.Executable(); e == nil {
			r["executable"] = exe
		}
		emit(r)
		return nil
	}
	root, err := devtools.ProjectRoot(args[1], false)
	if err != nil {
		return err
	}
	q := url.Values{"project": {root}}
	if cmd == "close" {
		v, err := devtools.Get(ctx, port, "close?"+q.Encode())
		if err != nil {
			return err
		}
		if v["success"] != true {
			return errors.New("IDE did not confirm project close")
		}
		emit(v)
		return nil
	}
	v, actual, err := openAutomation(ctx, port, root, auto, end)
	if err != nil {
		return err
	}
	if cmd == "compile" {
		path, err := automation.AwaitPage(actual, end, args[2:])
		if err != nil {
			return fmt.Errorf("project reload requested on port %d: %w", actual, err)
		}
		v["ready"] = true
		v["path"] = path
		v["expectationChecked"] = len(args) > 2
	}
	emit(v)
	return nil
}

func openAutomation(ctx context.Context, port int, root string, auto int, end time.Time) (obj, int, error) {
	q := url.Values{"project": {root}, "autoPort": {strconv.Itoa(auto)}}
	v, err := devtools.Get(ctx, port, "auto?"+q.Encode())
	if err != nil {
		return nil, 0, err
	}
	n, ok := v["autoPort"].(float64)
	if !ok || n < 1 || n > 65535 || n != float64(int(n)) {
		return nil, 0, errors.New("IDE returned no valid automation port")
	}
	actual := int(n)
	if err = session.Reset(actual, end); err != nil {
		return nil, 0, fmt.Errorf("IDE reopened project but session reset failed: %w", err)
	}
	return v, actual, nil
}

func validateIDE(a []string) error {
	switch a[0] {
	case "launch", "doctor":
		if len(a) == 1 {
			return nil
		}
	case "project":
		if len(a) == 1 || len(a) == 2 && strings.TrimSpace(a[1]) != "" {
			return nil
		}
	case "open", "close", "compile":
		if len(a) >= 2 && strings.TrimSpace(a[1]) != "" {
			if len(a) == 2 {
				return nil
			}
			if a[0] == "compile" && a[2] == "assert" && automation.ValidateAssert(a[2:]) == nil && a[3] != "no-errors" && a[3] != "layout" && !strings.HasPrefix(a[4], "@") {
				return nil
			}
		}
	}
	return errors.New("expected launch, project [DIR], open PROJECT, close PROJECT or compile PROJECT [assert page/exists/text/data ...]")
}
