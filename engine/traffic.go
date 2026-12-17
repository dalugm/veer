package engine

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/dalugm/veer/engine/internal/stats"
)

// Traffic is a timestamped cumulative byte count across Xray outbounds.
type Traffic struct {
	Upload, Download uint64
	At               time.Time
}

const queryStatsPath = "/xray.app.stats.command.StatsService/QueryStats"

// TrafficClient owns the loopback HTTP/2 transport for one Xray session.
type TrafficClient struct {
	transport *http.Transport
	query     *connect.Client[stats.QueryStatsRequest, stats.QueryStatsResponse]
}

// NewTrafficClient creates a sampler for a numeric loopback address.
func NewTrafficClient(address string) (*TrafficClient, error) {
	if !loopbackStatsAddress(address) {
		return nil, errors.New("expected a loopback Xray statistics address")
	}
	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)
	transport := &http.Transport{Protocols: &protocols, DisableCompression: true}
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	query := connect.NewClient[stats.QueryStatsRequest, stats.QueryStatsResponse](
		client,
		"http://"+address+queryStatsPath,
		connect.WithGRPC(),
		connect.WithReadMaxBytes(1<<20),
	)
	return &TrafficClient{transport: transport, query: query}, nil
}

// Close releases the transport after sampling stops.
func (c *TrafficClient) Close() { c.transport.CloseIdleConnections() }

// Sample reads cumulative counters without resetting other API consumers' totals.
func (c *TrafficClient) Sample(ctx context.Context) (Traffic, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	response, err := c.query.CallUnary(
		ctx,
		connect.NewRequest(&stats.QueryStatsRequest{Pattern: "outbound>>>"}),
	)
	if err != nil {
		if ctx.Err() != nil {
			return Traffic{}, ctx.Err()
		}
		return Traffic{}, errors.New("Xray traffic statistics unavailable")
	}
	result := Traffic{At: time.Now()}
	for _, stat := range response.Msg.Stat {
		parts := strings.Split(stat.Name, ">>>")
		if len(parts) != 4 || parts[0] != "outbound" || parts[1] == "" || parts[2] != "traffic" {
			continue
		}
		var target *uint64
		switch parts[3] {
		case "uplink":
			target = &result.Upload
		case "downlink":
			target = &result.Download
		default:
			continue
		}
		if stat.Value < 0 || uint64(stat.Value) > math.MaxUint64-*target {
			return Traffic{}, errors.New("invalid Xray traffic counter")
		}
		*target += uint64(stat.Value)
	}
	return result, nil
}
