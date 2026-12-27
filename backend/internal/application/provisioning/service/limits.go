package service

// Contract bounds, named once so the service owns them even when it is called
// without the handler.
const (
	minAcknowledgeItems = 1
	maxAcknowledgeItems = 200
	maxLastErrorLength  = 500
	// maxTimelineReasonLength is the order_events.note width the rejection reason
	// is copied into.
	maxTimelineReasonLength = 500
)
