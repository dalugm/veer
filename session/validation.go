package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/dalugm/veer/engine"
)

// Preflight checks a replacement core and its runtime configuration before the
// current session is stopped. It never applies network settings or opens logs.
// Start still validates the actual launch plan after shutdown and elevation.
func Preflight(ctx context.Context, options engine.Options) (engine.Info, error) {
	if err := ctx.Err(); err != nil {
		return engine.Info{}, err
	}
	core := engine.Xray{}
	plan, err := core.Prepare(options)
	if err != nil {
		return engine.Info{}, err
	}
	plan, cleanup, err := core.PrepareRuntime(plan)
	if err != nil {
		return engine.Info{}, err
	}
	err = validatePlan(ctx, plan, nil)
	return plan.Info, errors.Join(err, cleanup())
}

func (c *Controller) validatePlan(ctx context.Context, plan engine.Plan) error {
	output := &logWriter{controller: c}
	defer output.Flush()
	return validatePlan(ctx, plan, output)
}

func validatePlan(ctx context.Context, plan engine.Plan, output io.Writer) error {
	if required, _ := plan.Info.RequiredVersion(runtime.GOOS); required != "" {
		version, err := engine.Version(ctx, plan.Binary)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("verify required Xray version %s: %w", required, err)
		}
		if err := plan.Info.CheckVersion(version, runtime.GOOS); err != nil {
			return err
		}
	}
	checkCtx, checkCancel := context.WithTimeout(ctx, 15*time.Second)
	defer checkCancel()
	check := exec.CommandContext(checkCtx, plan.Binary, plan.CheckArgs...)
	check.Dir = plan.Dir
	check.Env = append(os.Environ(), plan.Env...)
	configureProcess(check)
	check.Stdout, check.Stderr = output, output
	err := check.Run()
	if checkCtx.Err() != nil {
		return checkCtx.Err()
	}
	if err != nil {
		if output == nil {
			return fmt.Errorf("xray configuration validation failed: %w", err)
		}
		return fmt.Errorf("xray configuration validation failed: %w (see Logs)", err)
	}
	return nil
}
