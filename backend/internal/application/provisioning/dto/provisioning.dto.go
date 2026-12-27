package dto

// AcknowledgeRequest is API-PROV-007's body: 1–200 results in any order. The
// bound is checked by the handler and again by the service, so a caller that
// skips the HTTP seam cannot acknowledge an unbounded batch.
type AcknowledgeRequest struct {
	Items []AcknowledgeItem `json:"items" validate:"required,min=1,max=200,dive"`
}

// AcknowledgeItem is one Provider result for one credential. `result` is the
// closed pair the contract names; `reason` is the Provider's explanation, shown
// on the Order timeline when the result is `rejected`.
type AcknowledgeItem struct {
	OrderID  uint   `json:"order_id" validate:"required"`
	Username string `json:"username" validate:"required,min=1,max=64"`
	Result   string `json:"result" validate:"required,oneof=applied rejected"`
	Reason   string `json:"reason" validate:"max=500"`
}

// Result vocabulary, fixed by the contract.
const (
	ResultApplied  = "applied"
	ResultRejected = "rejected"
)

// RejectedItem is one result the request carried and the service recorded. It
// reports the Provider's reason so the caller can reconcile its own log.
type RejectedItem struct {
	OrderID uint   `json:"order_id"`
	Reason  string `json:"reason"`
}

// AcknowledgeResponse is API-PROV-007's success body. `accepted` counts the
// applied results this call recorded; `already_acknowledged` counts the items a
// previous call had already settled; `rejected` lists the results that moved
// their Order to rejected.
type AcknowledgeResponse struct {
	Accepted            int            `json:"accepted"`
	AlreadyAcknowledged int            `json:"already_acknowledged"`
	Rejected            []RejectedItem `json:"rejected,omitempty"`
}

// PullDocument is API-PROV-006's body plus the content type the handler sets.
// The document is generated from committed credentials, so fetching it twice
// produces the same bytes for the same state.
type PullDocument struct {
	ContentType string
	Body        string
}

// PullScriptQuery is API-PROV-006's optional query. It is declared so the
// handler's binding seam can refuse an unknown format before the token is
// resolved: body/query validation precedes the lookup.
type PullScriptQuery struct {
	Format string `form:"format" validate:"omitempty,oneof=rsc json"`
}

// Formats the pull endpoint serves.
const (
	FormatRSC  = "rsc"
	FormatJSON = "json"
)
