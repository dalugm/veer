package engine

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
)

//go:embed client.json
var clientBase []byte

type clientRule struct {
	Type        string   `json:"type"`
	InboundTag  []string `json:"inboundTag,omitempty"`
	OutboundTag string   `json:"outboundTag"`
	Domain      []string `json:"domain,omitempty"`
	IP          []string `json:"ip,omitempty"`
	Port        string   `json:"port,omitempty"`
	Network     string   `json:"network,omitempty"`
}

type clientDNS struct {
	Address      string   `json:"address"`
	Domains      []string `json:"domains,omitempty"`
	ExpectedIPs  []string `json:"expectedIPs,omitempty"`
	Tag          string   `json:"tag"`
	SkipFallback bool     `json:"skipFallback,omitempty"`
	FinalQuery   bool     `json:"finalQuery,omitempty"`
}

const (
	clientDirectDNS = "https://223.5.5.5/dns-query"
	clientRemoteDNS = "https://cloudflare-dns.com/dns-query"
)

// DefaultProfile combines a VLESS node with Veer's Mixed or TUN defaults.
// Routing follows v2rayN's bypass-China preset, with DNS derived from the same
// ordered domain rules. Reference: 2dust/v2rayN@57f17d5939e88c8e643ab49b90869d637765e75a,
// ServiceLib/Sample/custom_routing_white and Services/CoreConfig/V2ray/V2rayDnsService.cs.
// The preset uses IPv4 DNS and node dialing; TUN captures both address families.
func DefaultProfile(node []byte, mode string) ([]byte, error) {
	if mode != "mixed" && mode != "tun" {
		return nil, errors.New("choose Mixed or TUN")
	}
	doc, err := profileDocument(clientBase, node, "proxy")
	if err != nil {
		return nil, err
	}
	var routing struct {
		DomainStrategy string       `json:"domainStrategy"`
		Rules          []clientRule `json:"rules"`
	}
	if err := json.Unmarshal(doc["routing"], &routing); err != nil {
		return nil, err
	}
	if mode == "mixed" {
		var inbounds []rawObject
		if err := json.Unmarshal(doc["inbounds"], &inbounds); err != nil {
			return nil, err
		}
		inbounds = slices.DeleteFunc(inbounds, func(in rawObject) bool {
			return string(in["tag"]) == `"tun"`
		})
		routing.Rules = slices.DeleteFunc(routing.Rules, func(rule clientRule) bool {
			return slices.Contains(rule.InboundTag, "tun")
		})
		doc["inbounds"], _ = json.Marshal(inbounds)
		doc["routing"], _ = json.Marshal(routing)
	}
	dns, err := object(doc["dns"])
	if err != nil {
		return nil, err
	}
	servers, err := defaultDNSServers(node, routing.Rules)
	if err != nil {
		return nil, err
	}
	dns["servers"], _ = json.Marshal(servers)
	doc["dns"], _ = json.Marshal(dns)
	return encodeProfile(doc)
}

func defaultDNSServers(node []byte, rules []clientRule) ([]clientDNS, error) {
	var out struct {
		Settings struct {
			Vnext []struct{ Address string } `json:"vnext"`
		} `json:"settings"`
	}
	if json.Unmarshal(node, &out) != nil || len(out.Settings.Vnext) != 1 ||
		out.Settings.Vnext[0].Address == "" {
		return nil, errors.New("subscription node needs one server address")
	}
	var servers []clientDNS
	address := out.Settings.Vnext[0].Address
	if _, err := netip.ParseAddr(address); err != nil {
		// Resolve the proxy itself before any DNS query can depend on that proxy.
		// A foreign node IP must not be filtered by the China DNS expectations.
		servers = append(servers, clientDNS{
			Address: clientDirectDNS, Domains: []string{"full:" + address},
			Tag: "dns-direct", SkipFallback: true, FinalQuery: true,
		})
	}
	for _, rule := range rules {
		if len(rule.Domain) == 0 {
			continue
		}
		server := clientDNS{
			Address:      clientRemoteDNS,
			Domains:      rule.Domain,
			Tag:          "dns-proxy",
			SkipFallback: true,
		}
		if rule.OutboundTag == "direct" {
			server.Address, server.Tag = clientDirectDNS, "dns-direct"
			for _, domain := range rule.Domain {
				if domain == "geosite:cn" {
					server.ExpectedIPs = []string{"geoip:cn"}
				}
			}
		}
		servers = append(servers, server)
	}
	servers = append(servers, clientDNS{Address: clientRemoteDNS, Tag: "dns-proxy"})
	return servers, nil
}
