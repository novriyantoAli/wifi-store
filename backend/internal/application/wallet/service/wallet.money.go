package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/helper/idgen"
	"vibe-ddd-golang/internal/pkg/idempotency"
	reasonrule "vibe-ddd-golang/internal/pkg/reason"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/tripay"

	"go.uber.org/zap"
)

const (
	minEvidenceRefLength = 3
	maxEvidenceRefLength = 100
	maxNoteLength        = 300

	// manualEvidenceKeyPrefix keeps manual evidence references in their own
	// idempotency-key space, apart from a customer's gateway Idempotency-Key.
	manualEvidenceKeyPrefix = "evidence:"

	callbackEventPaymentStatus = "payment_status"
	callbackStatusPaid         = "PAID"
)

// TopUpResult bundles the stored Top-Up so the handler renders one 201 body for a
// fresh request and a key replay alike (API-WALLET-002).
type TopUpResult struct {
	TopUp *dto.TopUpResponse
}

// RequestTopUp is API-WALLET-002. It validates the key and configured bounds,
// answers a replayed key from its stored row (or 409 for a different amount),
// claims the key with a pending row before calling Tripay, and attaches the QR
// payload once the gateway accepts. A gateway failure removes the placeholder, so
// the same key can retry and only one gateway transaction can exist per key.
func (s *walletService) RequestTopUp(
	ctx context.Context, accountID uint, rawKey string, req *dto.TopUpRequest,
) (*TopUpResult, error) {
	if accountID == 0 {
		return nil, response.NewBadRequestException("account id is required")
	}
	key, err := idempotency.Validate(rawKey)
	if err != nil {
		return nil, err
	}
	amount, err := s.validateTopUpAmount(req)
	if err != nil {
		return nil, err
	}

	stored, err := s.topups.FindByAccountAndKey(ctx, accountID, key)
	switch {
	case err == nil:
		return replayTopUp(stored, amount)
	case !database.IsNotFound(err):
		return nil, response.NewInternalServerException("failed to read top-up").WithCause(err)
	}

	profile, found, err := s.accounts.Account(ctx, accountID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to resolve account").WithCause(err)
	}
	if !found {
		return nil, response.NewNotFoundException("account not found")
	}

	now := time.Now().UTC()
	expiresAt := now.Add(s.cfg.Marketplace.TopUpTTL)
	reference := idgen.New(idgen.PrefixTopUp)
	topup := &entity.TopUp{
		Reference:      reference,
		AccountID:      accountID,
		IdempotencyKey: key,
		Amount:         amount,
		Status:         entity.TopUpStatusPending,
		ExpiresAt:      expiresAt,
	}
	if err := s.topups.Create(ctx, topup); err != nil {
		if errors.Is(err, repository.ErrTopUpDuplicate) {
			return s.resolveLostTopUpKey(ctx, accountID, key, amount)
		}
		return nil, response.NewInternalServerException("failed to store top-up").WithCause(err)
	}

	tx, err := s.gateway.CreateClosedTransaction(ctx, tripay.CreateRequest{
		MerchantRef:   reference,
		Amount:        amount,
		ExpiresAt:     expiresAt,
		CustomerName:  tripayCustomerName(profile, accountID),
		CustomerEmail: tripayCustomerEmail(profile, accountID),
		CustomerPhone: strings.TrimSpace(profile.Phone),
	})
	if err != nil {
		if delErr := s.topups.Delete(ctx, topup.ID); delErr != nil {
			s.logger.Warn("Failed to release a top-up placeholder after a gateway refusal",
				zap.Uint("topup_id", topup.ID), zap.Error(delErr))
		}
		s.logger.Warn("Top-up gateway request failed",
			zap.Uint("account_id", accountID),
			zap.Int64("amount", amount),
			zap.Error(err))
		return nil, response.NewProviderUnavailableException("payment gateway unavailable").WithCause(err)
	}
	if err := s.topups.AttachGateway(ctx, topup.ID, tx.Reference, tx.QRString); err != nil {
		return nil, response.NewInternalServerException("failed to attach top-up transaction").WithCause(err)
	}
	topup.QRString = tx.QRString
	gatewayRef := tx.Reference
	topup.GatewayReference = &gatewayRef
	return &TopUpResult{TopUp: topUpResponse(topup)}, nil
}

// tripayCustomerName and tripayCustomerEmail satisfy Tripay's required customer
// fields even when the Account has no optional email or display name.
func tripayCustomerName(profile *AccountProfile, accountID uint) string {
	if name := strings.TrimSpace(profile.Name); name != "" {
		return name
	}
	return fmt.Sprintf("Account %d", accountID)
}

