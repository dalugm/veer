// Package engine translates engine-specific configuration into process plans.
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Options specifies the executable, native configuration and optional network settings.
type Options struct {
	Binary, Config, GeoDir string
	DNS                    []string
	NetworkService         string
}

// Info describes the privileges and local listeners requested by a configuration.
type Info struct {
	TUN           bool
	TUNName       string
	TUNSystemDNS  bool
	TUNIPv4       bool
	TUNIPv6       bool
	LuaDNS        bool
	LuaRouting    bool
	Endpoints     []string
	ProxyEndpoint string
	ProxyProtocol string
	LogFiles      []LogFile
}

// Plan contains the commands and environment needed to validate and start a core.
type Plan struct {
	StatsAddress         string
	Binary               string
	Args, CheckArgs, Env []string
	Dir                  string
	Info                 Info
}

// Xray prepares sessions backed by an external Xray executable.
type Xray struct{}

// Prepare validates options and builds the native Xray command plan.
func (Xray) Prepare(o Options) (Plan, error) {
	data, err := readConfig(o.Config)
	if err != nil {
		return Plan{}, err
	}
	return preparePlan(o, data)
}

func preparePlan(o Options, data []byte) (Plan, error) {
	info, err := inspectConfig(o.Config, data)
	if err != nil {
		return Plan{}, err
	}
	path, err := exec.LookPath(o.Binary)
	if err != nil {
		return Plan{}, fmt.Errorf("find Xray: %w", err)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return Plan{}, err
	}
	config, err := filepath.Abs(o.Config)
	if err != nil {
		return Plan{}, err
	}
	assets := o.GeoDir
	if assets == "" {
		assets = filepath.Dir(config)
	}
	assets, err = filepath.Abs(assets)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Binary:    path,
		Args:      []string{"run", "-c", config},
		CheckArgs: []string{"run", "-test", "-c", config},
		Env:       []string{"XRAY_LOCATION_ASSET=" + assets},
		Dir:       filepath.Dir(config),
		Info:      info,
	}, nil
}

func readConfig(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 8<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, errors.New("config exceeds 8 MiB")
	}
	return data, nil
}

// Inspect reads a native Xray JSON file and identifies its inbound requirements.
func Inspect(path string) (Info, error) {
	data, err := readConfig(path)
	if err != nil {
		return Info{}, err
	}
	return inspectConfig(path, data)
}

func inspectConfig(path string, data []byte) (Info, error) {
	var doc struct {
		DNS struct {
			Script string `json:"script"`
		} `json:"dns"`
		Routing struct {
			Script string `json:"script"`
		} `json:"routing"`
		Log struct {
			Access string `json:"access"`
			Error  string `json:"error"`
		} `json:"log"`
		Inbounds []struct {
			Protocol string `json:"protocol"`
			Settings struct {
				Auth                   string   `json:"auth"`
				Name                   string   `json:"name"`
				AutoSystemDnsToGateway bool     `json:"autoSystemDnsToGateway"`
				Routes                 []string `json:"autoSystemRoutingTable"`
			} `json:"settings"`
			Listen string          `json:"listen"`
			Port   json.RawMessage `json:"port"`
		} `json:"inbounds"`
		Outbounds []struct {
			Protocol string `json:"protocol"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Info{}, fmt.Errorf("invalid Xray JSON: %w", err)
	}
	if len(doc.Inbounds) == 0 || len(doc.Outbounds) == 0 {
		return Info{}, errors.New("Xray config needs inbounds and outbounds")
	}
	info := Info{LuaDNS: doc.DNS.Script != "", LuaRouting: doc.Routing.Script != ""}
	configPath, err := filepath.Abs(path)
	if err != nil {
		return Info{}, err
	}
	info.LogFiles = logFiles(filepath.Dir(configPath), doc.Log.Access, doc.Log.Error)
	proxyMixed := false
	for _, in := range doc.Inbounds {
		if in.Protocol == "tun" {
			info.TUN = true
			info.TUNName = in.Settings.Name
			info.TUNSystemDNS = info.TUNSystemDNS || in.Settings.AutoSystemDnsToGateway
			for _, route := range in.Settings.Routes {
				if prefix, err := netip.ParsePrefix(route); err == nil {
					info.TUNIPv4 = info.TUNIPv4 || prefix.Addr().Is4()
					info.TUNIPv6 = info.TUNIPv6 || prefix.Addr().Is6()
				}
			}
			continue
		}
		if in.Protocol != "socks" && in.Protocol != "http" && in.Protocol != "mixed" {
			continue
		}
		var port int
		if err := json.Unmarshal(in.Port, &port); err != nil {
			var s string
			if json.Unmarshal(in.Port, &s) == nil {
				port, _ = strconv.Atoi(s)
			}
		}
		if port < 1 || port > 65535 {
			continue
		}
		host := in.Listen
		if host == "" || host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		if host == "::" {
			host = "::1"
		}
		if strings.HasPrefix(host, "/") {
			continue
		}
		if info.ProxyProtocol == "" || in.Protocol == "mixed" {
			info.ProxyProtocol = in.Protocol
		} else if info.ProxyProtocol != in.Protocol && info.ProxyProtocol != "mixed" {
			info.ProxyProtocol = "proxy"
		}
		info.Endpoints = append(info.Endpoints, net.JoinHostPort(host, strconv.Itoa(port)))
		// System proxy configuration carries no credentials. Authenticated
		// listeners still participate in readiness probes, but are not selected.
		if (in.Protocol == "socks" || in.Protocol == "mixed") && isLocalHost(host) &&
			(in.Settings.Auth == "" || in.Settings.Auth == "noauth") {
			endpoint := net.JoinHostPort(host, strconv.Itoa(port))
			if in.Protocol == "mixed" {
				if !proxyMixed {
					info.ProxyEndpoint = endpoint
					proxyMixed = true
				}
			} else if info.ProxyEndpoint == "" {
				info.ProxyEndpoint = endpoint
			}
		}
	}
	return info, nil
}

func isLocalHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
