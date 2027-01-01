package adapters

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/url"
	"time"

	observer "github.com/cilium/cilium/api/v1/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type HubbleFlowAdapter struct {
	dialer   *net.Dialer
	timeout  time.Duration
	maxBytes int
}

func NewHubbleFlowAdapter(dialer *net.Dialer, opts VendorOptions) *HubbleFlowAdapter {
	return &HubbleFlowAdapter{dialer: dialer, timeout: opts.Timeout, maxBytes: int(opts.MaxBytes)}
}

func (a *HubbleFlowAdapter) Flows(ctx context.Context, endpoint contracts.SourceEndpoint, limit int) ([]contracts.NetworkFlow, error) {
	if resilience.IsIntegrationDisabled(integrationPrefix+contracts.SourceHubble, "") {
		return nil, sharedErrors.NewDownstreamUnavailableError(contracts.MsgFlowsDisabled)
	}
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	var flows []contracts.NetworkFlow
	err := measured(integrationPrefix+contracts.SourceHubble, "get_flows", func() (err error) {
		flows, err = a.read(ctx, endpoint, limit)
		return err
	})
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError(contracts.MsgFlowsUnreadable)
	}
	return flows, nil
}

func (a *HubbleFlowAdapter) connect(endpoint contracts.SourceEndpoint) (*grpc.ClientConn, error) {
	address, err := url.Parse(endpoint.BaseURL)
	if err != nil {
		return nil, err
	}
	transport := insecure.NewCredentials()
	if address.Scheme == "https" {
		transport = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}
	return grpc.NewClient("passthrough:///"+address.Host,
		grpc.WithTransportCredentials(transport),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(a.maxBytes)),
		grpc.WithContextDialer(func(ctx context.Context, target string) (net.Conn, error) {
			return a.dialer.DialContext(ctx, "tcp", target)
		}))
}

func (a *HubbleFlowAdapter) read(ctx context.Context, endpoint contracts.SourceEndpoint, limit int) ([]contracts.NetworkFlow, error) {
	conn, err := a.connect(endpoint)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if endpoint.Token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+endpoint.Token)
	}
	stream, err := observer.NewObserverClient(conn).GetFlows(ctx, &observer.GetFlowsRequest{Number: uint64(limit)})
	if err != nil {
		return nil, err
	}
	return collectFlows(stream, limit)
}

func collectFlows(stream grpc.ServerStreamingClient[observer.GetFlowsResponse], limit int) ([]contracts.NetworkFlow, error) {
	flows := []contracts.NetworkFlow{}
	for len(flows) < limit {
		response, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		flow := response.GetFlow()
		if flow == nil {
			continue
		}
		raw, err := protojson.Marshal(flow)
		if err != nil {
			return nil, err
		}
		flows = append(flows, contracts.NetworkFlow{Key: flow.GetTime().AsTime().Format(time.RFC3339Nano) + flow.GetUuid(), Value: raw})
	}
	return flows, nil
}