func tripayCustomerEmail(profile *AccountProfile, accountID uint) string {
	if email := strings.TrimSpace(profile.Email); email != "" {
		return email
	}
	return fmt.Sprintf("account%d@wifi-store.local", accountID)
}

func (s *walletService) resolveLostTopUpKey(
	ctx context.Context, accountID uint, key string, amount int64,
) (*TopUpResult, error) {
	stored, err := s.topups.FindByAccountAndKey(ctx, accountID, key)
	if err != nil {
		return nil, response.NewInternalServerException("failed to resolve top-up key").WithCause(err)
	}
	return replayTopUp(stored, amount)
}

func replayTopUp(stored *entity.TopUp, amount int64) (*TopUpResult, error) {
	if stored.Amount != amount {
		return nil, response.NewIdempotencyConflictException(
			"idempotency key was used for a different top-up")
	}
	return &TopUpResult{TopUp: topUpResponse(stored)}, nil
}

func (s *walletService) validateTopUpAmount(req *dto.TopUpRequest) (int64, error) {
	if req == nil {
		return 0, response.NewBadRequestException("top-up request is required")
	}
	min, max := s.cfg.Marketplace.TopUpMinAmount, s.cfg.Marketplace.TopUpMaxAmount
	if req.Amount < min || req.Amount > max {
		return 0, response.NewBadRequestException("amount is outside the allowed top-up bounds")
	}
	return req.Amount, nil
}

// GetTopUp is API-WALLET-003. It is scoped to the owning Account, so another
// Account's reference answers 404; an unpaid Top-Up past expires_at reads expired.
func (s *walletService) GetTopUp(
	ctx context.Context, accountID uint, reference string,
) (*dto.TopUpReadResponse, error) {
	if accountID == 0 || strings.TrimSpace(reference) == "" {
		return nil, response.NewNotFoundException("top-up not found")
	}
	topup, err := s.topups.FindByAccountAndReference(ctx, accountID, reference)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("top-up not found")
		}
		return nil, response.NewInternalServerException("failed to read top-up").WithCause(err)
	}
	return topUpReadResponse(topup, time.Now().UTC()), nil
}

// tripayCallback is the unmodified Tripay payment_status body. Tripay sends the
// paid amount as total_amount and the merchant reference as merchant_ref.
type tripayCallback struct {
	Reference   string `json:"reference"`
	MerchantRef string `json:"merchant_ref"`
	Status      string `json:"status"`
	TotalAmount int64  `json:"total_amount"`
	PaidAt      string `json:"paid_at"`
}

// HandleCallback is API-WALLET-004. The signature over the raw body is verified
// before any parsing; only payment_status events are handled, anything else is a
// 200 no-op so Tripay stops retrying. The credit and the paid move commit as one
// transaction, and the unique ledger and gateway keys make a replay credit once.
func (s *walletService) HandleCallback(
	ctx context.Context, rawBody []byte, signature, event string,
) (*dto.CallbackResponse, error) {
	if !s.gateway.VerifyCallbackSignature(rawBody, signature) {
		s.logger.Warn("Tripay callback rejected: invalid signature")
		return nil, response.NewUnauthorizedException("invalid callback signature")
	}
	if strings.TrimSpace(event) == "" {
		return nil, response.NewBadRequestException("X-Callback-Event is required")
	}
	if event != callbackEventPaymentStatus {
		return &dto.CallbackResponse{Credited: false}, nil
	}

	payload, paidAt, err := parseCallback(rawBody)
	if err != nil {
		return nil, err
	}
	sanitized := sanitizeCallbackPayload(rawBody)

	topup, err := s.topups.FindByReference(ctx, payload.MerchantRef)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("top-up not found")
		}
		return nil, response.NewInternalServerException("failed to read top-up").WithCause(err)
	}
	if topup.GatewayReference != nil && *topup.GatewayReference != "" &&
		*topup.GatewayReference != payload.Reference {
		return nil, response.NewNotFoundException("top-up not found")
	}
	if topup.Status == entity.TopUpStatusPaid {
		return &dto.CallbackResponse{Credited: false}, nil
	}
	now := time.Now().UTC()
	if effectiveTopUpStatus(topup, now) == entity.TopUpStatusExpired {
		s.storeRejectedCallback(ctx, topup.ID, sanitized)
		return nil, response.NewConflictException("top-up has expired")
	}
	if payload.TotalAmount != topup.Amount {
		s.storeRejectedCallback(ctx, topup.ID, sanitized)
		return nil, response.NewUnprocessableException("callback amount does not match top-up")
	}
	if !strings.EqualFold(payload.Status, callbackStatusPaid) {
		s.storeRejectedCallback(ctx, topup.ID, sanitized)
		return &dto.CallbackResponse{Credited: false}, nil
	}
	return s.creditCallback(ctx, topup, payload.Reference, sanitized, paidAt)
}

