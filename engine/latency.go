package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"time"
)

type serverAddress struct {
	Address string `json:"address"`
	Port    uint16 `json:"port"`
}

// VLESSLatency measures DNS lookup and TCP connect time over the current
// network route. It sends no VLESS credentials or application traffic.
func VLESSLatency(ctx context.Context, path string) (time.Duration, error) {
	data, err := readConfig(path)
	if err != nil {
		return 0, errors.New("cannot read profile")
	}
	target, err := vlessTarget(data)
	if err != nil {
		return 0, err
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", target)
	elapsed := time.Since(start)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return 0, errors.New("TCP timed out")
		}
		return 0, errors.New("TCP connection failed")
	}
	_ = conn.Close()
	return elapsed, nil
}

func vlessTarget(data []byte) (string, error) {
	var doc struct {
		Outbounds []struct {
			Protocol       string
			Settings       json.RawMessage
			StreamSettings struct{ Network string }
		}
	}
	invalid := errors.New("TCP test needs one VLESS server")
	if json.Unmarshal(data, &doc) != nil {
		return "", invalid
	}
	var target string
	for _, out := range doc.Outbounds {
		if out.Protocol != "vless" {
			continue
		}
		if target != "" {
			return "", invalid
		}
		switch out.StreamSettings.Network {
		case "", "tcp", "raw", "ws", "grpc", "httpupgrade":
		default:
			return "", errors.New("TCP test unsupported for this transport")
		}
		var settings struct {
			serverAddress
			Vnext []serverAddress
		}
		if json.Unmarshal(out.Settings, &settings) != nil {
			return "", invalid
		}
		server := settings.serverAddress
		if settings.Vnext != nil {
			if len(settings.Vnext) != 1 || server.Address != "" {
				return "", invalid
			}
			server = settings.Vnext[0]
		}
		if server.Address == "" || server.Port == 0 {
			return "", invalid
		}
		target = net.JoinHostPort(server.Address, strconv.Itoa(int(server.Port)))
	}
	if target == "" {
		return "", invalid
	}
	return target, nil
}
