// Package service owns the provider marketplace's provisioning rules: one
// credential per Order, the adapter delivery attempts, the retry schedule inside
// the window, and the acknowledgement that settles an Order through the
// consumer-defined ResultSink (ADR 0005).
package service

import (
	"context"
	"errors"
	"fmt"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provisioning/dto"
)

// OutcomeKind is the closed set of answers an adapter attempt produces. Only
// OutcomeRejected may move money: a timeout or an unrecognized answer leaves the
// Order in provisioning and schedules a retry (AC-ORDER-010, AC-ORDER-011).
type OutcomeKind string

const (
	// The two definitive answers reuse the wire vocabulary, so the adapter, the
	// acknowledgement body, and the document cannot drift into two spellings.
	OutcomeApplied  OutcomeKind = dto.ResultApplied
	OutcomeRejected OutcomeKind = dto.ResultRejected
	// OutcomeAwaiting is a pull dispatch: delivery is the Provider's next fetch.
	OutcomeAwaiting OutcomeKind = "awaiting"
	// OutcomeUnavailable is a transport failure or an answer outside the closed
	// vocabulary; it is retried and never refunded.
	OutcomeUnavailable OutcomeKind = "unavailable"
)

func (k OutcomeKind) String() string { return string(k) }

// DispatchInput is everything one delivery needs. It carries a plaintext
// password in memory and never reaches a log line (AC-ORDER-020).
type DispatchInput struct {
	OrderID     uint
	ProviderID  uint
	ProviderKey string
	AdapterKind providerEntity.AdapterKind
	Endpoint    string
	Fingerprint *string
	Username    string
	Password    string
	ProfileRef  string
	BoundMAC    string
}

// DispatchResult is the adapter's answer. Reason is the Provider's explanation
// and is recorded on the timeline, never a secret.
type DispatchResult struct {
	Kind   OutcomeKind
	Reason string
}

// Adapter is the delivery port. Exactly two implementations exist: the
// synchronous Provider gRPC call and the pull path that only waits for a router
// fetch (ADR 0005).
type Adapter interface {
	// Dispatch attempts one delivery. A transport failure is reported as an
	// OutcomeUnavailable result, not as an error, because it is an expected answer
	// that the retry schedule handles. An error means the attempt could not be
	// made at all.
	Dispatch(ctx context.Context, input *DispatchInput) (*DispatchResult, error)
}

// AdapterSet routes an attempt to the implementation the Provider registered at
// application time. One routing rule means a Provider kind that cannot dispatch
// fails the same way everywhere.
type AdapterSet struct {
	GRPC Adapter
	Pull Adapter
}

// NewAdapterSet binds the two implementations for the fx graph.
func NewAdapterSet(grpcAdapter *GRPCAdapter, pullAdapter *PullAdapter) AdapterSet {
	return AdapterSet{GRPC: grpcAdapter, Pull: pullAdapter}
}

// ErrAdapterKind reports a Provider whose stored adapter kind is outside the
// closed vocabulary. It is a configuration defect, not an expected answer.
var ErrAdapterKind = errors.New("provider adapter kind is not supported")

// For returns the implementation the Provider's kind names.
func (s AdapterSet) For(kind providerEntity.AdapterKind) (Adapter, error) {
	switch kind {
	case providerEntity.AdapterKindGRPC:
		return s.GRPC, nil
	case providerEntity.AdapterKindPull:
		return s.Pull, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrAdapterKind, kind)
	}
}
