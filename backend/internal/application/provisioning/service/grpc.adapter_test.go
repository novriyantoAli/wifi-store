package service

import (
	"context"
	"errors"
	"net"
	"testing"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// TestGRPCAdapter_AnswersOverTheJSONWire proves the synchronous adapter against
// a real gRPC server: applied and rejected are definitive answers, and an answer
// outside the closed vocabulary is retried rather than treated as a rejection.
func TestGRPCAdapter_AnswersOverTheJSONWire(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.ForceServerCodec(jsonCodec{}))
	server.RegisterService(provisionerService(), nil)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	adapter := &GRPCAdapter{dial: func(
		context.Context, string, *string,
	) (*grpc.ClientConn, error) {
		return grpc.NewClient("passthrough:///bufnet",
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
				return listener.Dial()
			}),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
	}}

	cases := []struct {
		name   string
		input  DispatchInput
		want   OutcomeKind
		reason string
	}{
		{"applied", DispatchInput{Password: "accept"}, OutcomeApplied, ""},
		{"rejected", DispatchInput{Password: "reject"}, OutcomeRejected, "unknown profile"},
		{"unrecognised", DispatchInput{Password: "mystery"}, OutcomeUnavailable, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.input
			input.OrderID = 42
			input.ProviderID = 7
			input.Username = "hs_alpha"
			input.ProfileRef = "10mbps"
			input.BoundMAC = "aa:bb:cc:dd:ee:ff"
			input.AdapterKind = providerEntity.AdapterKindGRPC

			result, err := adapter.Dispatch(context.Background(), &input)
			require.NoError(t, err)
			assert.Equal(t, tc.want, result.Kind)
			if tc.reason != "" {
				assert.Equal(t, tc.reason, result.Reason)
			}
		})
	}
}

// stubAdapter is the Adapter port's identity double, so the selector test can
// tell which implementation it received.
type stubAdapter struct{}

func (*stubAdapter) Dispatch(
	context.Context, *DispatchInput,
) (*DispatchResult, error) {
	return &DispatchResult{Kind: OutcomeAwaiting}, nil
}

// provisionerService declares the Provider-side method without generated stubs:
// the adapter owns both ends of the JSON vocabulary.
func provisionerService() *grpc.ServiceDesc {
	return &grpc.ServiceDesc{
		ServiceName: "wifi.provisioning.v1.CredentialService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Apply",
			Handler: func(
				_ any, _ context.Context, decode func(any) error,
				_ grpc.UnaryServerInterceptor,
			) (any, error) {
				request := &dispatchMessage{}
				if err := decode(request); err != nil {
					return nil, err
				}
				switch request.Password {
				case "accept":
					return &dispatchAnswer{Result: "applied"}, nil
				case "reject":
					return &dispatchAnswer{Result: "rejected", Reason: "unknown profile"}, nil
				default:
					return &dispatchAnswer{Result: "maybe"}, nil
				}
			},
		}},
	}
}

// TestGRPCAdapter_TransportFailureIsUnavailable: a dial that cannot connect is
// the expected unavailable answer, not an error the retry schedule never sees.
func TestGRPCAdapter_TransportFailureIsUnavailable(t *testing.T) {
	adapter := &GRPCAdapter{dial: func(
		context.Context, string, *string,
	) (*grpc.ClientConn, error) {
		return nil, errors.New("dial failed")
	}}

	result, err := adapter.Dispatch(context.Background(), &DispatchInput{
		OrderID: 42, ProviderID: 7, AdapterKind: providerEntity.AdapterKindGRPC,
	})
	require.NoError(t, err)
	assert.Equal(t, OutcomeUnavailable, result.Kind)
	assert.NotEmpty(t, result.Reason)
}

// TestAdapterSet_RoutesByKind keeps the closed adapter vocabulary in one place:
// an unknown kind is a configuration defect, not a silent pull fallback.
func TestAdapterSet_RoutesByKind(t *testing.T) {
	grpcAdapter := &stubAdapter{}
	pullAdapter := &PullAdapter{}
	set := AdapterSet{GRPC: grpcAdapter, Pull: pullAdapter}

	got, err := set.For(providerEntity.AdapterKindGRPC)
	require.NoError(t, err)
	assert.Same(t, grpcAdapter, got)

	got, err = set.For(providerEntity.AdapterKindPull)
	require.NoError(t, err)
	assert.Same(t, pullAdapter, got)

	_, err = set.For(providerEntity.AdapterKind("carrier-pigeon"))
	require.ErrorIs(t, err, ErrAdapterKind)
}
