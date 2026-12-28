package proc

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestOutputKeepsStderrOnFailure(t *testing.T) {
	name, args := "sh", []string{"-c", "echo out; echo oops >&2; exit 3"}
	if runtime.GOOS == "windows" {
		name, args = "cmd", []string{"/c", "echo out& echo oops 1>&2& exit 3"}
	}
	out, err := CommandContext(context.Background(), name, args...).Output()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("err = %v, want an *exec.ExitError", err)
	}
	if !strings.Contains(string(out), "out") {
		t.Errorf("stdout = %q, want it to contain %q", out, "out")
	}
	if !strings.Contains(string(ee.Stderr), "oops") {
		t.Errorf("ExitError.Stderr = %q, want it to contain %q", ee.Stderr, "oops")
	}
}
