package service

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"vibe-ddd-golang/internal/application/provisioning/dto"
	"vibe-ddd-golang/internal/pkg/helper/convert"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// applyMethod is the one method a Provider-hosted gRPC surface answers. The
// request and response travel as JSON over gRPC: the feature's wire contract is
// small enough that a generated stub would add a build step, and the Provider
// surface itself is provisional until T-014 fixes the device matrix.
const applyMethod = "/wifi.provisioning.v1.CredentialService/Apply"

// dispatchTimeout bounds one synchronous attempt, so an unreachable Provider
// becomes the retryable OutcomeUnavailable instead of a stuck checkout.
const dispatchTimeout = 10 * time.Second

// GRPCAdapter delivers a credential to a Provider-hosted gRPC service. The
// certificate is pinned to the fingerprint the Admin recorded at approval, so a
// certificate authority is not needed and cannot be substituted.
type GRPCAdapter struct {
	dial func(ctx context.Context, endpoint string, fingerprint *string) (*grpc.ClientConn, error)
}

// NewGRPCAdapter builds the production adapter.
func NewGRPCAdapter() *GRPCAdapter { return &GRPCAdapter{dial: dialPinnedTLS} }

// Dispatch performs one synchronous call. Bars map the Provider's answer:
// `applied` and `rejected` are definitive; anything else — including every
// transport failure — leaves the Order awaiting and schedules a retry.
func (a *GRPCAdapter) Dispatch(
	ctx context.Context, input *DispatchInput,
) (*DispatchResult, error) {
	conn, err := a.dial(ctx, input.Endpoint, input.Fingerprint)
	if err != nil {
		return unavailable(err.Error()), nil
	}
	defer func() { _ = conn.Close() }()

	callCtx, cancel := context.WithTimeout(ctx, dispatchTimeout)
	defer cancel()

	answer := &dispatchAnswer{}
	err = conn.Invoke(callCtx, applyMethod, &dispatchMessage{
		OrderID:    input.OrderID,
		Username:   input.Username,
		Password:   input.Password,
		ProfileRef: input.ProfileRef,
		BoundMAC:   input.BoundMAC,
	}, answer, grpc.ForceCodec(jsonCodec{}))
	if err != nil {
		return unavailable(err.Error()), nil
	}

	switch answer.Result {
	case dto.ResultApplied:
		return &DispatchResult{Kind: OutcomeApplied}, nil
	case dto.ResultRejected:
		return &DispatchResult{Kind: OutcomeRejected, Reason: answer.Reason}, nil
	default:
		// An answer outside the closed vocabulary is not a definitive rejection, so
		// it can never refund: silence is retried (AC-ORDER-011).
		return unavailable("provider answer is not recognized"), nil
	}
}

func unavailable(reason string) *DispatchResult {
	return &DispatchResult{
		Kind:   OutcomeUnavailable,
		Reason: convert.TruncateRunes(reason, maxLastErrorLength),
	}
}

// dispatchMessage is the request a Provider's endpoint receives. The password is
// in the body and nowhere else.
type dispatchMessage struct {
	OrderID    uint   `json:"order_id"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	ProfileRef string `json:"profile_ref"`
	BoundMAC   string `json:"bound_mac"`
}

// dispatchAnswer is the Provider's definitive answer.
type dispatchAnswer struct {
	Result string `json:"result"`
	Reason string `json:"reason"`
}

// jsonCodec carries the two message types above without generated stubs. JSON
// over gRPC is explicit here; the adapter owns both ends of the vocabulary.
type jsonCodec struct{}

func (jsonCodec) Marshal(value any) ([]byte, error) { return json.Marshal(value) }

func (jsonCodec) Unmarshal(data []byte, value any) error { return json.Unmarshal(data, value) }

func (jsonCodec) Name() string { return "json" }

// dialPinnedTLS connects to the Provider endpoint and accepts its certificate
// only when its SHA-256 digest matches the approved fingerprint. InsecureSkipVerify
// is deliberate: pinning replaces CA validation, and the VerifyPeerCertificate
// callback is what decides, not the host name.
func dialPinnedTLS(
	_ context.Context, endpoint string, fingerprint *string,
) (*grpc.ClientConn, error) {
	target, serverName, err := endpointTarget(endpoint)
	if err != nil {
		return nil, err
	}
	want, err := normalizedFingerprint(fingerprint)
	if err != nil {
		return nil, err
	}

	config := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: serverName,
		// Pinning below replaces CA validation; the callback never accepts a
		// certificate it was not configured with.
		InsecureSkipVerify: true, //nolint:gosec // pinned by fingerprint
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("provider presented no certificate")
			}
			sum := sha256.Sum256(rawCerts[0])
			if hex.EncodeToString(sum[:]) != want {
				return errors.New("provider certificate does not match the approved fingerprint")
			}
			return nil
		},
	}

	return grpc.NewClient(target, grpc.WithTransportCredentials(credentials.NewTLS(config)))
}

// endpointTarget turns the stored https endpoint into a gRPC dial target and the
// host name the TLS handshake presents.
func endpointTarget(endpoint string) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Hostname() == "" {
		return "", "", errors.New("provider endpoint is not a valid URL")
	}
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	return parsed.Hostname() + ":" + port, parsed.Hostname(), nil
}

func normalizedFingerprint(fingerprint *string) (string, error) {
	if fingerprint == nil {
		return "", errors.New("provider has no approved certificate fingerprint")
	}
	value := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(*fingerprint), ":", ""))
	if value == "" {
		return "", errors.New("provider has no approved certificate fingerprint")
	}
	return value, nil
}
