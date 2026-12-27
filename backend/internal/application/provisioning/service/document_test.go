package service_test

import (
	"os"
	"path/filepath"
	"testing"

	"vibe-ddd-golang/internal/application/provisioning/dto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// API-PROV-006: both formats carry exactly the credentials not yet answered, in
// Order order, with the profile and the bound MAC. The golden files pin the
// document shape until T-014 fixes the RouterOS verdict (see T-008 Deviations).
func TestPullScript_RendersTheCommittedDocument(t *testing.T) {
	h := newHarness(t)
	h.seedCredential(42, "hs_alpha", "pass-alpha", "10mbps", "aa:bb:cc:dd:ee:ff", false)
	h.seedCredential(7, "hs_beta", `pa"ss`, `20"$mbps`, "11:22:33:44:55:66", false)
	h.seedCredential(99, "hs_gamma", "pass-gamma", "10mbps", "aa:bb:cc:dd:ee:ff", true)

	rsc, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	assert.Equal(t, "text/plain; charset=utf-8", rsc.ContentType)
	assertGolden(t, "provisioning_script.golden", rsc.Body)

	jsonDocument, err := h.pullScript(dto.FormatJSON)
	require.NoError(t, err)
	assert.Equal(t, "application/json", jsonDocument.ContentType)
	assertGolden(t, "provisioning_document.golden", jsonDocument.Body)
}

// API-PROV-006's empty row: a Provider with nothing outstanding gets an empty
// document, which is the same answer a suspended Provider with no pending
// credentials receives.
func TestPullScript_NoOpenCredentialsIsAnEmptyDocument(t *testing.T) {
	h := newHarness(t)

	rsc, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	assertGolden(t, "provisioning_script_empty.golden", rsc.Body)

	jsonDocument, err := h.pullScript(dto.FormatJSON)
	require.NoError(t, err)
	assertGolden(t, "provisioning_document_empty.golden", jsonDocument.Body)
}

// API-PROV-006's format parameter: rsc is the default, an unknown value is
// INVALID_PAYLOAD, and the document is generated from committed state.
func TestPullScript_FormatDefaultsToRSCAndRefusesUnknown(t *testing.T) {
	h := newHarness(t)
	h.seedCredential(42, "hs_alpha", "pass-alpha", "10mbps", "aa:bb:cc:dd:ee:ff", false)

	defaulted, err := h.pullScript("")
	require.NoError(t, err)
	assert.Contains(t, defaulted.Body, "hs_alpha")
	assert.Equal(t, "text/plain; charset=utf-8", defaulted.ContentType)

	_, err = h.pullScript("yaml")
	require.Error(t, err)
	assert.Equal(t, "INVALID_PAYLOAD", codeOf(t, err))
}

// assertGolden compares a document with its committed bytes. UPDATE_GOLDEN=1
// rewrites them, so a shape change is a reviewable diff rather than a silent
// edit.
func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	return string(appCode(t, err))
}