func (s *walletService) creditCallback(
	ctx context.Context, topup *entity.TopUp, gatewayReference, rawPayload string, paidAt time.Time,
) (*dto.CallbackResponse, error) {
	credited := false
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		moved, err := s.topups.MarkPaid(txCtx, topup.ID, gatewayReference, rawPayload, paidAt)
		if errors.Is(err, repository.ErrTopUpDuplicate) {
			return response.NewConflictException("gateway reference already recorded")
		}
		if err != nil {
			return err
		}
		if !moved {
			return markPaidMiss(txCtx, s.topups, topup.ID)
		}

		owner := entity.AccountOwner(topup.AccountID)
		if err := s.repo.LockOwner(txCtx, owner); err != nil {
			return err
		}
		entry := &entity.LedgerEntry{
			OwnerType:     owner.Type,
			OwnerID:       owner.ID,
			Kind:          entity.KindTopUp,
			Amount:        topup.Amount,
			Currency:      entity.CurrencyIDR,
			ReferenceType: entity.ReferenceTypeTopUp,
			ReferenceID:   topup.ID,
		}
		if err := s.repo.Create(txCtx, entry); err != nil {
			if database.IsDuplicateKey(err) {
				return errAlreadyCredited
			}
			return err
		}
		credited = true
		return nil
	})
	if errors.Is(err, errAlreadyCredited) {
		return &dto.CallbackResponse{Credited: false}, nil
	}
	if err != nil {
		if appErr, ok := response.As(err); ok {
			return nil, appErr
		}
		return nil, response.NewInternalServerException("failed to credit top-up").WithCause(err)
	}
	s.logger.Info("Top-up credited",
		zap.Uint("topup_id", topup.ID),
		zap.Uint("account_id", topup.AccountID),
		zap.Int64("amount", topup.Amount),
		zap.Bool("credited", credited))
	return &dto.CallbackResponse{Credited: credited}, nil
}

// markPaidMiss answers the conditional paid move that matched no row from the row
// itself (CODING_STANDARDS, "Missed writes answer from the row"): gone is 404, an
// already paid row is the replay no-op, and any other stored state is a conflict.
func markPaidMiss(
	ctx context.Context, topups repository.TopUpRepository, topupID uint,
) error {
	current, err := topups.FindByID(ctx, topupID)
	if err != nil {
		if database.IsNotFound(err) {
			return response.NewNotFoundException("top-up not found")
		}
		return err
	}
	if current.Status == entity.TopUpStatusPaid {
		return nil
	}
	return response.NewConflictException("top-up status changed")
}

var errAlreadyCredited = errors.New("top-up already credited")

func (s *walletService) storeRejectedCallback(ctx context.Context, topupID uint, raw string) {
	if err := s.topups.StoreRawPayload(ctx, topupID, raw); err != nil {
		s.logger.Warn("Failed to store rejected callback payload",
			zap.Uint("topup_id", topupID), zap.Error(err))
	}
}

func parseCallback(raw []byte) (*tripayCallback, time.Time, error) {
	var payload tripayCallback
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, time.Time{}, response.NewBadRequestException("invalid callback body").WithCause(err)
	}
	if strings.TrimSpace(payload.Reference) == "" ||
		strings.TrimSpace(payload.MerchantRef) == "" ||
		strings.TrimSpace(payload.Status) == "" ||
		payload.TotalAmount <= 0 {
		return nil, time.Time{}, response.NewBadRequestException("invalid callback body")
	}
	// Tripay's non-paid status bodies may omit paid_at; a paid body must carry it.
	if strings.TrimSpace(payload.PaidAt) == "" {
		if strings.EqualFold(payload.Status, callbackStatusPaid) {
			return nil, time.Time{}, response.NewBadRequestException("invalid callback body")
		}
		return &payload, time.Time{}, nil
	}
	paidAt, err := parsePaidAt(payload.PaidAt)
	if err != nil {
		return nil, time.Time{}, response.NewBadRequestException("invalid callback paid_at").WithCause(err)
	}
	return &payload, paidAt, nil
}

