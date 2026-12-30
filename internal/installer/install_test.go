package installer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineInstall(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "source")
	if err := os.WriteFile(exe, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"install", "install", "doctor"} {
		r, err := manageSkill(root, exe, cmd)
		if err != nil || r["matches"] != true || r["backup"] != nil {
			t.Fatal(cmd, r, err)
		}
	}
	dest := filepath.Join(root, "skills", "minipilot")
	marker := filepath.Join(dest, "SKILL.md")
	custom := []byte("---\nname: minipilot\n---\ncustom")
	if err := os.WriteFile(marker, custom, 0600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"doctor", "install"} {
		if _, err := manageSkill(root, exe, cmd); err == nil {
			t.Fatal(cmd)
		}
	}
	if _, err := activateSkill(root, filepath.Join(root, "missing"), dest, true, map[string]any{}); err == nil {
		t.Fatal("missing staging directory")
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != string(custom) {
		t.Fatal("rollback failed", err)
	}
	r, err := manageSkill(root, exe, "update")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(r["backup"].(string), "SKILL.md")); err != nil || string(b) != string(custom) {
		t.Fatal("backup", err)
	}
	if _, err := manageSkill(root, exe, "doctor"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := manageSkill(root, exe, "update"); err == nil {
		t.Fatal("replaced unrelated content")
	}
}
