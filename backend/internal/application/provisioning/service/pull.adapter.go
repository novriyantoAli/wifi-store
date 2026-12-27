package service

import "context"

// PullAdapter is the asynchronous half of ADR 0005. Its dispatch writes nothing
// to a network: the credential is already committed, and the Provider's router
// fetches the document through API-PROV-006 and reports what it applied through
// API-PROV-007. The attempt therefore always answers awaiting, and the Order
// stays provisioning until an acknowledgement arrives (AC-ORDER-008).
type PullAdapter struct{}

// NewPullAdapter builds the pull adapter.
func NewPullAdapter() *PullAdapter { return &PullAdapter{} }

// Dispatch reports that delivery is the Provider's next fetch.
func (*PullAdapter) Dispatch(
	_ context.Context, _ *DispatchInput,
) (*DispatchResult, error) {
	return &DispatchResult{Kind: OutcomeAwaiting}, nil
}