func parsePaidAt(raw string) (time.Time, error) {
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, errors.New("unrecognized paid_at format")
}

// sanitizeCallbackPayload stores the raw callback body for dispute resolution with
// card-bearing fields removed.
func sanitizeCallbackPayload(raw []byte) string {
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "{}"
	}
	stripCardData(decoded)
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func stripCardData(node any) {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			lower := strings.ToLower(key)
			if strings.Contains(lower, "card") || lower == "cvv" || lower == "cvc" ||
				strings.Contains(lower, "password") {
				delete(value, key)
				continue
			}
			stripCardData(child)
		}
	case []any:
		for _, child := range value {
			stripCardData(child)
		}
	}
}

// ManualTopUp is API-WALLET-005. It validates the body, resolves the Account, and
// records one paid Top-Up keyed by evidence_ref in the transaction that credits the
// Wallet, so the entry and its evidence cannot diverge (AC-WALLET-012).
func (s *walletService) ManualTopUp(
	ctx context.Context, actorID uint, req *dto.ManualTopUpRequest,
) (*dto.AdjustmentResponse, error) {
	accountID, amount, evidenceRef, note, err := validateManualTopUp(actorID, req)
	if err != nil {
		return nil, err
	}
	if err := s.requireAccount(ctx, accountID); err != nil {
		return nil, err
	}

	owner := entity.AccountOwner(accountID)
	entry, balance, err := s.move(ctx, owner, "manual top-up", nil,
		func(txCtx context.Context) (*entity.LedgerEntry, error) {
			now := time.Now().UTC()
			topup := &entity.TopUp{
				Reference:      evidenceRef,
				AccountID:      accountID,
				IdempotencyKey: manualEvidenceKeyPrefix + evidenceRef,
				Amount:         amount,
				Status:         entity.TopUpStatusPaid,
				ExpiresAt:      now,
				PaidAt:         &now,
			}
			if err := s.topups.Create(txCtx, topup); err != nil {
				if errors.Is(err, repository.ErrTopUpDuplicate) {
					return nil, response.NewConflictException("evidence_ref was already recorded")
				}
				return nil, err
			}
			actor := actorID
			return &entity.LedgerEntry{
				OwnerType:     owner.Type,
				OwnerID:       owner.ID,
				Kind:          entity.KindTopUp,
				Amount:        amount,
				Currency:      entity.CurrencyIDR,
				ReferenceType: entity.ReferenceTypeTopUp,
				ReferenceID:   topup.ID,
				ActorID:       &actor,
				Memo:          note,
			}, nil
		})
	if err != nil {
		return nil, err
	}
	return &dto.AdjustmentResponse{
		EntryID: entry.ID, AccountID: accountID, Amount: entry.Amount, Balance: balance,
	}, nil
}

func validateManualTopUp(
	actorID uint, req *dto.ManualTopUpRequest,
) (uint, int64, string, string, error) {
	if actorID == 0 {
		return 0, 0, "", "", response.NewBadRequestException("actor id is required")
	}
	if req == nil {
		return 0, 0, "", "", response.NewBadRequestException("manual top-up request is required")
	}
	if req.AccountID == 0 {
		return 0, 0, "", "", response.NewBadRequestException("account_id is required")
	}
	if req.Amount < 1 {
		return 0, 0, "", "", response.NewBadRequestException("amount must be positive")
	}
	evidenceRef := strings.TrimSpace(req.EvidenceRef)
	length := utf8.RuneCountInString(evidenceRef)
	if length < minEvidenceRefLength || length > maxEvidenceRefLength {
		return 0, 0, "", "", response.NewBadRequestException(
			"evidence_ref must be 3 to 100 characters")
	}
	note := ""
	if req.Note != "" {
		note = strings.TrimSpace(req.Note)
		length = utf8.RuneCountInString(note)
		if length < 1 || length > maxNoteLength {
			return 0, 0, "", "", response.NewBadRequestException("note must be 1 to 300 characters")
		}
	}
	return req.AccountID, req.Amount, evidenceRef, note, nil
}

