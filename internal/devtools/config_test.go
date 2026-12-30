package devtools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIDEConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mcp.json")
	if err := os.WriteFile(p, []byte(`{"mcpServers":{"wechat-devtools":{"command":"not-executed","args":["mcp","--token=fixture"]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if v, err := ideToken(p); err != nil || v != "fixture" {
		t.Fatal(err)
	}
	if _, err := ideToken("relative.json"); err == nil {
		t.Fatal("relative path")
	}
}
