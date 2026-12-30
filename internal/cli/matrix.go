package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"minipilot/internal/automation"
	"minipilot/internal/devtools"
	"minipilot/internal/report"
)

type matrixDevice struct {
	Name  string `json:"name"`
	Model string `json:"model"`
}
type matrixRow struct {
	Device     matrixDevice `json:"device"`
	Status     string       `json:"status"`
	Folder     string       `json:"folder"`
	Width      float64      `json:"width,omitempty"`
	Assertions int          `json:"assertionsPassed"`
	Duration   int64        `json:"durationMs"`
	Heap       uint64       `json:"heapBytes,omitempty"`
}
type matrixResult struct {
	Original matrixDevice `json:"original"`
	Restored bool         `json:"restored"`
	Rows     []matrixRow  `json:"runs"`
}

func planMatrix(data obj, names []string) (matrixResult, error) {
	var plan matrixResult
	var list struct {
		Current matrixDevice
		Devices []matrixDevice
	}
	b, err := json.Marshal(data)
	if err != nil {
		return plan, err
	}
	if json.Unmarshal(b, &list) != nil || list.Current.Name == "" {
		return plan, errors.New("missing current device")
	}
	available := map[string]matrixDevice{}
	for _, d := range list.Devices {
		if d.Name == "" {
			continue
		}
		if d.Model == "" {
			d.Model = d.Name
		}
		if _, ok := available[d.Name]; ok {
			return plan, errors.New("ambiguous IDE device list")
		}
		available[d.Name] = d
	}
	plan.Original = available[list.Current.Name]
	if plan.Original.Name == "" {
		return plan, errors.New("current device cannot be restored from list")
	}
	for i, n := range names {
		d, ok := available[n]
		if !ok {
			return plan, fmt.Errorf("unknown device %q; use device PROJECT for exact names", n)
		}
		plan.Rows = append(plan.Rows, matrixRow{Device: d, Folder: fmt.Sprintf("%02d", i+1), Status: "skipped"})
	}
	return plan, nil
}

// Reuse a case without allowing its screenshot paths to escape the run folder.
func matrixSteps(src [][]string, dir string) [][]string {
	steps := make([][]string, len(src))
	for i, s := range src {
		steps[i] = append([]string(nil), s...)
		if s[0] == "screenshot" || s[0] == "annotate" {
			steps[i][1] = filepath.Join(dir, fmt.Sprintf("%03d-%s.png", i+1, s[0]))
		}
		if s[0] == "capture" {
			steps[i][1] = filepath.Join(dir, fmt.Sprintf("%03d-screenshot.png", i+1))
			steps[i][2] = filepath.Join(dir, fmt.Sprintf("%03d-annotate.png", i+1))
		}
	}
	return steps
}

// Poll observations only. A device response can precede a simulator restart.
func matrixCase(ctx context.Context, port int, row *matrixRow, src [][]string, out string) (err error) {
	dir := filepath.Join(out, row.Folder)
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	steps := matrixSteps(src, dir)
	rep, err := report.Begin(filepath.Join(dir, "report.md"), steps)
	if err != nil {
		return err
	}
	defer func() {
		row.Assertions = rep.Assertions
		err = errors.Join(err, rep.Finish(err))
	}()
	x, width, err := matrixConnect(ctx, port, row.Device)
	if err != nil {
		return err
	}
	row.Width = width
	defer x.Close()
	stop := context.AfterFunc(ctx, func() { x.Close() })
	defer stop()

	return x.Execute(steps, true, rep, filepath.Join(dir, "failure"), nil)
}

func runMatrix(a []string, ide, port int, timeout time.Duration) (err error) {
	if len(a) < 5 || len(a) > 36 || timeout > time.Hour {
		return errors.New("matrix PROJECT CASE.json NEW_DIR MODEL [MODEL...] (1..32 runs, timeout <= 1h)")
	}
	steps, err := automation.ReadBatch(a[2])
	if err != nil {
		return err
	}
	if err = automation.Validate(steps, true); err != nil {
		return err
	}
	out := a[3]
	if strings.TrimSpace(out) == "" {
		return errors.New("missing matrix output directory")
	}
	if err = automation.CheckDestination(out); err != nil {
		return err
	}
	root, err := devtools.ProjectRoot(a[1], false)
	if err != nil {
		return err
	}
	ide, err = devtools.DevicePort(ide)
	if err != nil {
		return err
	}
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	info, err := devtools.DeviceContext(ctx, []string{"device", root}, ide)
	if err != nil {
		return err
	}
	plan, err := planMatrix(info, a[4:])
	if err != nil {
		return err
	}
	if err = os.Mkdir(out, 0700); err != nil {
		return err
	}
	end, _ := ctx.Deadline()
	current := plan.Original.Name
	restore := false
	defer func() {
		if restore {
			cleanup, done := context.WithTimeout(context.Background(), 30*time.Second)
			defer done()
			_, e := devtools.DeviceContext(cleanup, []string{"device", root, plan.Original.Name}, ide)
			if e == nil {
				var x *automation.Client
				x, _, e = matrixConnect(cleanup, port, plan.Original)
				if x != nil {
					x.Close()
				}
			}
			if e != nil {
				err = errors.Join(err, fmt.Errorf("restore %s unconfirmed: %w", plan.Original.Name, e))
			} else {
				plan.Restored = true
			}
		} else {
			plan.Restored = true
		}
		b, e := json.MarshalIndent(plan, "", "  ")
		if e == nil {
			e = os.WriteFile(filepath.Join(out, "matrix.json"), b, 0600)
		}
		err = errors.Join(err, e)
		emit(plan)
	}()
	_, actual, err := openAutomation(ctx, ide, root, port, end)
	if err != nil {
		return err
	}
	port = actual
	for i := range plan.Rows {
		if err = ctx.Err(); err != nil {
			return err
		}
		row := &plan.Rows[i]
		start := time.Now()
		row.Status = "failed"
		if current != row.Device.Name {
			restore = true
			_, err = devtools.DeviceContext(ctx, []string{"device", root, row.Device.Name}, ide)
			current = row.Device.Name
		}
		if err == nil {
			err = matrixCase(ctx, port, row, steps, out)
		}
		row.Duration = time.Since(start).Milliseconds()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		row.Heap = stats.HeapAlloc
		if err != nil {
			return fmt.Errorf("run %d (%s): %w", i+1, row.Device.Name, err)
		}
		row.Status = "passed"
		if current == plan.Original.Name {
			restore = false
		}
	}
	return nil
}

func matrixConnect(ctx context.Context, port int, d matrixDevice) (*automation.Client, float64, error) {
	return automation.ConnectDevice(ctx, port, d.Name, d.Model)
}
