package automation

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestEvidence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "evidence")
	x := &Client{broken: true}
	e := x.Capture(2, "assert", nil)
	if len(e.Missing) != 4 {
		t.Fatal(e)
	}
	e.Screenshot = base64.StdEncoding.EncodeToString([]byte("test"))
	if err := e.Save(dir); err != nil {
		t.Fatal(err)
	}
	if err := CheckDestination(dir); err == nil {
		t.Fatal("existing directory accepted")
	}
	if err := e.Save(dir); err == nil {
		t.Fatal("overwrote evidence")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "screenshot.png")); err != nil || string(b) != "test" {
		t.Fatal(err)
	}
}
