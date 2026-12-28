package service

import (
	"context"
	"encoding/json"
	"errors"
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
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/tripay"

	"go.uber.org/zap"
)

// Provisional defaults (requirements D32). Config always loads them through Viper;
// the fallbacks keep a service constructed with an empty config coherent in tests.
const (
	defaultTopUpTTL       = 15 * time.Minute
	defaultTopUpMinAmount = int64(5000)
	defaultTopUpMaxAmount = int64(2_000_000)
	defaultAdjustmentCap  = int64(250_000)

	minEvidenceRefLength = 3
	maxEvidenceRefLength = 100
	maxNoteLength        = 300
	minReasonLength      = 5
	maxReasonLength      = 300

	callbackEventPaymentStatus = "payment_status"
	callbackStatusPaid         = "PAID"
)

// TopUpResult reports the stored Top-Up and whether this call replayed an existing
// one. The handler renders the same 201 body for both, because one row per key is
// the published guarantee (API-WALLET-002).
type TopUpResult struct {
	TopUp *dto.TopUpResponse
}

// RequestTopUp is API-WALLET-002. It validates the key and configured bounds,
// answers a replayed key from its stored row (or 409 for a different amount),
// opens a closed Tripay transaction, and stores a pending Top-Up. A gateway
// failure stores nothing, so a retry can try again.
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

	now := time.Now().UTC()
	expiresAt := now.Add(s.topUpTTL())
	reference := idgen.New(idgen.PrefixTopUp)
	tx, err := s.gateway.CreateClosedTransaction(ctx, tripay.CreateRequest{
		MerchantRef: reference,
		Amount:      amount,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		s.logger.Warn("Top-up gateway request failed",
			zap.Uint("account_id", accountID),
			zap.Int64("amount", amount),
			zap.Error(err))
		return nil, response.NewProviderUnavailableException("payment gateway unavailable").WithCause(err)
	}

	gatewayRef := tx.Reference
	topup := &entity.TopUp{
		Reference:        reference,
		AccountID:        accountID,
		IdempotencyKey:   key,
		Amount:           amount,
		Status:           entity.TopUpStatusPending,
		QRString:         tx.QRString,
		ExpiresAt:        expiresAt,
		GatewayReference: &gatewayRef,
	}
	if err := s.topups.Create(ctx, topup); err != nil {
		if errors.Is(err, repository.ErrTopUpDuplicate) {
			return s.resolveLostTopUpKey(ctx, accountID, key, amount, now)
		}
		return nil, response.NewInternalServerException("failed to store top-up").WithCause(err)
	}
	return &TopUpResult{TopUp: topUpResponse(topup, now)}, nil
}

func (s *walletService) resolveLostTopUpKey(
	ctx context.Context, accountID uint, key string, amount int64, now time.Time,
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
	return &TopUpResult{TopUp: topUpResponse(stored, time.Now().UTC())}, nil
}

func (s *walletService) validateTopUpAmount(req *dto.TopUpRequest) (int64, error) {
	if req == nil {
		return 0, response.NewBadRequestException("top-up request is required")
	}
	min, max := s.topUpBounds()
	if req.Amount < min || req.Amount > max {
		return 0, response.NewBadRequestException("amount is outside the allowed top-up bounds")
	}
	return req.Amount, nil
}

func (s *walletService) topUpBounds() (int64, int64) {
	if s.cfg == nil {
		return defaultTopUpMinAmount, defaultTopUpMaxAmount
	}
	min, max := s.cfg.Marketplace.TopUpMinAmount, s.cfg.Marketplace.TopUpMaxAmount
	if min <= 0 {
		min = defaultTopUpMinAmount
	}
	if max <= 0 {
		max = defaultTopUpMaxAmount
	}
	return min, max
}

func (s *walletService) topUpTTL() time.Duration {
	if s.cfg == nil || s.cfg.Marketplace.TopUpTTL <= 0 {
		return defaultTopUpTTL
	}
	return s.cfg.Marketplace.TopUpTTL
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
	if topup.EffectiveStatus(now) == entity.TopUpStatusExpired {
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
			return nil
		}
		if err != nil {
			return err
		}
		if !moved {
			return nil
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
		payload.TotalAmount <= 0 ||
		strings.TrimSpace(payload.PaidAt) == "" {
		return nil, time.Time{}, response.NewBadRequestException("invalid callback body")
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
				IdempotencyKey: "evidence:" + evidenceRef,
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
	note := strings.TrimSpace(req.Note)
	if utf8.RuneCountInString(note) > maxNoteLength {
		return 0, 0, "", "", response.NewBadRequestException("note must be at most 300 characters")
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
	if role != userEntity.UserRoleAdmin && outsideAdjustmentCap(amount, s.adjustmentCap()) {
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
	conflict := func() *response.AppError {
		return response.NewConflictException("adjustment would make the wallet balance negative")
	}
	entry, balance, err := s.move(ctx, owner, "adjustment", conflict,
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
	reason := strings.TrimSpace(req.Reason)
	length := utf8.RuneCountInString(reason)
	if length < minReasonLength || length > maxReasonLength {
		return 0, "", response.NewBadRequestException("reason must be 5 to 300 characters")
	}
	return req.Amount, reason, nil
}

func outsideAdjustmentCap(amount, cap int64) bool {
	return amount > cap || amount < -cap
}

func (s *walletService) adjustmentCap() int64 {
	if s.cfg == nil {
		return defaultAdjustmentCap
	}
	return s.cfg.Marketplace.AdjustmentCap
}

func (s *walletService) requireAccount(ctx context.Context, accountID uint) error {
	if s.accounts == nil {
		return response.NewNotFoundException("account not found")
	}
	exists, err := s.accounts.AccountExists(ctx, accountID)
	if err != nil {
		return response.NewInternalServerException("failed to resolve account").WithCause(err)
	}
	if !exists {
		return response.NewNotFoundException("account not found")
	}
	return nil
}

func topUpResponse(topup *entity.TopUp, now time.Time) *dto.TopUpResponse {
	return &dto.TopUpResponse{
		Reference: topup.Reference,
		Amount:    topup.Amount,
		Currency:  entity.CurrencyIDR.String(),
		QRString:  topup.QRString,
		ExpiresAt: topup.ExpiresAt.UTC(),
		Status:    topup.EffectiveStatus(now).String(),
	}
}

func topUpReadResponse(topup *entity.TopUp, now time.Time) *dto.TopUpReadResponse {
	return &dto.TopUpReadResponse{
		Reference: topup.Reference,
		Amount:    topup.Amount,
		Status:    topup.EffectiveStatus(now).String(),
		ExpiresAt: topup.ExpiresAt.UTC(),
		PaidAt:    topup.PaidAt,
	}
}