// Adjust is API-WALLET-006. Body validation precedes the cap refusal, which
// precedes the Account lookup (CODING_STANDARDS, precedence follows the request).
// A debit that would take the Wallet negative is 409 CONFLICT; Admin is not capped.
func (s *walletService) Adjust(
	ctx context.Context, actorID uint, role userEntity.UserRole, accountID uint,
	req *dto.AdjustmentRequest,
) (*dto.AdjustmentResponse, error) {
	amount, reason, err := validateAdjustment(actorID, req)
	if err != nil {
		return nil, err
	}
	if role != userEntity.UserRoleAdmin &&
		outsideAdjustmentCap(amount, s.cfg.Marketplace.AdjustmentCap) {
		s.logger.Warn("Adjustment refused above customer service cap",
			zap.Uint("account_id", accountID),
			zap.Uint("actor_id", actorID),
			zap.Int64("amount", amount))
		return nil, response.NewForbiddenException("adjustment exceeds the customer service cap")
	}
	if err := s.requireAccount(ctx, accountID); err != nil {
		return nil, err
	}

	owner := entity.AccountOwner(accountID)
	entry, balance, err := s.move(ctx, owner, "adjustment", adjustmentWouldOverdraw,
		func(txCtx context.Context) (*entity.LedgerEntry, error) {
			adjustment := &entity.Adjustment{
				AccountID: accountID,
				Amount:    amount,
				Reason:    reason,
				ActorID:   actorID,
			}
			if err := s.adjustments.Create(txCtx, adjustment); err != nil {
				return nil, err
			}
			actor := actorID
			return &entity.LedgerEntry{
				OwnerType:     owner.Type,
				OwnerID:       owner.ID,
				Kind:          entity.KindAdjustment,
				Amount:        amount,
				Currency:      entity.CurrencyIDR,
				ReferenceType: entity.ReferenceTypeAdjustment,
				ReferenceID:   adjustment.ID,
				ActorID:       &actor,
				Memo:          reason,
			}, nil
		})
	if err != nil {
		return nil, err
	}
	return &dto.AdjustmentResponse{
		EntryID: entry.ID, AccountID: accountID, Amount: entry.Amount, Balance: balance,
	}, nil
}

func validateAdjustment(actorID uint, req *dto.AdjustmentRequest) (int64, string, error) {
	if actorID == 0 {
		return 0, "", response.NewBadRequestException("actor id is required")
	}
	if req == nil {
		return 0, "", response.NewBadRequestException("adjustment request is required")
	}
	if req.Amount == 0 {
		return 0, "", response.NewBadRequestException("amount must be non-zero")
	}
	if req.Amount < 0 && -req.Amount < 0 {
		return 0, "", response.NewBadRequestException("amount is out of range")
	}
	reason, err := reasonrule.Validate(req.Reason)
	if err != nil {
		return 0, "", err
	}
	return req.Amount, reason, nil
}

func outsideAdjustmentCap(amount, cap int64) bool {
	return amount > cap || amount < -cap
}

// adjustmentWouldOverdraw is the adjustment debit refusal: unlike a checkout
// shortfall's 402, API-WALLET-006 answers 409 CONFLICT.
func adjustmentWouldOverdraw() *response.AppError {
	return response.NewConflictException("adjustment would make the wallet balance negative")
}

func (s *walletService) requireAccount(ctx context.Context, accountID uint) error {
	_, found, err := s.accounts.Account(ctx, accountID)
	if err != nil {
		return response.NewInternalServerException("failed to resolve account").WithCause(err)
	}
	if !found {
		return response.NewNotFoundException("account not found")
	}
	return nil
}

// topUpResponse is API-WALLET-002's create/replay body; the status is the
// contract's "pending" so a replayed key returns the same body it created.
func topUpResponse(topup *entity.TopUp) *dto.TopUpResponse {
	return &dto.TopUpResponse{
		Reference: topup.Reference,
		Amount:    topup.Amount,
		Currency:  entity.CurrencyIDR.String(),
		QRString:  topup.QRString,
		ExpiresAt: topup.ExpiresAt.UTC(),
		Status:    entity.TopUpStatusPending.String(),
	}
}

func topUpReadResponse(topup *entity.TopUp, now time.Time) *dto.TopUpReadResponse {
	return &dto.TopUpReadResponse{
		Reference: topup.Reference,
		Amount:    topup.Amount,
		Status:    effectiveTopUpStatus(topup, now).String(),
		ExpiresAt: topup.ExpiresAt.UTC(),
		PaidAt:    topup.PaidAt,
	}
}

// effectiveTopUpStatus derives the expired state from the lifetime, so a read
// reports an unpaid Top-Up past expires_at as expired without a background sweep.
func effectiveTopUpStatus(topup *entity.TopUp, now time.Time) entity.TopUpStatus {
	if topup.Status == entity.TopUpStatusPending && !now.Before(topup.ExpiresAt) {
		return entity.TopUpStatusExpired
	}
	return topup.Status
}
