package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dalugm/veer/engine"
)

// runState belongs to one launch. A failed rollback keeps its resources
// reachable through Controller.cleanup until Stop can retry successfully.
type runState struct {
	cancel  context.CancelFunc
	done    chan struct{}
	network networkState
	remove  func() error
}

func (r *runState) restore(ctx context.Context) error {
	err := r.network.restore(ctx)
	if err != nil {
		err = errors.Join(errCleanup, err)
	}
	if r.remove != nil {
		if e := r.remove(); e != nil {
			return errors.Join(
				err,
				errCleanup,
				errors.New("remove temporary Xray configuration"),
				e,
			)
		}
	}
	return err
}

func (r *runState) cleanup() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return r.restore(ctx)
}

func (c *Controller) beginRun(run *runState) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil || c.recovering != nil {
		return errors.New("stop the current session before connecting")
	}
	if c.cleanupErr != nil {
		return fmt.Errorf("restore the previous session before connecting: %w", c.cleanupErr)
	}
	c.cancel, c.done, c.cleanup = run.cancel, run.done, run.restore
	c.snapshot = Snapshot{State: Validating, LogArchive: c.snapshot.LogArchive}
	return nil
}

// Start validates and starts the core, waiting for startup or cancellation.
func (c *Controller) Start(parent context.Context, o engine.Options) error {
	ctx, cancel := context.WithCancel(parent)
	run := &runState{cancel: cancel, done: make(chan struct{})}
	if err := c.beginRun(run); err != nil {
		cancel()
		return err
	}
	plan, err := c.prepareRun(ctx, run, o)
	if err == nil {
		err = c.launch(ctx, run, plan)
	}
	if err != nil {
		err = errors.Join(err, run.cleanup())
		c.finish(ctx, err, run.done)
		cancel()
		return err
	}
	return c.awaitReady(ctx, parent, run, plan.Info.Endpoints)
}

func (c *Controller) prepareRun(
	ctx context.Context,
	run *runState,
	o engine.Options,
) (engine.Plan, error) {
	if c.archive != nil {
		if err := c.archive.Truncate(0); err != nil {
			return engine.Plan{}, fmt.Errorf("reset session log archive: %w", err)
		}
		if _, err := c.archive.Seek(0, 0); err != nil {
			return engine.Plan{}, fmt.Errorf("reset session log archive: %w", err)
		}
	}
	plan, remove, err := c.adapter.PrepareRuntime(o)
	run.remove = remove
	if err != nil {
		return engine.Plan{}, err
	}
	if plan.StatsAddress == "" {
		c.mu.Lock()
		c.snapshot.TrafficError = "Traffic statistics unavailable for this API configuration"
		c.mu.Unlock()
	}
	if err := c.validatePlan(ctx, plan); err != nil {
		return engine.Plan{}, err
	}
	if err = ctx.Err(); err != nil {
		return engine.Plan{}, err
	}
	c.rotateLogFiles(ctx, plan.Info.LogFiles)
	if err := c.prepareNetwork(ctx, plan.Info, o, &run.network); err != nil {
		return engine.Plan{}, err
	}
	if err = ctx.Err(); err != nil {
		return engine.Plan{}, err
	}
	return plan, nil
}
