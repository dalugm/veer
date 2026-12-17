package session

import (
	"context"
	"errors"
	"net"
	"time"
)

func (c *Controller) awaitReady(
	ctx, parent context.Context,
	run *runState,
	endpoints []string,
) error {
	readyCtx, readyCancel := context.WithTimeout(ctx, 15*time.Second)
	defer readyCancel()
	startFailed := func(err error) error {
		run.cancel()
		<-run.done
		c.mu.Lock()
		defer c.mu.Unlock()
		// A caller may reconnect after Stop returns while this Start is still
		// unwinding. Never publish the old failure into the new session.
		if c.done != run.done {
			return err
		}
		err = errors.Join(err, c.cleanupErr)
		if parent.Err() == nil || c.cleanupErr != nil {
			c.snapshot.State = Failed
			c.snapshot.Error = err.Error()
		}
		return err
	}
	if err := run.network.readyTUN(readyCtx, c.Log); err != nil {
		return startFailed(err)
	}
	started := time.Now()
	for {
		select {
		case <-run.done:
			s := c.Snapshot()
			if s.Error != "" {
				return errors.New(s.Error)
			}
			return errors.New("xray exited during startup")
		default:
		}
		ready := len(endpoints) > 0
		for _, address := range endpoints {
			conn, e := (&net.Dialer{Timeout: 150 * time.Millisecond}).DialContext(
				readyCtx,
				"tcp",
				address,
			)
			if e != nil {
				ready = false
				break
			}
			_ = conn.Close()
		}
		if ready || (len(endpoints) == 0 && time.Since(started) >= 400*time.Millisecond) {
			if err := run.network.applyProxy(readyCtx, c.Log); err != nil {
				return startFailed(err)
			}
			c.mu.Lock()
			if c.done == run.done && c.snapshot.State == Starting {
				c.snapshot.State = Running
				c.snapshot.Ready = ready
				c.mu.Unlock()
				if ready {
					c.Log("Local proxy listener is ready")
				} else {
					c.Log("Process running; this config has no probeable local proxy listener")
				}
				return nil
			}
			c.mu.Unlock()
		}
		select {
		case <-run.done:
			continue
		case <-readyCtx.Done():
			err := readyCtx.Err()
			if errors.Is(err, context.DeadlineExceeded) {
				err = errors.New("local proxy listener did not become ready within 15 seconds")
			}
			return startFailed(err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}
