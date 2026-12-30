package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type stepResult struct {
	Index    int    `json:"index"`
	Action   string `json:"action"`
	Status   string `json:"status"`
	Duration int64  `json:"durationMs"`
	Evidence string `json:"screenshot,omitempty"`
	Marked   string `json:"annotated,omitempty"`
}
type Run struct {
	Started    time.Time    `json:"started"`
	Status     string       `json:"status"`
	Duration   int64        `json:"durationMs"`
	Assertions int          `json:"assertionsPassed"`
	Steps      []stepResult `json:"steps"`
	file       *os.File
	next       int
	last       time.Time
}

func Begin(path string, steps [][]string) (*Run, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".json" && ext != ".md" {
		return nil, errors.New("report requires .json or .md")
	}
	r := &Run{Started: time.Now().UTC(), last: time.Now()}
	for i, s := range steps {
		action := s[0]
		if action == "assert" || action == "trace" || action == "storage" || action == "mock" {
			action += " " + s[1]
		}
		r.Steps = append(r.Steps, stepResult{Index: i + 1, Action: action, Status: "skipped"})
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	r.file = f
	return r, nil
}
func (r *Run) Passed(s []string) {
	if r == nil {
		return
	}
	step := &r.Steps[r.next]
	step.Status = "passed"
	step.Duration = time.Since(r.last).Milliseconds()
	if s[0] == "assert" {
		r.Assertions++
	}
	if s[0] == "screenshot" || s[0] == "annotate" || s[0] == "capture" {
		step.Evidence = s[1]
	}
	if s[0] == "capture" {
		step.Marked = s[2]
	}
	r.next++
	r.last = time.Now()
}
func (r *Run) Finish(runErr error) error {
	r.Duration = time.Since(r.Started).Milliseconds()
	r.Status = "passed"
	if runErr != nil {
		r.Status = "failed"
		if r.next < len(r.Steps) {
			step := &r.Steps[r.next]
			step.Status = "failed"
			step.Duration = time.Since(r.last).Milliseconds()
		}
	}
	var err error
	if strings.EqualFold(filepath.Ext(r.file.Name()), ".md") {
		var b strings.Builder
		fmt.Fprintf(&b, "# MiniPilot · %s\n\n%s · %d ms · %d assertions passed\n\n", r.Status, r.Started.Format(time.RFC3339), r.Duration, r.Assertions)
		b.WriteString("| Step | Action | Status | ms | Screenshot |\n| ---: | --- | --- | ---: | --- |\n")
		for _, s := range r.Steps {
			name := strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;", "\x60", "").Replace(s.Evidence)
			if name != "" {
				name = "\x60" + name + "\x60"
			}
			if s.Marked != "" {
				name += " / `" + strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;", "`", "").Replace(s.Marked) + "`"
			}
			fmt.Fprintf(&b, "| %d | %s | %s | %d | %s |\n", s.Index, s.Action, s.Status, s.Duration, name)
		}
		_, err = r.file.WriteString(b.String())
	} else {
		enc := json.NewEncoder(r.file)
		enc.SetIndent("", "  ")
		err = enc.Encode(r)
	}
	return errors.Join(err, r.file.Close())
}
