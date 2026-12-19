package mainwin

import (
	"context"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
)

// waitLocalJobsForTest waits for all asynchronous local FileOps jobs to reach
// a terminal state and for their UI callbacks to finish.
func waitLocalJobsForTest(t *testing.T, app *App) {
	t.Helper()
	if app == nil || app.eng == nil || app.eng.FileOps == nil {
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		jobs := app.eng.FileOps.Jobs()
		active := false
		for _, jv := range jobs {
			if !jv.Status.IsTerminal() {
				active = true
				break
			}
		}
		if !active {
			for _, jv := range jobs {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, _ = app.eng.FileOps.WaitJob(ctx, jv.ID)
				cancel()
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for local file ops jobs")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitForJobTerminal waits for a single local job id.
func waitForJobTerminal(t *testing.T, app *App, id string) fileops.JobView {
	t.Helper()
	if app == nil || app.eng == nil || app.eng.FileOps == nil {
		t.Fatal("file ops unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	jv, err := app.eng.FileOps.WaitJob(ctx, id)
	if err != nil {
		t.Fatalf("wait job %s: %v", id, err)
	}
	return jv
}
