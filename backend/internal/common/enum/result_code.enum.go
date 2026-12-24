package enum

import "net/http"

// ResultCode is the stable, machine-readable result code clients branch on
type ResultCode string

const (
	CodeOK                    ResultCode = "OK"
	CodeCreated               ResultCode = "CREATED"
	CodeAccepted              ResultCode = "ACCEPTED"
	CodeInvalidPayload        ResultCode = "INVALID_PAYLOAD"
	CodeUnsupportedAPIVersion ResultCode = "UNSUPPORTED_API_VERSION"
	CodeBadRequest            ResultCode = "BAD_REQUEST"
	CodeUnauthorized          ResultCode = "UNAUTHORIZED"
	CodeForbidden             ResultCode = "FORBIDDEN"
	CodeNotFound              ResultCode = "NOT_FOUND"
	CodeConflict              ResultCode = "CONFLICT"
	// Codes below disambiguate conflicts that used to share CONFLICT/INVALID_PAYLOAD,
	// so clients can branch on the code alone (GitHub issue #1).
	CodePhoneAlreadyRegistered ResultCode = "PHONE_ALREADY_REGISTERED"
	CodeEmailAlreadyRegistered ResultCode = "EMAIL_ALREADY_REGISTERED"
	CodeInvalidPhoneNumber     ResultCode = "INVALID_PHONE_NUMBER"
	CodeIdempotencyConflict    ResultCode = "IDEMPOTENCY_CONFLICT"
	CodeRateLimited            ResultCode = "RATE_LIMITED"
	CodeUnprocessableEntity    ResultCode = "UNPROCESSABLE_ENTITY"
	CodeProviderUnavailable    ResultCode = "PROVIDER_UNAVAILABLE"
	CodeServiceUnavailable     ResultCode = "SERVICE_UNAVAILABLE"
	CodeTimeout                ResultCode = "TIMEOUT"
	CodeInternalError          ResultCode = "INTERNAL_ERROR"
	// Marketplace and captive checkout codes (wifi-2). Stable once shipped;
	// see docs/specs/wifi-2-provider-marketplace/api-contract.md.
	CodeInsufficientBalance   ResultCode = "INSUFFICIENT_BALANCE"
	CodeCaptiveSessionExpired ResultCode = "CAPTIVE_SESSION_EXPIRED"
	CodeProductUnavailable    ResultCode = "PRODUCT_UNAVAILABLE"
	CodeProvisioningRejected  ResultCode = "PROVISIONING_REJECTED"
	CodeSettlementBlocked     ResultCode = "SETTLEMENT_BLOCKED"
)

// String returns the wire form.
func (c ResultCode) ToString() string { return string(c) }

// resultCodeHTTPStatuses maps each code to its conventional HTTP status. Codes
// that are not listed render as 500 so an unmapped code cannot look successful.
var resultCodeHTTPStatuses = map[ResultCode]int{
	CodeOK:                     http.StatusOK,
	CodeCreated:                http.StatusCreated,
	CodeAccepted:               http.StatusAccepted,
	CodeInvalidPayload:         http.StatusBadRequest,
	CodeUnsupportedAPIVersion:  http.StatusBadRequest,
	CodeBadRequest:             http.StatusBadRequest,
	CodeInvalidPhoneNumber:     http.StatusBadRequest,
	CodeUnauthorized:           http.StatusUnauthorized,
	CodeForbidden:              http.StatusForbidden,
	CodeNotFound:               http.StatusNotFound,
	CodeConflict:               http.StatusConflict,
	CodeIdempotencyConflict:    http.StatusConflict,
	CodePhoneAlreadyRegistered: http.StatusConflict,
	CodeEmailAlreadyRegistered: http.StatusConflict,
	CodeProductUnavailable:     http.StatusConflict,
	CodeSettlementBlocked:      http.StatusConflict,
	CodeUnprocessableEntity:    http.StatusUnprocessableEntity,
	CodeProvisioningRejected:   http.StatusUnprocessableEntity,
	CodeInsufficientBalance:    http.StatusPaymentRequired,
	CodeCaptiveSessionExpired:  http.StatusGone,
	CodeRateLimited:            http.StatusTooManyRequests,
	CodeProviderUnavailable:    http.StatusBadGateway,
	CodeServiceUnavailable:     http.StatusServiceUnavailable,
	CodeTimeout:                http.StatusGatewayTimeout,
}

// DefaultHTTPStatus maps a result code to its conventional HTTP status.
func (c ResultCode) DefaultHTTPStatus() int {
	if status, ok := resultCodeHTTPStatuses[c]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// defaultResultCodes maps an HTTP status back to a code when a handler supplied
// none. Statuses that several codes share (409) resolve to the generic code.
var defaultResultCodes = map[int]ResultCode{
	http.StatusOK:                  CodeOK,
	http.StatusCreated:             CodeCreated,
	http.StatusAccepted:            CodeAccepted,
	http.StatusBadRequest:          CodeBadRequest,
	http.StatusUnauthorized:        CodeUnauthorized,
	http.StatusForbidden:           CodeForbidden,
	http.StatusNotFound:            CodeNotFound,
	http.StatusConflict:            CodeConflict,
	http.StatusGone:                CodeCaptiveSessionExpired,
	http.StatusPaymentRequired:     CodeInsufficientBalance,
	http.StatusUnprocessableEntity: CodeUnprocessableEntity,
	http.StatusTooManyRequests:     CodeRateLimited,
	http.StatusBadGateway:          CodeProviderUnavailable,
	http.StatusServiceUnavailable:  CodeServiceUnavailable,
	http.StatusGatewayTimeout:      CodeTimeout,
}

func DefaultResultCode(code int) ResultCode {
	if result, ok := defaultResultCodes[code]; ok {
		return result
	}
	return CodeInternalError
}
