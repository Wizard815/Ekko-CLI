package tools

import (
	"testing"
	"time"
)

// Leaving a chat with a job still running must stop the job, not hang.
func TestTools_KillJobsStopsARunningJobAndReturns(t *testing.T) {
	env := NewEnv(t.TempDir(), t.TempDir(), 10)
	run(t, Bash(env), map[string]any{"command": "sleep 60", "background": true})
	done := make(chan struct{})
	go func() { env.KillJobs(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = killGroup(env.jobs["job1"].cmd)
		t.Fatal("KillJobs never came back")
	}
	select {
	case <-env.jobs["job1"].done:
	case <-time.After(3 * time.Second):
		t.Fatal("the job still runs")
	}
}
