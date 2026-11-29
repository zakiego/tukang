package gate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEmptyCommandOpensAtOnce(t *testing.T) {
	held, err := Open(context.Background(), "  ", time.Second, nil)
	if err != nil || held != nil {
		t.Fatalf("got %v, %v; want nil, nil", held, err)
	}
	held.Release() // a nil gate releases without panicking
}

func TestGoOpensAndReleaseClosesStdin(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "released")
	// Prints go, then blocks on stdin like a lock holder would.
	cmd := `echo go; cat >/dev/null; touch "$MARKER"`
	held, err := Open(context.Background(), cmd, 5*time.Second, []string{"MARKER=" + marker})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("gate exited before release")
	}
	held.Release()
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("gate didn't see stdin close: %v", err)
	}
}

func TestExitBeforeGoRefusesWithLastStderrLine(t *testing.T) {
	_, err := Open(context.Background(), `echo starting >&2; echo "only 3 GB free" >&2; exit 1`, 5*time.Second, nil)
	r, ok := err.(*Refused)
	if !ok {
		t.Fatalf("err = %v, want *Refused", err)
	}
	if r.Reason != "only 3 GB free" {
		t.Fatalf("reason = %q", r.Reason)
	}
}

func TestTimeoutRefusesAndKills(t *testing.T) {
	start := time.Now()
	_, err := Open(context.Background(), `sleep 30`, 200*time.Millisecond, nil)
	if !IsRefused(err) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("timeout didn't kill the command")
	}
}

func TestReleaseKillsAGateThatIgnoresStdin(t *testing.T) {
	if testing.Short() {
		t.Skip("waits the 10 s grace")
	}
	held, err := Open(context.Background(), `echo go; trap '' TERM; sleep 60`, 5*time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	held.Release()
	if d := time.Since(start); d < 9*time.Second || d > 20*time.Second {
		t.Fatalf("release took %s, want about 10 s", d)
	}
}
