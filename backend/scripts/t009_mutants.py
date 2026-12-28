from mutant_run import Case

SETTLEMENT = "./internal/application/settlement/service/"
SETTLEMENT_REPO = "./internal/application/settlement/repository/"
SETTLEMENT_HANDLER = "./internal/application/settlement/handler/"
SETTLEMENT_ROOT = "./internal/application/settlement/"
WALLET = "./internal/application/wallet/service/"
PROVIDER = "./internal/application/provider/service/"

# One case per proof this ticket declares: removing the rule the test covers must
# turn that test red (CODING_STANDARDS.md, "A test is evidence only once it can
# fail"). The settlement package is the test package for the balance and withdrawal
# proofs because it drives the real order acknowledgement path and ledger.
CASES = [
    Case(
        label="credit the final price instead of the base price",
        file="internal/application/order/service/result.sink.go",
        old="\t\t\tBasePrice:  order.BasePrice,",
        new="\t\t\tBasePrice:  order.FinalPrice,",
        package=SETTLEMENT,
        tests=["TestProviderBalance_CreditsBasePriceOnly"],
    ),
    Case(
        label="credit the provider on a rejection",
        file="internal/application/order/service/result.sink.go",
        old="\t\t\tif _, err := s.wallet.Refund(txCtx, &walletService.RefundInput{",
        new=(
            "\t\t\tif _, err := s.wallet.Credit(txCtx, &walletService.CreditInput{\n"
            "\t\t\t\tProviderID: order.ProviderID, OrderID: order.ID, BasePrice: order.BasePrice,\n"
            "\t\t\t}); err != nil {\n"
            "\t\t\t\treturn err\n"
            "\t\t\t}\n"
            "\t\t\tif _, err := s.wallet.Refund(txCtx, &walletService.RefundInput{"
        ),
        package=SETTLEMENT,
        tests=["TestProviderBalance_NoEntryOnRejection"],
    ),
    Case(
        label="drop a provisioning order from the uncredited set",
        file="internal/application/order/entity/order.entity.go",
        old=(
            "\t\tOrderStatusPaid,\n"
            "\t\tOrderStatusProvisioning,\n"
            "\t\tOrderStatusManualReview,"
        ),
        new=(
            "\t\tOrderStatusPaid,\n"
            "\t\tOrderStatusManualReview,"
        ),
        package=SETTLEMENT,
        tests=["TestProviderBalance_PendingUntilAccepted"],
    ),
    Case(
        label="count a claimed earning as available",
        file="internal/application/settlement/service/balance.go",
        old="\t\tcase v.isClaimed(earning.entry.ID):",
        new="\t\tcase false:",
        package=SETTLEMENT,
        tests=["TestProviderBalance_ClaimedIsNotAvailable"],
    ),
    Case(
        label="ignore the hold when splitting available from held",
        file="internal/application/settlement/service/balance.go",
        old="\t\tcase v.pastHold(earning.entry):",
        new="\t\tcase true:",
        package=SETTLEMENT,
        tests=["TestWithdrawal_HoldAndThresholdBlock"],
    ),
    Case(
        label="claim an earning still inside the hold",
        file="internal/application/settlement/service/balance.go",
        old="\t\tif v.isClaimed(earning.entry.ID) || !v.pastHold(earning.entry) {",
        new="\t\tif v.isClaimed(earning.entry.ID) {",
        package=SETTLEMENT,
        tests=["TestWithdrawal_HoldAndThresholdBlock"],
    ),
    Case(
        label="drop the withdrawal threshold",
        file="internal/application/settlement/service/settlement.service.go",
        old="\tif req.Amount < threshold {",
        new="\tif req.Amount < threshold && false {",
        package=SETTLEMENT,
        tests=["TestWithdrawal_HoldAndThresholdBlock"],
    ),
    Case(
        label="let a negative balance withdraw",
        file="internal/application/settlement/service/settlement.service.go",
        old=(
            "\t\tif view.totals().total() < 0 {\n"
            "\t\t\treturn response.NewSettlementBlockedException(\"provider balance is negative\")\n"
            "\t\t}"
        ),
        new=(
            "\t\tif false && view.totals().total() < 0 {\n"
            "\t\t\treturn response.NewSettlementBlockedException(\"provider balance is negative\")\n"
            "\t\t}"
        ),
        package=SETTLEMENT,
        tests=["TestWithdrawal_NegativeBalanceBlocked"],
    ),
    Case(
        label="skip the provider approval and freeze gate",
        file="internal/application/settlement/service/settlement.service.go",
        old="\tif err := s.provider.AssertWithdrawable(ctx, providerID); err != nil {",
        new="\tif err := error(nil); err != nil {",
        package=SETTLEMENT,
        tests=["TestWithdrawal_UnapprovedProviderBlocked"],
    ),
    Case(
        label="reserve a partial amount instead of whole earnings",
        file="internal/application/settlement/service/settlement.service.go",
        old="\t\tif reserved != amount {",
        new="\t\tif false {",
        package=SETTLEMENT,
        tests=["TestWithdrawal_ReservesWholeEarningsOnly"],
    ),
    Case(
        label="report a repeat as a fresh request",
        file="internal/application/settlement/service/settlement.service.go",
        old="\treturn &WithdrawalResult{Withdrawal: withdrawalResponse(stored), Replayed: true}, nil",
        new="\treturn &WithdrawalResult{Withdrawal: withdrawalResponse(stored), Replayed: false}, nil",
        package=SETTLEMENT,
        tests=["TestWithdrawal_ReplayedKeyAnswersTheStoredRequest"],
    ),
    Case(
        label="answer a reused key with another amount as a replay",
        file="internal/application/settlement/service/settlement.service.go",
        old=(
            "\tif stored.Amount != requestedAmount {\n"
            "\t\treturn nil, response.NewIdempotencyConflictException(\n"
            "\t\t\t\"idempotency key was used for a different amount\")\n"
            "\t}"
        ),
        new="\tif false {\n\t}",
        package=SETTLEMENT,
        tests=["TestWithdrawal_ReusedKeyWithAnotherAmountConflicts"],
    ),
    Case(
        label="record the withdrawal without its claims",
        file="internal/application/settlement/repository/withdrawal.repo.go",
        old=(
            "\tif err := r.db.WithContext(ctx).Create(&claims).Error; err != nil {"
        ),
        new=(
            "\tif err := error(nil); err != nil {"
        ),
        package=SETTLEMENT,
        tests=["TestWithdrawal_RequestWithinPolicy"],
    ),
    Case(
        label="drop the unique claim index",
        file="internal/application/settlement/entity/withdrawal.entity.go",
        old="\tLedgerEntryID uint `json:\"ledger_entry_id\" gorm:\"not null;uniqueIndex\"`",
        new="\tLedgerEntryID uint `json:\"ledger_entry_id\" gorm:\"not null\"`",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalRepository_ClaimsAreUniqueAndAtomic"],
    ),
    Case(
        label="read every provider's claims",
        file="internal/application/settlement/repository/withdrawal.repo.go",
        old="\t\tWhere(\"withdrawals.provider_id = ?\", providerID).",
        new="\t\tWhere(\"1 = 1\").",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalRepository_ClaimedEntryIDsScopesByProvider"],
    ),
    Case(
        label="answer a decision miss as success",
        file="internal/application/settlement/repository/withdrawal.repo.go",
        old="\treturn ErrWithdrawalPreconditionChanged",
        new="\treturn nil",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalRepository_DecideAnswersFromTheRow"],
    ),
    Case(
        label="release no claims on a rejection",
        file="internal/application/settlement/repository/withdrawal.repo.go",
        old=(
            "\treturn r.db.WithContext(ctx).\n"
            "\t\tWhere(\"withdrawal_id = ?\", withdrawalID).\n"
            "\t\tDelete(&entity.WithdrawalClaim{}).Error"
        ),
        new="\t_ = ctx\n\t_ = withdrawalID\n\treturn nil",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalRepository_ReleaseClaims"],
    ),
    Case(
        label="decide without recording the actor",
        file="internal/application/settlement/repository/withdrawal.repo.go",
        old="\t\t\t\"decided_by\": decidedBy,",
        new="\t\t\t\"decided_by\": nil,",
        package=SETTLEMENT,
        tests=["TestWithdrawal_DecisionRecordsActor"],
    ),
    Case(
        label="re-decide a withdrawal already in the target state",
        file="internal/application/settlement/service/settlement.service.go",
        old="\tif withdrawal.Status == target {",
        new="\tif false {",
        package=SETTLEMENT,
        tests=["TestWithdrawal_DecisionRecordsActor"],
    ),
    Case(
        label="accept a rejection without a reason",
        file="internal/application/settlement/service/settlement.service.go",
        old="\t\tif utf8.RuneCountInString(reason) < minRejectReasonLength ||",
        new="\t\tif false ||",
        package=SETTLEMENT,
        tests=["TestWithdrawal_DecisionRefusesOtherStates"],
    ),
    Case(
        label="mount the decision route on the provider group",
        file="internal/application/settlement/handler/settlement.handler.go",
        old="\tadmin.POST(\"/withdrawals/:id/decision\", h.Decide)",
        new="\tprovider.POST(\"/withdrawals/:id/decision\", h.Decide)",
        package=SETTLEMENT_HANDLER,
        tests=["TestWithdrawal_ProviderCannotDecide"],
    ),
    Case(
        label="rename the balance route",
        file="internal/application/settlement/handler/settlement.handler.go",
        old="\tprovider.GET(\"/balance\", h.Balance)",
        new="\tprovider.GET(\"/balances\", h.Balance)",
        package=SETTLEMENT_HANDLER,
        tests=["TestSettlementProviderRoutes_UseTheScopedProvider"],
    ),
    Case(
        label="decide as account zero instead of the token actor",
        file="internal/application/settlement/handler/settlement.handler.go",
        old="\tres, err := h.service.Decide(c.Request.Context(), p.UserID, id, &req)",
        new="\tres, err := h.service.Decide(c.Request.Context(), p.UserID*0, id, &req)",
        package=SETTLEMENT_HANDLER,
        tests=["TestWithdrawalDecision_RecordsTheTokenActor"],
    ),
    Case(
        label="stop providing the provider-facing balance port",
        file="internal/application/settlement/module.go",
        old="\t\tservice.NewProviderBalanceGateway,",
        new="\t\t// service.NewProviderBalanceGateway,",
        package=SETTLEMENT_ROOT,
        tests=["TestModule_BuildsGraph"],
    ),
    Case(
        label="serve a zero balance on the provider profile",
        file="internal/application/provider/service/provider.service.go",
        old="\t\tBalance:          *balance,",
        new="\t\tBalance:          dto.ProviderBalance{Available: balance.Available, Currency: \"IDR\"},",
        package=PROVIDER,
        tests=["TestProviderMe_ReturnsTheMembershipProvider"],
    ),
    Case(
        label="credit a provider earning with no hold",
        file="internal/application/wallet/service/wallet.service.go",
        old="\tat := time.Now().UTC().Add(s.cfg.Marketplace.ProviderHold)\n\treturn &at",
        new="\treturn nil",
        package=WALLET,
        tests=["TestWalletCredit_WritesHeldEarning"],
    ),
    Case(
        label="rename the withdrawal amount column without its writer",
        file="internal/application/settlement/entity/withdrawal.entity.go",
        old="\tAmount      int64            `json:\"amount\" gorm:\"not null\"`",
        new="\tAmount      int64            `json:\"amount\" gorm:\"column:amount_cents;not null\"`",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalRepository_EveryColumnHasAWriter"],
    ),
    Case(
        label="rename the claim entry column without its writer",
        file="internal/application/settlement/entity/withdrawal.entity.go",
        old="\tLedgerEntryID uint `json:\"ledger_entry_id\" gorm:\"not null;uniqueIndex\"`",
        new="\tLedgerEntryID uint `json:\"ledger_entry_id\" gorm:\"column:ledger_id;not null;uniqueIndex\"`",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalClaimRepository_EveryColumnHasAWriter"],
    ),
    Case(
        label="let a pending provider withdraw",
        file="internal/application/provider/entity/provider.entity.go",
        old="\treturn p.Status == ProviderStatusApproved && !p.SettlementFrozen",
        new="\treturn true",
        package=PROVIDER,
        tests=["TestProviderWithdrawable_PendingBlocked"],
    ),
    Case(
        label="make the settlement withdrawable gate unconditional",
        file="internal/application/settlement/service/provider.gateway.go",
        old="\tif !provider.Withdrawable() {",
        new="\tif !provider.Withdrawable() && false {",
        package=SETTLEMENT,
        tests=["TestWithdrawableGate_MapsTheProviderPredicate"],
    ),
    Case(
        label="accept a key outside the published window",
        file="internal/pkg/idempotency/key.pkg.go",
        old="\treturn key, length >= MinKeyLength && length <= MaxKeyLength",
        new="\t_ = length\n\treturn key, true",
        package="./internal/pkg/idempotency/",
        tests=["TestKey_TrimsAndBounds", "TestValidate_RefusesOutsideWindow"],
    ),
    Case(
        label="leak the duplicate key instead of the repeated-key sentinel",
        file="internal/application/settlement/repository/withdrawal.repo.go",
        old="\t\t\treturn ErrWithdrawalKeyTaken",
        new="\t\t\treturn err",
        package=SETTLEMENT_REPO,
        tests=["TestWithdrawalRepository_KeyCollisionReportsItsSentinel"],
    ),
    Case(
        label="answer a lost claim race as an internal error",
        file="internal/application/settlement/service/settlement.service.go",
        old="\tcase errors.Is(err, repository.ErrWithdrawalClaimTaken):",
        new="\tcase false:",
        package=SETTLEMENT,
        tests=["TestWithdrawal_LostClaimRaceAnswersBlocked"],
    ),
    Case(
        label="answer a lost decision race as a conflict",
        file="internal/application/settlement/service/settlement.service.go",
        old="\t\tif stored.Status == target {",
        new="\t\tif false {",
        package=SETTLEMENT,
        tests=["TestWithdrawal_DecisionLostRaceAnswersTheStoredDecision"],
    ),
    Case(
        label="pay the newest earning before the oldest",
        file="internal/application/settlement/service/balance.go",
        old="\t\t\treturn a.AvailableAt.Before(*b.AvailableAt)",
        new="\t\t\treturn b.AvailableAt.Before(*a.AvailableAt)",
        package=SETTLEMENT,
        tests=["TestWithdrawal_ClaimsOldestEarningFirst"],
    ),
    Case(
        label="leave a reversal that arrives before its earning unpaired",
        file="internal/application/settlement/service/balance.go",
        old=(
            "\t\tnet := entry.Amount\n"
            "\t\tfor _, reversal := range reversals[referenceOf(entry)] {\n"
            "\t\t\tnet += reversal.Amount"
        ),
        new=(
            "\t\tnet := entry.Amount\n"
            "\t\tfor _, reversal := range reversals[referenceOf(entry)] {\n"
            "\t\t\tif reversal.ID < entry.ID {\n"
            "\t\t\t\tcontinue\n"
            "\t\t\t}\n"
            "\t\t\tnet += reversal.Amount"
        ),
        package=SETTLEMENT,
        tests=["TestProviderBalance_ReversalPairsRegardlessOfOrder"],
    ),
]
