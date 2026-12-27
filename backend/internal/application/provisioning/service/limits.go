package service

// Contract bounds, named once so the service owns them even when it is called
// without the handler.
const (
	minAcknowledgeItems = 1
	maxAcknowledgeItems = 200
	maxLastErrorLength  = 500
	// maxAcknowledgeReasonLength is API-PROV-007's reason bound; the Order
	// timeline applies its own column width to whatever is recorded there.
	maxAcknowledgeReasonLength = 500
)
