// Package geofile downloads and validates Xray routing data files.
package geofile

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/dalugm/veer/download"
)

const (
	minGeoFileSize = 1024
	maxGeoFileSize = 256 << 20
)

var httpClient = &http.Client{
	Timeout: 10 * time.Minute,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

func updateGeoFilesWithMetadata(
	ctx context.Context,
	urls []string,
	savePath, source string,
	release releaseInfo,
	report func(download.Progress),
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	destination := savePath
	if destination == "" {
		destination = "."
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	stageDir, err := os.MkdirTemp(destination, ".geofile-stage-*")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stageDir)
		}
	}()
	if err := os.Chmod(stageDir, 0o700); err != nil {
		return fmt.Errorf("secure staging directory: %w", err)
	}

	filenames, downloadErrors := downloadAll(ctx, urls, stageDir, report)
	if len(downloadErrors) > 0 {
		return errors.Join(downloadErrors...)
	}
	if err := stageMetadata(ctx, stageDir, filenames, source, release); err != nil {
		return fmt.Errorf("save geo metadata: %w", err)
	}
	filenames = append(filenames, metadataName)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := publishStagedFiles(stageDir, destination, filenames); err != nil {
		backups, readErr := os.ReadDir(filepath.Join(stageDir, ".backup"))
		if len(backups) > 0 || (readErr != nil && !errors.Is(readErr, os.ErrNotExist)) {
			keepStage = true
			return fmt.Errorf(
				"geo publication failed; recovery files kept in %s: %w",
				stageDir,
				err,
			)
		}
		return err
	}
	return nil
}

// Update downloads and atomically publishes geoip.dat and geosite.dat.
// report optionally receives per-file download progress and must be safe for
// concurrent calls from the two download workers.
func Update(
	ctx context.Context,
	ruleset, mirror, savePath string,
	report func(download.Progress),
) error {
	repo, ip, site := "XTLS/Xray-rules-dat", "geoip/geoip-lite.dat", "geosite/geosite.dat"
	switch ruleset {
	case "xray":
	case "loyalsoldier":
		repo, ip, site = "Loyalsoldier/v2ray-rules-dat", "geoip.dat", "geosite.dat"
	default:
		return fmt.Errorf("unknown Geo ruleset %q", ruleset)
	}
	var base string
	switch mirror {
	case "github":
		base = "https://github.com/" + repo + "/releases/latest/download/"
		ip, site = filepath.Base(ip), filepath.Base(site)
	case "cdn", "fastly":
		host := "cdn.jsdelivr.net"
		if mirror == "fastly" {
			host = "fastly.jsdelivr.net"
		}
		base = "https://" + host + "/gh/" + repo + "@release/"
	default:
		return fmt.Errorf("unknown Geo mirror %q", mirror)
	}
	release := latestRelease(ctx, repo)
	if err := updateGeoFilesWithMetadata(
		ctx,
		[]string{base + ip, base + site},
		savePath,
		ruleset+"/"+mirror,
		release,
		report,
	); err != nil {
		return fmt.Errorf("geo file update failed: %w", err)
	}
	return nil
}
