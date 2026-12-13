package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestGeoDirectoryPrefersCompleteInstallation(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	write := func(dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dirs := []string{first, second}
	write(first, "geoip.dat")
	write(second, "geosite.dat")
	if got := installedGeoDirectory(dirs); got != first {
		t.Fatalf("expected first partial installation, got %s", got)
	}
	write(second, "geoip.dat")
	if got := installedGeoDirectory(dirs); got != second {
		t.Fatalf("missed complete installation: %s", got)
	}
	t.Setenv("XRAY_LOCATION_ASSET", first)
	if got := GeoDirectory("", second); got != first {
		t.Fatalf("ignored explicit directory: %s", got)
	}
	write(first, "geosite.dat")
	if got := installedGeoDirectory(dirs); got != first {
		t.Fatalf("changed search order: %s", got)
	}
}

func TestGeoAssetDirectoriesFindsInstallation(t *testing.T) {
	dir := t.TempDir()
	name := "xray"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(dir, name)
	if err := os.WriteFile(binary, []byte("fixture"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("XRAY_LOCATION_ASSET", filepath.Join(dir, "assets"))
	dirs := GeoAssetDirectories(name)
	if len(dirs) == 0 || dirs[0] != filepath.Join(dir, "assets") || !slices.Contains(dirs, dir) {
		t.Fatalf("directories: %v", dirs)
	}
	if runtime.GOOS == "windows" {
		return
	}
	link := filepath.Join(t.TempDir(), "xray")
	if err := os.Symlink(binary, link); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirs := GeoAssetDirectories(
		link,
	); !slices.Contains(dirs, resolved) ||
		!slices.Contains(dirs, filepath.Dir(link)) {
		t.Fatalf("symlink assets missing: %v", dirs)
	}
}
