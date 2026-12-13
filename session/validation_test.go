package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dalugm/veer/engine"
)

func TestPreflightUsesNativeTestAndRemovesRuntimeConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixture")
	}
	dir := t.TempDir()
	o := engine.Options{
		Binary: filepath.Join(dir, "xray"),
		Config: filepath.Join(dir, "config.json"),
		GeoDir: dir,
	}
	if err := os.WriteFile(
		o.Config,
		[]byte(
			`{"inbounds":[{"protocol":"mixed","port":10808}],"outbounds":[{"protocol":"freedom"}]}`,
		),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := Preflight(t.Context(), o); err == nil {
		t.Fatal("missing executable passed")
	}
	script := `#!/bin/sh
test "$1 $2 $3" = "run -test -c" && test -f "$4" && test "$XRAY_LOCATION_ASSET" = "$EXPECTED_GEO" || exit 2
printf '%s' "$4" > validated
echo 'private config output'
exit "$RESULT"
`
	t.Setenv("EXPECTED_GEO", dir)
	if err := os.WriteFile(o.Binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"0", "1"} {
		t.Setenv("RESULT", code)
		info, err := Preflight(t.Context(), o)
		if (err != nil) != (code == "1") ||
			(err != nil && strings.Contains(err.Error(), "private")) {
			t.Fatalf("unexpected validation result: %v", err)
		}
		if code == "0" && info.ProxyEndpoint != "127.0.0.1:10808" {
			t.Fatal("preflight lost listener information")
		}
		path, err := os.ReadFile(filepath.Join(dir, "validated"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(string(path)); !os.IsNotExist(err) {
			t.Fatal("private runtime config remained after validation")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Preflight(ctx, o); !errors.Is(err, context.Canceled) {
		t.Fatal("preflight lost cancellation")
	}
}

func TestFeatureCheckPrecedesNativeValidation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixture")
	}
	for _, tt := range []struct {
		version string
		bad     bool
	}{
		{"26.9.30", true}, {"26.10.10", false},
	} {
		t.Run(tt.version, func(t *testing.T) {
			dir := t.TempDir()
			binary := filepath.Join(dir, "xray")
			marker := filepath.Join(dir, "validated")
			t.Setenv("VEER_VALIDATION_MARKER", marker)
			script := "#!/bin/sh\nif [ \"$1\" = version ]; then\n echo 'Xray " + tt.version + "'\n exit 0\nfi\n: > \"$VEER_VALIDATION_MARKER\"\n"
			if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			c := New(fakeEngine{})
			plan := engine.Plan{
				Binary:    binary,
				CheckArgs: []string{"run", "-test"},
				Dir:       dir,
				Info:      engine.Info{LuaDNS: true},
			}
			if err := c.validatePlan(t.Context(), plan); (err != nil) != tt.bad {
				t.Fatalf("validation: %v", err)
			}
			_, err := os.Stat(marker)
			if tt.bad && !os.IsNotExist(err) {
				t.Fatal("unsupported Lua reached native validation")
			}
			if !tt.bad && err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if err := c.validatePlan(ctx, plan); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation lost: %v", err)
			}
		})
	}
}
