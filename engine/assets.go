package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
)

// GeoAssetDirectories locates existing Xray assets in lookup order.
func GeoAssetDirectories(binary string) []string {
	var dirs []string
	if dir := os.Getenv("XRAY_LOCATION_ASSET"); dir != "" {
		dirs = append(dirs, dir)
	}
	if path, err := exec.LookPath(binary); err == nil {
		if path, err = filepath.Abs(path); err == nil {
			dirs = append(dirs, filepath.Dir(path))
			if resolved, err := filepath.EvalSymlinks(path); err == nil {
				dirs = append(dirs, filepath.Dir(resolved))
			}
		}
	}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/usr/local/share/xray", "/usr/share/xray")
	}
	return slices.Compact(dirs)
}

// GeoDirectory selects one directory for loading, inspection and updates.
// Honor explicit asset locations even before their files are installed.
func GeoDirectory(binary, legacy string) string {
	if dir := os.Getenv("XRAY_LOCATION_ASSET"); dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
	}
	if dir := installedGeoDirectory(append(GeoAssetDirectories(binary), legacy)); dir != "" {
		return dir
	}
	if path, err := exec.LookPath(binary); err == nil {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			if abs, err := filepath.Abs(resolved); err == nil {
				return filepath.Dir(abs)
			}
		}
	}
	return legacy
}

// Prefer a complete installation. If none exists, update the first partial
// installation in place so the next download can complete the pair.
func installedGeoDirectory(dirs []string) string {
	var partial string
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		found := 0
		for _, name := range []string{"geoip.dat", "geosite.dat"} {
			if info, err := os.Stat(
				filepath.Join(dir, name),
			); err == nil && info.Mode().IsRegular() &&
				info.Size() > 0 {
				found++
			}
		}
		if found == 2 {
			return dir
		}
		if found == 1 && partial == "" {
			partial = dir
		}
	}
	return partial
}
