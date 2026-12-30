package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Check the whole plan before opening a session. Exclusive creation at write
// time still protects files created by another process during the run.
func checkOutputs(steps [][]string, report, failure string) error {
	seen := map[string]string{}
	check := func(path, label string) error {
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		parent := filepath.Dir(abs)
		info, err := os.Stat(parent)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s: output parent must be a directory", label)
		}
		// Windows can allow access to the output folder while denying
		// traversal metadata on an ancestor in a restricted environment.
		if resolved, e := filepath.EvalSymlinks(parent); e == nil {
			parent = resolved
		}
		key := filepath.Join(parent, filepath.Base(abs))
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if prev, ok := seen[key]; ok {
			return fmt.Errorf("%s: output conflicts with %s: %s", label, prev, path)
		}
		seen[key] = label
		if _, err = os.Lstat(abs); err == nil {
			return fmt.Errorf("%s: output already exists: %s", label, path)
		} else if !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if report != "" {
		if err := check(report, "-report"); err != nil {
			return err
		}
	}
	if failure != "" {
		if err := check(failure, "-on-failure"); err != nil {
			return err
		}
	}
	for i, s := range steps {
		var paths []string
		switch s[0] {
		case "screenshot", "annotate":
			paths = s[1:2]
		case "capture":
			paths = s[1:3]
		}
		for _, path := range paths {
			if err := check(path, fmt.Sprintf("step %d", i+1)); err != nil {
				return err
			}
		}
	}
	return nil
}
