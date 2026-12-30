package resources

import (
	"os"
	"testing"
)

func TestIndependentSample(t *testing.T) {
	data, err := resourceSample()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := data["ide"].(map[string]any); !ok {
		t.Fatal("missing IDE summary")
	}
	for _, p := range data["minipilot"].([]processStats) {
		if int(p.PID) == os.Getpid() {
			t.Fatal("included sampler")
		}
	}
}
