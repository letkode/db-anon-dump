package doctor

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

// A warning on stderr must not end up in the value read from stdout (docker prints some before its answer).
func TestDefaultRunKeepsStderrOutOfTheResult(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	out, err := DefaultDeps().Run(context.Background(), "sh", "-c", "echo warning >&2; echo /var/lib/docker")
	if err != nil || strings.TrimSpace(string(out)) != "/var/lib/docker" {
		t.Errorf("out %q, err %v", out, err)
	}
	out, err = DefaultDeps().Run(context.Background(), "sh", "-c", "echo boom >&2; exit 1")
	if err == nil || !strings.Contains(string(out), "boom") {
		t.Errorf("a failure must keep the error text: out %q, err %v", out, err)
	}
}
