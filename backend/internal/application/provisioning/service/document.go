package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"vibe-ddd-golang/internal/application/provisioning/dto"
)

// scriptCredential is one credential a pull document carries. The plaintext
// password exists only while the document is rendered.
type scriptCredential struct {
	OrderID    uint
	Username   string
	Password   string
	ProfileRef string
	BoundMAC   string
}

// renderPullDocument is the pull adapter's product: the same committed state
// always renders the same document, and both formats carry exactly the
// credentials a router has not acknowledged yet (API-PROV-006).
//
// The RouterOS shape is provisional until T-014's device matrix fixes the
// quoting and fetch capabilities ADR 0005 names as risks; the golden files pin
// today's shape so a change is visible in review.
func renderPullDocument(format, providerKey string, credentials []scriptCredential) (string, error) {
	switch format {
	case dto.FormatRSC:
		return renderRSC(providerKey, credentials), nil
	case dto.FormatJSON:
		return renderJSON(providerKey, credentials)
	default:
		return "", fmt.Errorf("%w: %q", errUnknownDocumentFormat, format)
	}
}

// errUnknownDocumentFormat reports a `format` outside the contract's pair. The
// handler refuses it before generation; this keeps the generator's own contract
// total.
var errUnknownDocumentFormat = errors.New("unknown provisioning document format")

func renderRSC(providerKey string, credentials []scriptCredential) string {
	var builder strings.Builder
	builder.WriteString("# wifi-store provisioning for " + providerKey + "\n")
	builder.WriteString("# idempotent by username: a repeated fetch updates the stored user\n")
	for _, credential := range credentials {
		name := rscQuote(credential.Username)
		password := rscQuote(credential.Password)
		profile := rscQuote(credential.ProfileRef)
		mac := rscQuote(credential.BoundMAC)
		comment := rscQuote(fmt.Sprintf("wifi-store order %d", credential.OrderID))
		builder.WriteString(":if ([:len [/ip hotspot user find name=" + name + "]] = 0) do={\n")
		builder.WriteString("  /ip hotspot user add name=" + name + " password=" + password +
			" profile=" + profile + " mac-address=" + mac + " comment=" + comment + "\n")
		builder.WriteString("} else={\n")
		builder.WriteString("  /ip hotspot user set [/ip hotspot user find name=" + name +
			"] password=" + password + " profile=" + profile + " mac-address=" + mac +
			" comment=" + comment + "\n")
		builder.WriteString("}\n")
	}
	return builder.String()
}

// rscQuote renders a RouterOS string literal. The generated credential alphabet
// is URL-safe, but a Product's profile_ref is Provider-declared, so escaping is
// the generator's job rather than an assumption about its input.
func rscQuote(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`)
	return `"` + replacer.Replace(value) + `"`
}

// jsonDocument is the local-agent format. The field names are the wire contract:
// order_id lets the agent acknowledge by Order, username is the upsert key, and
// mac is where the credential may be used.
type jsonDocument struct {
	Version     int                  `json:"version"`
	ProviderKey string               `json:"provider_key"`
	Credentials []jsonCredentialItem `json:"credentials"`
}

type jsonCredentialItem struct {
	OrderID    uint   `json:"order_id"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	ProfileRef string `json:"profile_ref"`
	MAC        string `json:"mac"`
}

func renderJSON(providerKey string, credentials []scriptCredential) (string, error) {
	document := jsonDocument{
		Version:     1,
		ProviderKey: providerKey,
		Credentials: make([]jsonCredentialItem, 0, len(credentials)),
	}
	for _, credential := range credentials {
		document.Credentials = append(document.Credentials, jsonCredentialItem{
			OrderID:    credential.OrderID,
			Username:   credential.Username,
			Password:   credential.Password,
			ProfileRef: credential.ProfileRef,
			MAC:        credential.BoundMAC,
		})
	}

	encoded, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded) + "\n", nil
}
