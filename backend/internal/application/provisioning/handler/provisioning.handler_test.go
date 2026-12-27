package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/provisioning/dto"
	"vibe-ddd-golang/internal/application/provisioning/handler"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubService is the handler's seam: the transport tests assert the body and the
// status, and the behaviour tests live on the real service.
type stubService struct {
	document *dto.PullDocument
	result   *dto.AcknowledgeResponse
	err      error
}

func (s *stubService) Prepare(
	context.Context, *provisioningService.PrepareInput,
) (*provisioningService.CredentialView, error) {
	return nil, s.err
}

func (s *stubService) Dispatch(context.Context, uint) error { return s.err }
func (s *stubService) Release(context.Context, uint) error  { return s.err }

func (s *stubService) Rebind(context.Context, uint, string) (bool, error) { return false, s.err }

func (s *stubService) Credential(
	context.Context, uint,
) (*provisioningService.CredentialView, error) {
	return nil, s.err
}

func (s *stubService) Acknowledge(
	context.Context, string, *dto.AcknowledgeRequest,
) (*dto.AcknowledgeResponse, error) {
	return s.result, s.err
}

func (s *stubService) PullScript(
	context.Context, string, string,
) (*dto.PullDocument, error) {
	return s.document, s.err
}

func (s *stubService) RetryDue(context.Context, time.Time) error { return s.err }

func setup(svc provisioningService.ProvisioningService) *gin.Engine {
	r := testutil.NewTestRouter()
	h := handler.NewProvisioningHandler(svc, testutil.NewSilentLogger())
	h.RegisterRoutes(r.Group("/api/v1"))
	return r
}

// API-PROV-006: the script body is the document itself, not the envelope, and
// the Provider's router may apply it verbatim.
func TestProvisioningRoutes_ScriptServesTheDocumentBody(t *testing.T) {
	r := setup(&stubService{document: &dto.PullDocument{
		ContentType: "text/plain; charset=utf-8",
		Body:        "/ip hotspot user add name=\"hs_alpha\"\n",
	}})

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/provider-provisioning/token/script?format=rsc", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "/ip hotspot user add name=\"hs_alpha\"\n", w.Body.String())
}

// API-PROV-007: the acknowledgement answers the envelope with its counts.
func TestProvisioningRoutes_AcknowledgeAnswersTheEnvelope(t *testing.T) {
	r := setup(&stubService{result: &dto.AcknowledgeResponse{
		Accepted:            1,
		AlreadyAcknowledged: 2,
	}})

	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/provider-provisioning/token/ack",
		strings.NewReader(`{"items":[{"order_id":42,"username":"hs_alpha","result":"applied"}]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var envelope types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	assert.Equal(t, enum.CodeOK, envelope.Code)
}

// API-PROV-006's failure row: an unknown token renders the standard envelope.
func TestProvisioningRoutes_UnknownTokenRendersTheEnvelope(t *testing.T) {
	r := setup(&stubService{err: response.NewUnauthorizedException("invalid provisioning token")})

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/provider-provisioning/rotated/script", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	var envelope types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	assert.Equal(t, enum.CodeUnauthorized, envelope.Code)
}

// API-PROV-006: an unknown format is INVALID_PAYLOAD before the token is
// resolved, so the query vocabulary never leaks into the domain.
func TestProvisioningRoutes_UnknownFormatRejectedBeforeTheToken(t *testing.T) {
	r := setup(&stubService{document: &dto.PullDocument{Body: "ignored"}})

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/provider-provisioning/token/script?format=yaml", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	var envelope types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	assert.Equal(t, enum.CodeInvalidPayload, envelope.Code)
}
