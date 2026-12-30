package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"minipilot/internal/buildinfo"
	"minipilot/skills"
)

func Command(a []string, emit func(any)) error {
	if len(a) < 1 || len(a) > 2 {
		return errors.New("skill install|update|doctor [codex|claude|cursor]")
	}
	agent := "codex"
	if len(a) == 2 {
		agent = a[1]
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	root := filepath.Join(home, "."+agent)
	switch agent {
	case "codex":
		if v := os.Getenv("CODEX_HOME"); v != "" {
			root = v
		}
	case "claude":
		if v := os.Getenv("CLAUDE_CONFIG_DIR"); v != "" {
			root = v
		}
	case "cursor":
	default:
		return errors.New("unknown agent")
	}
	if !filepath.IsAbs(root) {
		return errors.New("agent home must be absolute")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	result, err := manageSkill(root, exe, a[0])
	if result != nil {
		result["agent"] = agent
		emit(result)
	}
	return err
}

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "minipilot.exe"
	}
	return "minipilot"
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

func skillAssets() (map[string][]byte, error) {
	files := map[string][]byte{}
	const prefix = "minipilot/"
	err := fs.WalkDir(skills.Files, "minipilot", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := skills.Files.ReadFile(path)
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(path, prefix)] = data
		return nil
	})
	return files, err
}

func manageSkill(root, exe, cmd string) (map[string]any, error) {
	if cmd != "doctor" && cmd != "install" && cmd != "update" {
		return nil, errors.New("expected skill install, update or doctor")
	}
	dest := filepath.Join(root, "skills", "minipilot")
	info, err := os.Lstat(dest)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	installed := err == nil
	if installed && !info.IsDir() {
		return nil, errors.New("refusing non-directory or linked skill")
	}
	files, err := skillAssets()
	if err != nil {
		return nil, err
	}
	bin := filepath.Join("bin", binaryName())
	hash, err := digest(exe)
	if err != nil {
		return nil, err
	}
	match := installed
	if installed {
		for path, data := range files {
			actual, err := os.ReadFile(filepath.Join(dest, path))
			if err != nil || string(actual) != string(data) {
				match = false
				break
			}
		}
		existing, err := digest(filepath.Join(dest, bin))
		if err != nil || existing != hash {
			match = false
		}
	}
	result := map[string]any{"path": dest, "version": buildinfo.Version, "installed": installed, "matches": match}
	if match {
		return result, nil
	}
	if cmd == "doctor" {
		return result, errors.New("skill missing or differs from this binary")
	}
	if installed && cmd == "install" {
		return result, errors.New("skill already exists; use skill update to preserve a backup and replace it")
	}
	if !installed && cmd == "update" {
		return result, errors.New("use skill install first")
	}
	if installed {
		old, err := os.ReadFile(filepath.Join(dest, "SKILL.md"))
		if err != nil || !strings.Contains("\n"+strings.ReplaceAll(string(old), "\r\n", "\n"), "\nname: minipilot\n") {
			return nil, errors.New("refusing to replace an unrecognized skill")
		}
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return nil, err
	}
	// Stage outside the skills directory so partial copies are never discovered.
	stage, err := os.MkdirTemp(root, ".minipilot-stage-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	for path, data := range files {
		p := filepath.Join(stage, path)
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return nil, err
		}
		if err = os.WriteFile(p, data, 0600); err != nil {
			return nil, err
		}
	}
	if err = os.Mkdir(filepath.Join(stage, "bin"), 0700); err != nil {
		return nil, err
	}
	src, err := os.Open(exe)
	if err != nil {
		return nil, err
	}
	dst, err := os.OpenFile(filepath.Join(stage, bin), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		src.Close()
		return nil, err
	}
	_, err = io.Copy(dst, src)
	if err = errors.Join(err, src.Close(), dst.Close()); err != nil {
		return nil, err
	}
	if got, err := digest(filepath.Join(stage, bin)); err != nil || got != hash {
		return nil, errors.New("binary copy verification failed")
	}
	return activateSkill(root, stage, dest, installed, result)
}

func activateSkill(root, stage, dest string, installed bool, result map[string]any) (map[string]any, error) {
	var backup string
	if installed {
		parent, err := os.MkdirTemp(root, "minipilot-backup-")
		if err != nil {
			return nil, err
		}
		backup = filepath.Join(parent, "minipilot")
		if err = os.Rename(dest, backup); err != nil {
			return nil, fmt.Errorf("backup failed; stop running MiniPilot sessions first: %w", err)
		}
		result["backup"] = backup
	}
	if err := os.Rename(stage, dest); err != nil {
		if installed {
			err = errors.Join(err, os.Rename(backup, dest))
		}
		return nil, err
	}
	result["installed"] = true
	result["matches"] = true
	return result, nil
}
