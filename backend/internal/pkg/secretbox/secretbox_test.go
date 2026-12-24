package secretbox

import (
	"errors"
	"strings"
	"testing"
)

// The credential module stores exactly one secret per Order and must be able to
// read it back on retry (REQ-ORDER-002), so round-tripping is the core contract.
func TestBoxSealOpenRoundTrip(t *testing.T) {
	box, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sealed, err := box.Seal("router-password", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if sealed == "router-password" || strings.Contains(sealed, "router-password") {
		t.Fatalf("Seal() = %q, want ciphertext", sealed)
	}

	plaintext, err := box.Open(sealed, "order-42")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if plaintext != "router-password" {
		t.Fatalf("Open() = %q, want %q", plaintext, "router-password")
	}
}

func TestBoxSealUsesFreshNonce(t *testing.T) {
	box, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	first, err := box.Seal("same-secret", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	second, err := box.Seal("same-secret", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if first == second {
		t.Fatal("Seal() produced identical ciphertexts; nonce was reused")
	}
}

func TestBoxSealOpenEmptyPlaintext(t *testing.T) {
	box, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sealed, err := box.Seal("", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	plaintext, err := box.Open(sealed, "order-42")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if plaintext != "" {
		t.Fatalf("Open() = %q, want empty string", plaintext)
	}
}

// Associated data binds a ciphertext to its Order, so a copied value cannot be
// replayed onto another Order (ADR 0005).
func TestBoxOpenRejectsDifferentAssociatedData(t *testing.T) {
	box, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sealed, err := box.Seal("router-password", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := box.Open(sealed, "order-43"); !errors.Is(err, ErrOpen) {
		t.Fatalf("Open() error = %v, want ErrOpen", err)
	}
}

func TestBoxOpenRejectsWrongKey(t *testing.T) {
	writer, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	reader, err := New("another-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sealed, err := writer.Seal("router-password", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := reader.Open(sealed, "order-42"); !errors.Is(err, ErrOpen) {
		t.Fatalf("Open() error = %v, want ErrOpen", err)
	}
}

func TestBoxOpenRejectsTamperedCiphertext(t *testing.T) {
	box, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	sealed, err := box.Seal("router-password", "order-42")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	original := sealed[len(sealed)/2]
	replacement := byte('A')
	if original == 'A' {
		replacement = 'B'
	}
	tampered := sealed[:len(sealed)/2] + string(replacement) + sealed[len(sealed)/2+1:]

	if tampered == sealed {
		t.Fatal("test did not tamper with the ciphertext")
	}
	if _, err := box.Open(tampered, "order-42"); !errors.Is(err, ErrOpen) {
		t.Fatalf("Open() error = %v, want ErrOpen", err)
	}
}

func TestBoxOpenRejectsMalformedCiphertext(t *testing.T) {
	box, err := New("a-development-key-value-for-tests-only")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	tests := []string{"", "not-base64!!", "QUJD"} // empty, invalid, shorter than a nonce
	for _, sealed := range tests {
		if _, err := box.Open(sealed, "order-42"); !errors.Is(err, ErrInvalidCiphertext) {
			t.Fatalf("Open(%q) error = %v, want ErrInvalidCiphertext", sealed, err)
		}
	}
}

func TestNewRejectsEmptyKey(t *testing.T) {
	for _, key := range []string{"", "   "} {
		if _, err := New(key); !errors.Is(err, ErrEmptyKey) {
			t.Fatalf("New(%q) error = %v, want ErrEmptyKey", key, err)
		}
	}
}
