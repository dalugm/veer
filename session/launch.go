package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/dalugm/veer/engine"
)

// launch transfers ownership of cleanup to the sole process waiter on success.
func (c *Controller) launch(ctx context.Context, run *runState, plan engine.Plan) error {
	cmd := exec.Command(plan.Binary, plan.Args...)
	cmd.Dir = plan.Dir
	cmd.Env = append(os.Environ(), plan.Env...)
	configureProcess(cmd)
	output := &logWriter{controller: c}
	cmd.Stdout = output
	cmd.Stderr = output
	logFiles := c.prepareLogFiles(ctx, plan.Info.LogFiles)
	if err := ctx.Err(); err != nil {
		closeLogFiles(logFiles)
		return err
	}
	if err := cmd.Start(); err != nil {
		closeLogFiles(logFiles)
		return fmt.Errorf("start Xray: %w", err)
	}
	c.mu.Lock()
	c.snapshot.State = Starting
	c.snapshot.PID = cmd.Process.Pid
	c.snapshot.Since = time.Now()
	c.snapshot.Endpoints = append([]string(nil), plan.Info.Endpoints...)
	c.mu.Unlock()
	c.Log(fmt.Sprintf("Xray started · PID %d", cmd.Process.Pid))
	samplesDone := make(chan struct{})
	go func() { defer close(samplesDone); c.pollTraffic(ctx, plan) }()
	logsDone := make(chan struct{})
	// Keep following through the child's shutdown, including its final writes.
	logCtx, stopLogs := context.WithCancel(context.WithoutCancel(ctx))
	go func() { defer close(logsDone); followLogFiles(logCtx, logFiles) }()
	go func() {
		err := cmd.Wait()
		stopLogs()
		// Cancel polling/readiness before cleanup. The Wait result still determines
		// whether an unsolicited engine exit is a failure.
		unexpected := ctx.Err() == nil
		run.cancel()
		<-samplesDone
		<-logsDone
		output.Flush()
		err = errors.Join(err, run.cleanup())
		finishCtx := ctx
		if unexpected {
			finishCtx = context.Background()
		}
		c.finish(finishCtx, err, run.done)
	}()
	go stopOnCancel(ctx, cmd, run.done)
	return nil
}

func stopOnCancel(ctx context.Context, cmd *exec.Cmd, done <-chan struct{}) {
	select {
	case <-ctx.Done():
		_ = interrupt(cmd)
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			_ = cmd.Process.Kill()
		}
	case <-done:
	}
}
