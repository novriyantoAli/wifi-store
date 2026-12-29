# Tasks: Provider Marketplace and Captive Checkout

- **Jira feature**: Unassigned (package directory chosen by the product owner)
- **Requirements**: [requirements.md](requirements.md)
- **API contract**: [api-contract.md](api-contract.md) — Required
- **Design**: [design.md](design.md)
- **Requirements revision**: 2
- **Contract revision**: 19
- **Design revision**: 12
- **Requirements status**: Approved
- **Contract status**: Approved
- **Design status**: Approved
- **Status**: Approved
- **Tracker**: GitHub Issues of `novriyantoAli/wifi-store`, label `wifi-2`: #26, #27, #28, #29, #30, #31, #32, #33, #34, #35, #36, #37, #38, #39, #40 (one issue per task, blocking edges as native dependencies)

## Execution Rules

- Implement only the requirement and acceptance IDs assigned to the task.
- Stop when requirements, design, ADRs, diagrams, or existing contracts contradict.
- One acceptance criterion has exactly one primary evidence owner.
- Required verification is never optional.
- A task is complete only after recording actual verification evidence.
- Provisional defaults from `requirements.md` are confirmed before the task that uses them starts.

## Coverage

Every acceptance criterion appears once. The foundation task recorded its verification in `E-01`,
`T-001` in `E-02`, `T-002` in `E-03`, `T-004` in `E-04`, `T-003` in `E-05`–`E-06`, `T-006` in
`E-08` (its review rounds in `E-08`'s two commits), `T-007` in `E-09` with its review rounds in
`E-10`–`E-18`, `T-008` in `E-19`, `T-009` in `E-20` with its review rounds in `E-21`–`E-22`,
`T-010` in `E-23` with its review round in `E-24`, `T-005` in `E-26` with its review round in
`E-27`, and `T-013` in `E-28`; `T-012`'s manual template walk is `E-25` and the acceptance criteria
it exercises stay owned by `T-003`, `T-006`, `T-007`, and `T-008`; every acceptance criterion now
carries its owner's evidence.
| Acceptance criterion | Contract operation | Evidence owner | Jira task | Verification | Evidence record |
|---|---|---|---|---|---|
| `AC-PROV-001` | API-PROV-001 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderApply_CreatesPending, TestProviderApply_SecondApplicationConflicts | E-02 |
| `AC-PROV-002` | API-STORE-001, API-ORDER-001 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | Storefront half: TestStorefront_UnapprovedProviderIsNotFound (`E-05`). Checkout half: TestCheckout_UnapprovedProviderRejected (`E-09`) is `T-007`'s | `E-05`, `E-09` |
| `AC-PROV-003` | API-PROV-003 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderDecision_GrantsProviderRole | E-02 |
| `AC-PROV-004` | API-PROV-001 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderApply_BankHolderMismatchRejected | E-02 |
| `AC-PROV-005` | API-PROV-003 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderDecision_RejectRecordsReason | E-02 |
| `AC-PROV-006` | API-SETTLE-002 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | The rule is proved at the provider seam (`TestProviderWithdrawable_PendingBlocked` (`E-21`)); TestWithdrawal_UnapprovedProviderBlocked (`E-20`) proves the settlement request propagates the port's refusal | `E-20`, `E-21` |
| `AC-PROV-007` | API-PROV-004, API-ORDER-001 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderSwitches_SalesSuspendedBlocksCheckout | E-02 |
| `AC-PROV-008` | API-PROV-004 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderSwitches_SuspendedProviderStillProvisions | E-02 |
| `AC-PROV-009` | API-PROV-004, API-SETTLE-002 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderSwitches_FrozenSettlementBlocksWithdrawal | E-02 |
| `AC-PROV-010` | API-PROV-004 | `T-001` | [#27](https://github.com/novriyantoAli/wifi-store/issues/27) | TestProviderSwitches_Independent | E-02 |
| `AC-PROV-011` | API-PROV-005 | `T-002` | [#29](https://github.com/novriyantoAli/wifi-store/issues/29) | TestProviderScope_CrossProviderForbidden | `E-03` |
| `AC-PROV-012` | API-PROV-005 | `T-002` | [#29](https://github.com/novriyantoAli/wifi-store/issues/29) | TestProviderScope_MissingMembershipForbidden | `E-03` |
| `AC-PROV-013` | API-PROV-003, API-SETTLE-004, API-CATALOG-001, API-CATALOG-002 | `T-002` | [#29](https://github.com/novriyantoAli/wifi-store/issues/29) | TestProviderScope_ProviderCannotDecide | `E-03` |
| `AC-CATALOG-001` | API-CATALOG-001, API-CATALOG-002 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestProductCreate_RequiresDeclaredFacts | `E-05` |
| `AC-CATALOG-002` | API-CATALOG-002 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestProductPublish_RequiresApprovedProvider | `E-05` |
| `AC-CATALOG-003` | API-CATALOG-002 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | Storefront half: TestProductArchive_HidesFromStorefront (`E-05`), TestProductStatus_OnlyListedTransitions (`E-05`). An accepted Order survives its Product being archived: TestCheckout_ReplayAfterProductArchived (`E-09`) | `E-05`, `E-09` |
| `AC-CATALOG-004` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_UnknownProductNotFound | `E-09` |
| `AC-CATALOG-005` | API-CATALOG-003, API-STORE-001 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestPrice_ProviderMarginDefault (`E-05`); TestPrice_ProviderMarginChangeRepricesTheStorefront (`E-06`) | `E-05`, `E-06` |
| `AC-CATALOG-006` | API-CATALOG-004 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestPrice_ProductOverrideWins, TestProductUpdate_KeepsAdminMarginOverride, TestCatalogRepository_UpdateKeepsAdminMargin | `E-05` |
| `AC-CATALOG-007` | API-CATALOG-003, API-CATALOG-004 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestMargin_RejectsOutOfBounds | `E-05` |
| `AC-CATALOG-008` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestOrder_SnapshotUnaffectedByPriceChange | `E-09` |
| `AC-CATALOG-009` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_ChargesDisplayedFinalPrice | `E-09` |
| `AC-CATALOG-010` | API-CATALOG-002, API-CATALOG-004 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestMargin_ProviderRoleForbidden (`E-05`); TestCatalogUpdate_ProviderMarginIsForbidden (`E-06`), TestCatalogUpdate_ProviderMarginForbiddenEndToEnd (`E-06`); TestCatalogCreate_ProviderMarginIsForbidden (`E-07`) | `E-05`, `E-06`, `E-07` |
| `AC-STORE-001` | API-STORE-001 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestStorefront_ListsPublishedProducts | `E-05` |
| `AC-STORE-002` | API-STORE-001 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestStorefront_UnapprovedProviderIsNotFound | `E-05` |
| `AC-STORE-003` | API-STORE-001 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestStorefront_OmitsPrivateFields | `E-05` |
| `AC-STORE-004` | API-STORE-001 | `T-003` | [#30](https://github.com/novriyantoAli/wifi-store/issues/30) | TestStorefront_SalesSuspendedNotPurchasable | `E-05` |
| `AC-STORE-005` | API-STORE-002 | `T-006` | [#31](https://github.com/novriyantoAli/wifi-store/issues/31) | TestCaptiveSession_Create | `E-08` |
| `AC-STORE-006` | API-STORE-002 | `T-006` | [#31](https://github.com/novriyantoAli/wifi-store/issues/31) | TestPortalRuntime_ClassifiedFromUserAgent | `E-08` |
| `AC-STORE-007` | API-STORE-002, API-ORDER-001 | `T-006` | [#31](https://github.com/novriyantoAli/wifi-store/issues/31) | TestCaptiveSession_ExpiredRejectsCheckout (`E-08`), TestCaptiveSession_CheckoutRejectsAnotherProvidersSession (`E-08`). The "nothing is debited" half: TestCheckout_ExpiredSessionLeavesNoOrder (`E-09`) | `E-08`, `E-09` |
| `AC-STORE-008` | API-STORE-004 | `T-006` | [#31](https://github.com/novriyantoAli/wifi-store/issues/31) | TestRebind_BudgetExhausted | `E-08` |
| `AC-STORE-009` | API-STORE-002 | `T-006` | [#31](https://github.com/novriyantoAli/wifi-store/issues/31) | TestCaptiveSession_DoesNotEchoClientValues | `E-08` |
| `AC-STORE-010` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_FromPortalTokenWithoutApp | `E-10` |
| `AC-STORE-011` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_AfterPortalRegistration | `E-10` |
| `AC-STORE-012` | API-ORDER-001, API-STORE-003 | `T-006` | [#31](https://github.com/novriyantoAli/wifi-store/issues/31) | Portal half: TestCheckout_IgnoresCookies (`E-08`). The `API-ORDER-001` half: TestCheckout_FromPortalTokenWithoutApp (`E-10`) sends no cookie and completes checkout; `T-012` repeats the whole criterion end to end | `E-08`, `E-10` |
| `AC-WALLET-001` | API-WALLET-001 | `T-004` | [#28](https://github.com/novriyantoAli/wifi-store/issues/28) | TestLedger_BalanceIsSumOfEntries | `E-04` |
| `AC-WALLET-002` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_InsufficientBalanceWritesNothing (`E-04`); TestCheckout_InsufficientBalanceReturns402 (`E-10`) | `E-04`, `E-10` |
| `AC-WALLET-003` | API-WALLET-001 | `T-004` | [#28](https://github.com/novriyantoAli/wifi-store/issues/28) | TestWallet_OtherAccountNotFound, TestWallet_GetUsesPrincipalAccount | `E-04` |
| `AC-WALLET-004` | API-WALLET-001 | `T-013` | [#38](https://github.com/novriyantoAli/wifi-store/issues/38) | TestWallet_DebitConcurrentPostgres | `E-28` |
| `AC-WALLET-005` | API-WALLET-002, API-WALLET-003 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTopUpRequest_ReturnsLocalQr | `E-26` |
| `AC-WALLET-006` | API-WALLET-004 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTripayCallback_RejectsBadSignature | `E-26` |
| `AC-WALLET-007` | API-WALLET-004 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTripayCallback_UnknownReference | `E-26` |
| `AC-WALLET-008` | API-WALLET-004 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTripayCallback_DuplicateCreditsOnce | `E-26` |
| `AC-WALLET-009` | API-WALLET-004 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTripayCallback_AmountMismatch | `E-26` |
| `AC-WALLET-010` | API-WALLET-004 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTripayCallback_ExpiredTopUp | `E-26` |
| `AC-WALLET-011` | API-WALLET-002 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestTopUpRequest_Bounds | `E-26` |
| `AC-WALLET-012` | API-WALLET-005 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestManualTopUp_RecordsActor | `E-26` |
| `AC-WALLET-013` | API-WALLET-006 | `T-005` | [#32](https://github.com/novriyantoAli/wifi-store/issues/32) | TestWalletAdjust_CapAppliesToCustomerService | `E-26` |
| `AC-WALLET-014` | API-WALLET-001, API-WALLET-006 | `T-004` | [#28](https://github.com/novriyantoAli/wifi-store/issues/28) | TestWallet_NoSensitiveFields (`E-04`), TestLedger_WriteLogCarriesNoSensitiveFields (`E-04`), TestWalletCSMoney_HTTPContract (`E-26`), TestWalletAdjust_CapAppliesToCustomerService (`E-26`) | `E-04`, `E-26` |
| `AC-ORDER-001` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_CreatesPaidOrderAndSingleDebit | `E-09` |
| `AC-ORDER-002` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_RequiresAccessToken (`E-09`), TestOrderRoutes_AreOnTheAuthenticatedGroup (`E-10`) | `E-09`, `E-10` |
| `AC-ORDER-003` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_IdempotentReplay (`E-09`), TestCheckout_LostKeyRaceResolvesTheStoredOrder (`E-10`) | `E-09`, `E-10` |
| `AC-ORDER-004` | API-ORDER-001 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCheckout_IdempotencyConflict (`E-09`), TestCheckout_LostKeyRaceResolvesTheStoredOrder (`E-10`) | `E-09`, `E-10` |
| `AC-ORDER-005` | API-ORDER-001 | `T-013` | [#38](https://github.com/novriyantoAli/wifi-store/issues/38) | TestCheckout_ConcurrentIdempotencyPostgres | `E-28` |
| `AC-ORDER-006` | API-ORDER-001 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestCheckout_CredentialStoredEncrypted | `E-19` |
| `AC-ORDER-007` | API-ORDER-001 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestCheckout_GrpcAdapterReturnsActive | `E-19` |
| `AC-ORDER-008` | API-ORDER-001, API-STORE-003 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestCheckout_PullAdapterReturnsProvisioning | `E-19` |
| `AC-ORDER-009` | API-PROV-006, API-PROV-007 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestProvisioning_RetryReusesCredential | `E-19` |
| `AC-ORDER-010` | API-PROV-007 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestProvisioning_DefinitiveRejectionRefundsOnce | `E-19` |
| `AC-ORDER-011` | API-ORDER-001 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestProvisioning_TimeoutKeepsOrderProvisioning | `E-19` |
| `AC-ORDER-012` | API-ORDER-003 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestProvisioning_RetryWindowExhausted | `E-19` |
| `AC-ORDER-013` | API-ORDER-002 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCancel_BeforeDispatchRefunds (`E-09`) | `E-09`, `E-10` |
| `AC-ORDER-014` | API-ORDER-002 | `T-007` | [#33](https://github.com/novriyantoAli/wifi-store/issues/33) | TestCancel_AfterDispatchConflicts (`E-09`), TestCancel_LostRaceToDispatchConflicts (`E-11`), TestCancel_LostRaceAnswersFromStoredRow (`E-12`) | `E-09`, `E-11`, `E-12` |
| `AC-ORDER-015` | API-STORE-003 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestSessionStatus_CredentialOnlyForOwningSession, TestSessionStatus_ProjectsTheOrderAndCredential | `E-19` |
| `AC-ORDER-016` | API-STORE-004, API-PROV-007 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestRebind_UpdatesCredentialBinding, TestRebind_ReopensAnAnsweredPullCredential, TestRebind_RecordsTheNewCredentialBinding, TestRebind_CredentialFailureRollsBackTheBudget | `E-19` |
| `AC-ORDER-017` | API-STORE-003 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestSessionStatus_NoCredentialBeforeActive | `E-19` |
| `AC-ORDER-018` | API-ORDER-003 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestOrder_ExpiresAfterActivePeriod | `E-19` |
| `AC-ORDER-019` | API-ORDER-003, API-ORDER-004, API-CS-001 | `T-010` | [#37](https://github.com/novriyantoAli/wifi-store/issues/37) | TestOrderTimeline_VisibleToOwnerAndCustomerService | `E-23` |
| `AC-ORDER-020` | API-ORDER-003, API-CS-001 | `T-008` | [#34](https://github.com/novriyantoAli/wifi-store/issues/34) | TestLogs_CarryNoCredentialOrAdapterSecret | `E-19` |
| `AC-SETTLE-001` | API-SETTLE-001 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestProviderBalance_CreditsBasePriceOnly | `E-20` |
| `AC-SETTLE-002` | API-SETTLE-001 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestProviderBalance_PendingUntilAccepted | `E-20` |
| `AC-SETTLE-003` | API-SETTLE-001 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestProviderBalance_NoEntryOnRejection | `E-20` |
| `AC-SETTLE-004` | API-CS-002 | `T-010` | [#37](https://github.com/novriyantoAli/wifi-store/issues/37) | TestOrderRefund_WritesReversalEntry | `E-23` |
| `AC-SETTLE-005` | API-SETTLE-002, API-SETTLE-003 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestWithdrawal_RequestWithinPolicy | `E-20` |
| `AC-SETTLE-006` | API-SETTLE-002 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestWithdrawal_HoldAndThresholdBlock | `E-20` |
| `AC-SETTLE-007` | API-SETTLE-002 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestWithdrawal_NegativeBalanceBlocked | `E-20` |
| `AC-SETTLE-008` | API-SETTLE-004 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestWithdrawal_ProviderCannotDecide | `E-20` |
| `AC-SETTLE-009` | API-SETTLE-004 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestWithdrawal_DecisionRecordsActor | `E-20` |
| `AC-SETTLE-010` | API-SETTLE-002 | `T-013` | [#38](https://github.com/novriyantoAli/wifi-store/issues/38) | TestWithdrawal_ConcurrentClaimsPostgres | `E-28` |
| `AC-SETTLE-011` | API-SETTLE-001 | `T-009` | [#36](https://github.com/novriyantoAli/wifi-store/issues/36) | TestProviderBalance_ClaimedIsNotAvailable | `E-20` |

## Evidence Log

Nothing had been run when this package was written. Each completed task appends one row here with
the command, the commit, and the observed result; a task that runs more than one round therefore
owns more than one row (`T-003` has `E-05` and `E-06`).

| ID | Command | Commit | Observed result |
|---|---|---|---|
| `E-01` | `make build`, `go vet ./...`, `make swagger-gen`, `go test ./...`, `make lint`; then booted `./bin/vibe-ddd-golang` against PostgreSQL with `database.sync: false` | `c2c3286` | build ok; vet silent; lint `0 issues`; all packages `ok` (incl. `secretbox`, `config`, `enum`, `test/integration`); Swagger regenerated showing the five new codes and no route drift; booted API: `/healthz` `200`, public `POST /api/v1/auth/register` (empty body) `400 INVALID_PAYLOAD` without a bearer token, protected `GET /api/v1/users` `401 UNAUTHORIZED`, and `/swagger/doc.json` lists `INSUFFICIENT_BALANCE`, `CAPTIVE_SESSION_EXPIRED`, `PRODUCT_UNAVAILABLE`, `PROVISIONING_REJECTED`, `SETTLEMENT_BLOCKED` |
| `E-02` | `go test -race ./internal/application/provider/...`, `go test -race ./...`, `go vet ./...`, `make build`, `make lint`, `make swagger-gen`, `make migrate-diff NAME=add_provider_aggregate`, `make migrate-apply`, `make migrate-rollback` then regenerate/reapply, `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh` | `ce4e014` | provider package `ok`; full suite `ok` (incl. `test/integration`); vet silent; build ok; lint `0 issues`; Swagger lists the four provider operations; migration `20261224040157_add_provider_aggregate` applies and rolls back cleanly and status shows 3 applied / 0 pending; repo-map and agentic-docs checks pass |

| `E-03` | `go test -race ./internal/pkg/middleware/... ./internal/application/provider/... ./internal/server/api/`, `go test ./...`, `go vet ./...`, `make build`, `make lint`, `make swagger-gen`, `bash scripts/swagger-drift-check.sh`, `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh`, `bash scripts/spec-tasks-check.sh` | `579d98d` | middleware `ok` (`TestRequireRole_*`, `TestProviderScope_*`), provider package/handler/service `ok`, api `ok` (`TestProviderScope_ProviderCannotDecide`, `TestAdminGroup_RejectsStaffRoles`, `TestProviderGroup_RejectsProviderRoleWithoutMembership`, `TestSetupRoutes_ProviderProfileIsGated`), full suite `ok` incl. `test/integration`; vet silent; build ok; lint `0 issues`; Swagger shows `GET /provider/me` with no drift; `make check` passes |

| `E-04` | `go test -race ./internal/application/wallet/...`, `go test -race ./...`, `go vet ./...`, `make build`, `make lint`, `make swagger-gen`, `make migrate-diff NAME=add_wallet_ledger`, `make migrate-apply`, `make migrate-rollback` then reapply, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh`, `bash scripts/swagger-drift-check.sh` | `374ec6b` | wallet package/handler/repository/service `ok` under `-race` (`TestLedger_BalanceIsSumOfEntries`, `TestLedger_WriteLogCarriesNoSensitiveFields`, `TestCheckout_InsufficientBalanceWritesNothing`, `TestWallet_OtherAccountNotFound`, `TestWallet_NoSensitiveFields`); full suite `ok` under `-race` incl. `test/integration`; vet silent; build ok; lint `0 issues`; Swagger shows `GET /wallet` with no drift; migration `20261224141145_add_wallet_ledger` applies, rolls back, and reapplies cleanly and status shows 4 applied / 0 pending; `make check` passes |

| `E-05` | `go test -race ./internal/application/catalog/...`, `go test -race ./...`, `go vet ./...`, `make build`, `make lint`, `make swagger-gen`, `make migrate-diff NAME=add_product_catalog`, `make migrate-apply`, `make migrate-rollback` then reapply, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh`, `bash scripts/swagger-drift-check.sh`; booted `./bin/vibe-ddd-golang` against PostgreSQL with `database.sync: false` | `10e98fb` | catalog handler, repository, and service `ok` under `-race` (`TestProductCreate_RequiresDeclaredFacts`, `TestProductPublish_RequiresApprovedProvider`, `TestProductArchive_HidesFromStorefront`, `TestPrice_ProviderMarginDefault`, `TestPrice_ProductOverrideWins`, `TestMargin_RejectsOutOfBounds`, `TestStorefront_ListsPublishedProducts`, `TestStorefront_UnapprovedProviderIsNotFound`, `TestStorefront_OmitsPrivateFields`, `TestStorefront_SalesSuspendedNotPurchasable`, and after the review fixes `TestCatalogRepository_CreateAndGet`, `TestCatalogRepository_GetByProviderAndIDScopesRead`, `TestCatalogRepository_ListPublishedByProvider`, `TestCatalogRepository_UpdateKeepsAdminMargin`, `TestCatalogRepository_UpdateMarginOverrideKeepsDeclaredFacts`, `TestProductUpdate_KeepsAdminMarginOverride`, `TestProductStatus_OnlyListedTransitions`, `TestCatalogRepository_UpdateStatusOnlyKeepsFacts`, `TestProviderDecision_KeepsMargin`); the Storefront margin route refuses a `provider` Role (`TestMargin_ProviderRoleForbidden` in `internal/server/api`); full suite `ok` under `-race` (incl. `test/integration`); vet silent; build ok; lint `0 issues`; Swagger lists `POST /provider/products`, `PATCH /provider/products/{id}`, `PATCH /admin/providers/{id}/margin`, `PATCH /admin/products/{id}/margin`, and `GET /storefront/{provider_key}` with no drift; migration `20261224213250_add_product_catalog` (products table with jsonb `specifications`) applies, rolls back, and reapplies cleanly and status shows 5 applied / 0 pending; `make check` passes; booted API: `/healthz` `200`, public Storefront `404 NOT_FOUND` and protected catalog routes `401 UNAUTHORIZED` without a token |
| `E-06` | `go build ./...`, `go vet ./...`, `gofmt -l internal/`, `go test ./...`, `go test -race ./...`, `make build`, `golangci-lint run`, `make swagger-gen`, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh`, `bash scripts/swagger-drift-check.sh` | `2ba355b` | build ok; vet silent; gofmt reports nothing; full suite `ok` with and without `-race`; Swagger regenerated so `PATCH /provider/products/{id}` documents `403` (Admin margin) and `409` (lost update) with no drift; new proofs: `TestCatalogUpdate_ProviderMarginIsForbidden` and `TestCatalogUpdate_ProviderMarginForbiddenEndToEnd` (`403`, nothing stored, a fact still applies), `TestProductUpdate_LostStatusRaceIsConflict` (`409`), `TestCatalogRepository_DeletingTheProductReportsGone` and `TestProviderRepository_DeletingTheProviderReportsGone` (`404`), `TestCatalogRepository_RepeatingTheStatusIsANoOp`, `TestCatalogRepository_RepeatingTheMarginIsANoOp`, and `TestProviderRepository_RewritingTheSameSwitchesIsANoOp` (a repeated write is a no-op), `TestPrice_ProviderMarginChangeRepricesTheStorefront` (API-CATALOG-003 reprices only the Products without an override); lint `0 issues`; `make check` passes. Not run here: the migration and booted-API probes `E-05` records, which this round does not change |
| `E-07` | `go build ./...`, `go vet ./...`, `gofmt -l internal/`, `go test ./...`, `go test -race ./...`, `make build`, `golangci-lint run`, `make swagger-gen`, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh`, `bash scripts/swagger-drift-check.sh` | `6eadfe3` | build ok; vet silent; gofmt reports nothing; full suite `ok` with and without `-race`; lint `0 issues`; Swagger regenerated (the `403` description and `409` are unchanged in shape); new proofs: `TestCatalogRepository_FactsWithALostStatusRaceReportTheRace` (a rename carried with a lost publish is `409` and the rename is not stored), `TestProductUpdate_DeletedProductIsNotFound` (`404`), `TestCatalogCreate_ProviderMarginIsForbidden` (`403` on the create route); `make check` passes. Not run here: the migration and booted-API probes `E-05` records |
| `E-08` | `go build ./...`, `go vet ./...`, `gofmt -l internal/`, `go test ./internal/application/store/... ./internal/pkg/portals/...`, `go test -race -count=1 ./...`, `make verify`, `make swagger-gen`, `make migrate-apply`, `bash scripts/migration-drift-check.sh`, `bash scripts/spec-tasks-check.sh` | `3b043d1` | store and portals `ok`; full suite `ok` under `-race` incl. `test/integration`; vet silent; gofmt clean; lint `0 issues`; `make check` passes; Swagger regenerated so `provider_key` documents the NOT_FOUND rule with no drift; `make migrate-apply` reports last applied `20261226041806` and no pending migrations; migration-drift-check reports the committed migrations match the registered entities. Proofs: `TestCaptiveSession_Create`, `TestPortalRuntime_ClassifiedFromUserAgent`, `TestCaptiveSession_ExpiredRejectsCheckout`, `TestCaptiveSession_CheckoutRejectsAnotherProvidersSession`, `TestRebind_BudgetExhausted`, `TestCaptiveSession_DoesNotEchoClientValues`, `TestCheckout_IgnoresCookies`, `TestCaptiveSession_NoResponseIsStored`, `TestCaptiveSessionCreate_ShortKeyIsNotFound`, `TestCaptiveSessionRepository_RebindIncrementsOnce`, `TestRebindMiss_AnswersFromTheRow`. The AC-STORE-007 and AC-STORE-012 halves that need `order.Checkout` are `T-007`'s; PostgreSQL atomicity for the re-bind is not in `T-013`'s list. Both are recorded in `T-006`'s `Deviations` |
| `E-09` | `go test ./internal/application/order/...`, `make verify`, `make swagger-gen`, `make migrate-diff NAME=add_orders`, `make migrate-apply`, `make check-migrations` | `f4e54c4` | order, handler, repository, and service `ok`; `make verify` clean under the lint config in force at that commit; Swagger regenerated so `POST /orders` documented `201`/`200`/`400`/`401`/`402`/`404`/`409`/`410` with the required `Idempotency-Key` header and `POST /orders/{id}/cancel` documented `200`/`400`/`401`/`404`/`409`, with no drift; `make migrate-diff NAME=add_orders` generated `20261226062306_add_orders` against the configured PostgreSQL, `make migrate-apply` applied it, and `make check-migrations` reported no changes. Each proof has a mutant that turns it red in the current tree: writing `provisioning` instead of `paid` -> `TestCheckout_CreatesPaidOrderAndSingleDebit`; dropping the replay flag -> `TestCheckout_IdempotentReplay`; letting any intent match -> `TestCheckout_IdempotencyConflict`; answering a Product read failure as internal -> `TestCheckout_UnknownProductNotFound`; checking availability on the replay path -> `TestCheckout_ReplayAfterProductArchived`; dropping the Provider gate -> `TestCheckout_UnapprovedProviderRejected`; debiting the base price -> `TestCheckout_ChargesDisplayedFinalPrice`; rendering the live price instead of the snapshot -> `TestOrder_SnapshotUnaffectedByPriceChange`; dropping the session gate -> `TestCheckout_ExpiredSessionLeavesNoOrder`; never refusing a shortfall -> `TestCheckout_InsufficientBalanceLeavesNoOrder`; continuing without a principal -> `TestCheckout_RequiresAccessToken`; cancelling without the refund -> `TestCancel_BeforeDispatchRefunds`; answering every stored row as a repeat -> `TestCancel_AfterDispatchConflicts`; answering a repeat with `refunded: true` -> `TestCancel_IsIdempotent`; dropping the service from the module -> `TestModule_BuildsGraph`; not mounting the order routes -> `TestSetupRoutes_MountsEveryDomain`. Proofs: `TestCheckout_CreatesPaidOrderAndSingleDebit`, `TestCheckout_IdempotentReplay`, `TestCheckout_IdempotencyConflict`, `TestCheckout_UnknownProductNotFound`, `TestCheckout_ReplayAfterProductArchived`, `TestCheckout_UnapprovedProviderRejected`, `TestCheckout_ChargesDisplayedFinalPrice`, `TestOrder_SnapshotUnaffectedByPriceChange`, `TestCheckout_ExpiredSessionLeavesNoOrder`, `TestCheckout_InsufficientBalanceLeavesNoOrder`, `TestCheckout_RequiresAccessToken`, `TestCancel_BeforeDispatchRefunds`, `TestCancel_AfterDispatchConflicts`, `TestCancel_IsIdempotent`, `TestModule_BuildsGraph`, `TestSetupRoutes_MountsEveryDomain` |
| `E-10` | `go test ./internal/application/order/...`, `go test ./test/integration/...`, `make verify`, `make swagger-gen`, `make migrate-diff NAME=add_orders`, `make migrate-apply`, `make check-migrations` | `e17d4b3`, `941bc34`, `0446ac3`, `a8068f4`, `20644d7`, `0c40c17`, `f3fd679`, `cdca2d0`, `9548edd`, `597104f`, `51876bc`, `6ef2082`, `8c30c60` | First review round, which closes at `8c30c60`; the strict lint config arrives at `20644d7`: order and integration packages `ok`; by the click that closed the round `make verify` was clean (gofmt silent, vet silent, lint `0 issues`, full suite `ok` under `-race` incl. `test/integration`, `make check` passes); Swagger regenerated with no drift; the `add_orders` migration regenerated as `20261226110506_add_orders` without `failure_kind` and applied, `make check-migrations` reports no changes. Each new proof has a mutant that turns it red in the current tree: never refusing a shortfall -> `TestCheckout_InsufficientBalanceReturns402`; requiring a device header -> `TestCheckout_FromPortalTokenWithoutApp`; binding the Order to another Account -> `TestCheckout_AfterPortalRegistration`; deleting the lost-key resolution -> `TestCheckout_LostKeyRaceResolvesTheStoredOrder`; reading the session before the Product -> `TestCheckout_RefusalsFollowContractPrecedence`; mounting the order routes on `public` -> `TestOrderRoutes_AreOnTheAuthenticatedGroup`; letting an anonymous request through -> `TestProtectedRoutesRejectAnonymous`; re-reading the Order after the cancel commits -> `TestCancel_AnswersFromCommittedFacts`; reversing nothing when the checkout entry is missing -> `TestWalletRefund_WithoutCheckoutEntryWritesNothing`. Proofs: `TestCheckout_InsufficientBalanceReturns402`, `TestCheckout_FromPortalTokenWithoutApp`, `TestCheckout_AfterPortalRegistration`, `TestCheckout_LostKeyRaceResolvesTheStoredOrder`, `TestCheckout_RefusalsFollowContractPrecedence`, `TestOrderRoutes_AreOnTheAuthenticatedGroup`, `TestProtectedRoutesRejectAnonymous`, `TestCancel_AnswersFromCommittedFacts`, `TestWalletRefund_WithoutCheckoutEntryWritesNothing` (this round's `TestCancel_LostRaceAnswersFromStoredRow` is rewritten by the third round, which owns it in `E-12`) |
| `E-11` | `go test ./internal/application/order/... ./internal/application/wallet/... ./internal/pkg/db/`, `make verify`, `make check` | `4920dd3` | Second review round: order, wallet, and db packages `ok`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, full suite `ok` under `-race` incl. `test/integration`, `make check` passes); the order service double moved to `internal/application/order/ordertest`, so this round adds no domain import to the shared harness. Mutants: answering the repeat with `refunded: true` -> `TestCancel_IsIdempotent`; treating a lost move as a repeat -> `TestCancel_LostRaceToDispatchConflicts`; dropping a column from `DeclaredColumns` -> `TestDeclaredColumns_ReportsEveryColumn`; returning no columns for an unparsable model -> `TestDeclaredColumns_ReportsAnUnparsableModel`. Proofs: `TestCancel_IsIdempotent`, `TestCancel_LostRaceToDispatchConflicts`, `TestDeclaredColumns_ReportsEveryColumn`, `TestDeclaredColumns_ReportsAnUnparsableModel` |
| `E-12` | `go test ./internal/application/order/... ./internal/application/wallet/... ./internal/pkg/db/`, `make verify`, `make check` | `7a62d32`, `c11fbec`, `f4470ff` | Third review round: order, wallet, and db packages `ok`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, full suite `ok` under `-race` incl. `test/integration`, `make check` passes). Mutants: restoring a blanket `409` in the cancel resolver -> `TestCancel_LostRaceAnswersFromStoredRow` (the lost move must answer 200 from the row); answering the repeat with `refunded: true` -> `TestCancel_IsIdempotent`; treating a lost move as a repeat -> `TestCancel_LostRaceToDispatchConflicts`; dropping a column from `DeclaredColumns` -> `TestDeclaredColumns_ReportsEveryColumn`. Proofs: `TestCancel_LostRaceAnswersFromStoredRow`, `TestCancel_LostRaceToDispatchConflicts`, `TestCancel_AfterDispatchConflicts`, `TestDeclaredColumns_ReportsEveryColumn` |
| `E-13` | `bash scripts/spec-tasks-check.sh`, `make check` | `43d874e` | Fourth review round, records only: no code, test, migration, or generated Swagger changed, so this row makes no mutant claim. `E-10` now names the state it describes (closure at `8c30c60`, strict lint config at `20644d7`) and the three code commits that carried its proofs; `AC-ORDER-014` points each test at the round that added it (`E-09`/`E-11`/`E-12`); `T-007`'s Result and commit list name `E-12` and the three shipping commits; `API-ORDER-002`'s precedence sentence no longer claims "the Order is read first". `spec-tasks-check` passes, `make check` passes (repo map, spec tasks, glossary, ADR freeze, and Swagger drift all clean). Verified before the fix that three of `E-10`'s four proofs are absent at `20644d7` and that no `TestCancel_LostRace*` exists at `f4e54c4`. |
| `E-14` | `go test ./internal/application/order/...`, `go vet ./...`, `make check` | `36571bc` | Fifth review round: the order packages `ok`, `go vet` silent, `make check` passes (repo map, spec tasks, glossary, accepted-ADR freeze, Swagger drift). This round carries no behaviour change (a repository comment and the columns a re-read selects), so it claims no mutant for the code line. ADR 0009 records what design.md had left implicit: the cancel miss answers two sentinels, the re-read is scoped to the owning Account, a row already in the target state is an error because the caller's transaction carries the refund, and the driver's zero-row disagreement does not apply to a statement that writes the column it filters on. design.md revision 3 prints the transaction checkout commits (Order row, wallet debit under its lock, timeline; the credential is `T-008`'s) and the two sentinels. |
| `E-15` | `go test -race -count=1 ./internal/application/order/... ./test/integration/`, `go vet ./...`, `make check` | `8a50a1c` | Sixth review round: order, handler, repository, and service `ok` under `-race` including `test/integration`; `go vet` silent; `make check` passes. Mutants: dropping the refusal in `answerStoredCancel` (a stored row past paid answered as a repeat) -> `TestCancel_AfterDispatchConflicts` and `TestCancel_LostRaceToDispatchConflicts` red, one rule answering both the read before the transaction and the re-read after a lost move; answering every stored row with the refusal -> `TestCancel_IsIdempotent` and `TestCancel_LostRaceAnswersFromStoredRow` red; disabling the stale read's staging -> both lost-race tests red on the `served` assertion. Proofs: `TestCancel_AfterDispatchConflicts`, `TestCancel_LostRaceToDispatchConflicts`, `TestCancel_LostRaceAnswersFromStoredRow`, `TestCancel_IsIdempotent`. |
| `E-16` | `go test ./...`, `go test -race -count=1 ./internal/testutil/ ./internal/pkg/middleware/ ./internal/application/catalog/... ./internal/application/order/... ./test/integration/`, `go vet ./...`, `golangci-lint run`, `make check` | `4eca86d` | Seventh review round: full suite `ok`; the touched packages `ok` under `-race` including `test/integration`; `go vet` silent; `golangci-lint run` `0 issues`; `make check` passes (repo map with the moved row, glossary with the new mark, accepted-ADR freeze, Swagger drift). The round moves the harness, deletes `OrderStatus.IsValid` and `PriceSnapshot.Currency`, and corrects two glossary entries; no assertion changed except the deleted `Currency` field, so it claims no mutant. Proofs: `TestPrice_SnapshotMatchesTheStorefront`, `TestCheckout_ChargesDisplayedFinalPrice`, `TestOrder_SnapshotUnaffectedByPriceChange`. |
| `E-17` | `go test ./internal/application/order/... ./test/integration/`, `go vet ./...`, `make swagger-gen`, `make check` | `0008b10` | Eighth review round: the order packages and `test/integration` `ok`; `go vet` silent; Swagger regenerated so the two body bounds leave the schema, with no drift; `make check` passes. Mutants: counting the raw `captive_session_id` against the bound -> `TestCheckout_BodyBoundsApplyToTheTrimmedValue` red; counting the raw `reason` -> `TestCancel_ReasonBoundAppliesToTheTrimmedValue` red; dropping the session bound -> `TestCheckout_BodyBoundsApplyToTheTrimmedValue` red. Proofs: those two tests. The same round points `AC-ORDER-002`, `AC-ORDER-003`, and `AC-ORDER-004` at the tests the cited rows name, so no coverage row cites a proof its evidence row never lists. |
| `E-18` | `go test ./internal/application/order/... ./internal/application/wallet/... ./test/integration/`, `go vet ./...`, `make check` | `ad03b6a` | Ninth review round: order, wallet, and integration packages `ok`; `go vet` silent; `make check` passes. Mutant: making `MatchesIntent` answer true for every intent -> `TestCheckout_IdempotencyConflict` red, so the bundled intent carries the same rule the two arguments did. The round also states the persistence table's target-state scope, records the cancel answer's read-time dependency, and gives `AC-WALLET-002` one owner. Proofs: `TestCheckout_IdempotencyConflict`, `TestCheckout_IdempotentReplay`. |
| `E-19` | `go test ./internal/pkg/secretbox/... ./internal/application/provisioning/...`, `go test -race -count=1 ./internal/application/provisioning/... ./internal/application/order/... ./internal/application/store/... ./internal/application/provider/... ./internal/pkg/secretbox/... ./test/integration/`, `python3 scripts/mutant_run.py scripts/t008_mutants.py`, `make verify`, `make swagger-gen`, `make migrate-diff NAME=add_credentials`, `make migrate-diff NAME=add_credential_sweep_indexes`, `make migrate-apply`, `make migrate-rollback` then reapply, `make check-migrations` | `ae7cb11`, `d359b5e`, `cef0d35`, `26068bf`, `6970f4a`, `d6b1ea4` | provisioning, order, store, provider, and secretbox packages `ok` including `test/integration` under `-race`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, every repo check passes); Swagger regenerated with no drift; migrations `20261227064357_add_credentials` and `20261227081423_add_credential_sweep_indexes` apply, roll back, and reapply cleanly, and `make check-migrations` reports no changes. All 26 mutants turned their test red: storing the password unsealed -> `TestCheckout_CredentialStoredEncrypted`; writing `provisioning` instead of the transition's target -> `TestCheckout_GrpcAdapterReturnsActive`; routing a pull Provider through gRPC -> `TestCheckout_PullAdapterReturnsProvisioning`; minting a new username on retry -> `TestProvisioning_RetryReusesCredential`; refusing a rejection from provisioning -> `TestProvisioning_DefinitiveRejectionRefundsOnce`; exhausting the window on the first failure -> `TestProvisioning_TimeoutKeepsOrderProvisioning`; making `MarkExhausted` a no-op -> `TestProvisioning_RetryWindowExhausted`; resolving any session's latest Order -> `TestSessionStatus_CredentialOnlyForOwningSession`; not rewriting the bound MAC -> `TestRebind_UpdatesCredentialBinding`; serving a credential before active -> `TestSessionStatus_NoCredentialBeforeActive`; rendering every stored Order active -> `TestOrder_ExpiresAfterActivePeriod`; logging the ciphertext -> `TestLogs_CarryNoCredentialOrAdapterSecret`; serving answered credentials -> `TestPullScript_RendersTheCommittedDocument`; serving released credentials -> `TestPullScript_OmitsReleasedCredentials`; ordering the document newest first -> `TestPullScript_RendersTheCommittedDocument`; accepting another Order's username -> `TestAcknowledge_UsernameMustBelongToOrder`; reporting every credential already answered -> `TestAcknowledge_AppliedMovesActiveAndIsIdempotent`; acknowledging a released credential -> `TestAcknowledge_CancelledOrderConflicts`; dropping the credential from the store's projection -> `TestSessionStatus_ProjectsTheOrderAndCredential`; re-binding without writing the credential binding -> `TestRebind_RecordsTheNewCredentialBinding`; re-binding a pull credential without reopening it -> `TestRebind_ReopensAnAnsweredPullCredential`; failing checkout after the payment commit -> `TestCheckout_ProvisioningFailureAnswersThePaidOrder`; leaving the retry scheduled after an applied answer -> `TestAcknowledge_AppliedClearsScheduledRetry`; swallowing a failed credential write during re-bind -> `TestRebind_CredentialFailureRollsBackTheBudget`; skipping the redelivery after a re-bind -> `TestRebind_RecordsTheNewCredentialBinding`; leaving a dollar unescaped in the RouterOS document -> `TestPullScript_RendersTheCommittedDocument` |
| `E-20` | `go test ./internal/application/settlement/...`, `go test -race -count=1 ./internal/application/settlement/... ./internal/application/wallet/... ./internal/application/order/... ./internal/application/provider/... ./test/integration/`, `python3 scripts/mutant_run.py scripts/t009_mutants.py`, `make verify`, `make swagger-gen`, `make migrate-diff NAME=add_withdrawals`, `make migrate-apply`, `make migrate-rollback` then reapply, `make check-migrations` | `bf40868` | settlement (package, handler, repository, service), wallet, order, provider, and `test/integration` packages `ok`; the settlement, wallet, order, and provider packages `ok` under `-race`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, the full suite `ok` under `-race`, every repo check passes); Swagger regenerated so `GET /provider/balance`, `POST /provider/withdrawals`, `GET /provider/withdrawals`, and `POST /admin/withdrawals/{id}/decision` appear with no drift; migration `20261227120354_add_withdrawals` applies, rolls back, and reapplies cleanly and `make check-migrations` reports no changes. All 28 mutants turned their test red: crediting the final price -> `TestProviderBalance_CreditsBasePriceOnly`; crediting on a rejection -> `TestProviderBalance_NoEntryOnRejection`; dropping a provisioning Order from pending -> `TestProviderBalance_PendingUntilAccepted`; counting a claimed earning as available -> `TestProviderBalance_ClaimedIsNotAvailable`; claiming or counting a held earning as available, and dropping the threshold -> `TestWithdrawal_HoldAndThresholdBlock`; letting a negative balance withdraw -> `TestWithdrawal_NegativeBalanceBlocked`; skipping the approval/freeze gate -> `TestWithdrawal_UnapprovedProviderBlocked`; reserving a partial amount -> `TestWithdrawal_ReservesWholeEarningsOnly`; reporting a repeat as fresh -> `TestWithdrawal_ReplayedKeyAnswersTheStoredRequest`; answering a reused key with another amount as a replay -> `TestWithdrawal_ReusedKeyWithAnotherAmountConflicts`; recording a withdrawal without its claims -> `TestWithdrawal_RequestWithinPolicy`; dropping the unique claim index -> `TestWithdrawalRepository_ClaimsAreUniqueAndAtomic`; reading every Provider's claims -> `TestWithdrawalRepository_ClaimedEntryIDsScopesByProvider`; answering a decision miss as success -> `TestWithdrawalRepository_DecideAnswersFromTheRow`; releasing no claims -> `TestWithdrawalRepository_ReleaseClaims`; deciding without the actor and re-deciding a stored state -> `TestWithdrawal_DecisionRecordsActor`; accepting a rejection without a reason -> `TestWithdrawal_DecisionRefusesOtherStates`; mounting the decision on the provider group -> `TestWithdrawal_ProviderCannotDecide`; renaming the balance route -> `TestSettlementProviderRoutes_UseTheScopedProvider`; deciding as account zero -> `TestWithdrawalDecision_RecordsTheTokenActor`; dropping the balance port -> `TestModule_BuildsGraph`; serving a zero balance on the profile -> `TestProviderMe_ReturnsTheMembershipProvider`; crediting with no hold -> `TestWalletCredit_WritesHeldEarning`; renaming a withdrawal or claim column -> `TestWithdrawalRepository_EveryColumnHasAWriter` and `TestWithdrawalClaimRepository_EveryColumnHasAWriter` |
| `E-21` | `go test ./internal/application/settlement/... ./internal/pkg/idempotency/ ./internal/application/order/... ./internal/application/provider/... ./internal/application/wallet/...`, `python3 scripts/mutant_run.py scripts/t009_mutants.py`, `make verify`, `make swagger-gen`, `make migrate-rollback`, `make migrate-diff NAME=add_withdrawals`, `make migrate-apply`, `make migrate-rollback` then reapply, `make check-migrations` | `5c299fd`, `f410ddb` | First review round (the fixes and the docs commit that closes it are this row). settlement, wallet, order, provider, and idempotency packages `ok`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, the full suite `ok` under `-race`, every repo check passes); Swagger regenerated with no drift; migration `20261227172221_add_withdrawals` (regenerated with the claim's `created_at`) applies, rolls back, reapplies, and `make check-migrations` reports no changes. The round adds six mutants, all red: letting a pending Provider withdraw -> `TestProviderWithdrawable_PendingBlocked`; making the settlement withdrawable gate unconditional -> `TestWithdrawableGate_MapsTheProviderPredicate`; accepting a key outside the published window -> `TestKey_TrimsAndBounds`; leaking the duplicate key instead of the repeated-key sentinel -> `TestWithdrawalRepository_KeyCollisionReportsItsSentinel`; answering a lost claim race as an internal error -> `TestWithdrawal_LostClaimRaceAnswersBlocked`; answering a lost decision race as a conflict -> `TestWithdrawal_DecisionLostRaceAnswersTheStoredDecision`. The round's fixes: one `Idempotency-Key` definition shared by order and settlement; the repository owns both unique-index sentinels; a lost claim is `409 SETTLEMENT_BLOCKED`; a lost decision answers the stored target (ADR 0008/0009); the un-earned Order set is one `OrderStatus.Uncredited` predicate; settlement reads the ledger through a narrow `LedgerReader` and adapts the provider gate and balance ports inside its own service package, so provider imports no settlement and settlement imports no order (order imports settlement only for the `PendingGateway` interface its adapter satisfies); the gate adapter reads the Provider repository rather than the Provider service because that service embeds settlement's balance read, so the two constructors would otherwise form a cycle and the API would not boot, while the `Withdrawable` predicate on the aggregate stays the single rule; `withdrawal_claims` records `created_at` only; contract revision 17 states the exact-cover rule and the replay precedence and its compatibility note no longer claims no body value changes |
| `E-22` | `go test -count=1 ./internal/application/settlement/... ./internal/application/provider/... ./internal/application/order/... ./internal/application/wallet/... ./internal/pkg/idempotency/`, `python3 scripts/mutant_run.py scripts/t009_mutants.py`, `make verify` | `3effb80` | Second review round on T-009. settlement, provider, order, wallet, and idempotency packages `ok`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, the full suite `ok` under `-race`, every repo check passes); all 36 mutants in `scripts/t009_mutants.py` red. The round fixes the findings: `provider.ProviderService.AssertWithdrawable` (dead after the gate moved into settlement's adapter) and its mock are deleted, so the `Withdrawable` predicate on the aggregate is the one rule and both AC tests assert it directly; the `Idempotency-Key` refusal lives once in `internal/pkg/idempotency.Validate` and both services render it, and `order.Checkout` validates the key once; the withdrawal decision miss uses `db.RowExists` instead of selecting and discarding `status`; the settlement `Balance` and `reserve` paths share `readLedger`; the dead `threshold` parameter and the dead `ledgerView.entries` field are gone; `wallet.validateMovementSource` names the owner it refuses (`provider id is required` on a credit); `ProviderService.Me` guards a nil balance from the port; and the derivation pairs reversals regardless of entry order and sorts claimable earnings by earning instant (ADR 0010). New proofs with red mutants: `TestWithdrawal_ClaimsOldestEarningFirst` (paying the newest earning first -> `pay the newest earning before the oldest`), `TestProviderBalance_ReversalPairsRegardlessOfOrder` (a reversal arriving before its earning left unpaired -> `leave a reversal that arrives before its earning unpaired`), and `TestValidate_RefusesOutsideWindow` (shared by `accept a key outside the published window`); `drop the withdrawal threshold` now mutates without leaving `threshold` unused. Docs: design.md's dependency sentence and `E-21`'s import claim are corrected (order imports settlement only for the `PendingGateway` interface its adapter satisfies; provider imports no settlement and settlement imports no order), `AC-PROV-006`'s Evidence record column cites `E-20` and `E-21` instead of `E-02`, and T-009's result names the regenerated migration and the six review-round mutants. Judgement calls left unchanged and recorded here: the blocked-withdrawal structured warning in design.md's Observability section has no AC and no test; `available_at` stays `omitempty` on an entry whose instant is nil; `API-SETTLE-002`'s `200` replay path is proved in the service but not at the handler; the skip-and-continue rule and the contract's `amount >= 0` wording against signed reversal amounts stay as noted, the latter awaiting `T-010`'s reversal writer. |
| `E-23` | `go test ./internal/application/order/... ./internal/application/settlement/...`, `go test -race -count=1 ./...`, `python3 scripts/mutant_run.py scripts/t010_mutants.py`, `make verify`, `make swagger-gen` | `d86bef0` | order and settlement packages `ok`; full suite `ok` under `-race`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, every repo check passes); Swagger regenerated for `GET /orders`, `GET /orders/{id}`, `GET /cs/orders`, and `POST /cs/orders/{id}/refund` with no drift. All 13 mutants in `scripts/t010_mutants.py` red: hiding the timeline from CS -> `TestOrderTimeline_VisibleToOwnerAndCustomerService`; letting a Provider User read another Provider's Order or another Account's Order -> `TestOrderRead_VisibilityRules`; matching the phone filter loosely -> `TestCsOrderSearch_FiltersOrders`; ignoring the list's Account scope -> `TestOrderList_ScopesToOwnerAndPaginates`; letting CS refund a paid Order -> `TestOrderRefund_RefusesIneligibleOrders`; skipping the Wallet refund, writing a positive reversal, leaving the credential open, or reversing an uncredited Order -> `TestOrderRefund_WritesReversalEntry` / `TestOrderRefund_UncreditedOrderWritesNoProviderEntry`; applying the cap to Admin -> `TestOrderRefund_RefusesIneligibleOrders`; reporting a repeat as fresh money -> `TestOrderRefund_RepeatIsIdempotent`; answering a missing membership as internal -> `TestProviderGateway_MapsMembershipAnswers`. Proofs: `TestOrderTimeline_VisibleToOwnerAndCustomerService`, `TestOrderRead_VisibilityRules`, `TestOrderList_ScopesToOwnerAndPaginates`, `TestCsOrderSearch_FiltersOrders`, `TestOrderRefund_WritesReversalEntry`, `TestOrderRefund_RepeatIsIdempotent`, `TestOrderRefund_UncreditedOrderWritesNoProviderEntry`, `TestOrderRefund_RefusesIneligibleOrders`, `TestProviderGateway_MapsMembershipAnswers`, `TestWalletReverse_MayTakeProviderBalanceNegative`, and the handler proofs in `internal/application/order/handler` and `internal/server/api` |
| `E-24` | `go test -race -count=1 ./...`, `python3 scripts/mutant_run.py scripts/t010_mutants.py`, `make verify`, `make swagger-gen` | `53ba52f` | First review round on T-010. Full suite `ok` under `-race`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, every repo check passes); Swagger unchanged with no drift; all 17 mutants in `scripts/t010_mutants.py` red, including the four review proofs: dropping a Provider's accepted answer from the timeline -> `TestOrderTimeline_VisibleToOwnerAndCustomerService`; dropping the accepted reason before the ResultSink -> `TestAcknowledge_AppliedMovesActiveAndIsIdempotent`; omitting the refund operator from the Wallet refund or Provider reversal -> `TestOrderRefund_WritesReversalEntry`. The round fixes the review findings: `middleware.ResolveProviderScope` is the one membership authorization decision shared by `ProviderScope` and the order Provider adapter; pagination normalization reuses `db.PaginationQuery.Parse` and the test asserts the literal ceiling; CS phone search resolves the Account through `order.service.AccountGateway` over the user repository instead of querying the users table from the Order repository; `OrderStatus.Refundable` reads the same `RefundableStatuses` set the move uses; the Wallet reversal no longer carries the duplicate nil-entry path or a nil-invalid result field, and records the actor on refund and reversal entries; `ResultSink.Applied` records the Provider's accepted answer and the provisioning acknowledgement forwards it; the refund cap logs a structured warning, refuses ineligible states before the cap, and handler validates the bound request body; `List` fails closed on a zero Account id. Docs: contract revision 18 documents API-CS-002's `400`, precedence, operator attribution, and credential retirement, design revision 9 records the refund transaction, and the repo map row names the new order surfaces. |
| `E-25` | booted `./bin/vibe-ddd-golang` against PostgreSQL with `database.sync: false`, rendered `login.html` with a local RouterOS stub (`$(mac)` `AA:BB:CC:DD:EE:01`, `$(ip)` `192.168.88.10`, `$(chap-id)` `42`, `$(chap-challenge)` `challenge-xyz`, `$(link-login-only)` pointed at the stub's `/router-login`) and walked it in headless Chromium: Storefront render, suspended-Storefront render, Captive Session open and reload-resume with re-bind, status polling with `visibilitychange`, Login + Wallet + Order checkout, pull-script fetch and an `applied` acknowledgement, credential auto-login, a stale-cookie checkout repeat, and a local QR decode with jsQR; `go test ./internal/pkg/middleware/ -count=1`, `make verify`, `make check` | `b743f16`, `cf88c4d`, `0556a51` | `TestCors_PreflightAllowsPortalHeaders` `ok`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, full suite `ok` under `-race`, every repo check passes); `make check` passes. Storefront (AC-STORE-001): the page rendered `Kopi Net`, `Harian 10 Mbps`, `Rp 6.000`, `Masa aktif 1 hari`, and `Kecepatan 10 Mbps` with no base price or margin in the DOM. Suspended (AC-STORE-004): after `PATCH /admin/providers/1/switches` set `sales_suspended: true`, a fresh context rendered the same Product with `Penjualan sedang ditutup oleh penyedia` and its buy button disabled. Captive Session: one `POST /captive-sessions` returned `cs_…`, written to the URL as `?session=cs_…`; a reload kept the id and called `POST /rebind`, which answered `200` with `rebinds_remaining: 2` and minted no second session. Polling: hiding the page paused `GET /captive-sessions/{id}` for more than 7 s (request count unchanged) and restoring visibility produced an immediate read. Checkout and credentials: the page logged in, showed `Rp 478.000`, submitted the Order with `Idempotency-Key` (`201`), and showed `Pesanan sedang diproses` with no credential or password in the DOM or status body while the Order was `provisioning` (AC-ORDER-017); after the pull script produced credential `hs_…` and `POST /provider-provisioning/{token}/ack` answered `accepted: 1`, the next poll returned the credential, the page rendered it and submitted the hidden RouterOS form with the CHAP-hashed password (`md5(chap-id + password + challenge)`) (AC-ORDER-015); a second Captive Session's status read returned `order: null`. Cookie invariance (AC-STORE-012): `POST /captive-sessions`, `GET /captive-sessions/{id}`, and `POST /orders` with `Cookie: stale=abc` answered the same status, code, and body shape as the same calls without it; the page's requests carried no Cookie header, the browser context held no cookies, and `document.cookie`/`localStorage`/`sessionStorage` stayed empty; every request went only to the router stub or the API, with zero console or page errors. QR: `renderQr` built an SVG from a sample `qr_string` with no network request and jsQR decoded the rendered image back to the exact payload. Not walked here: the live Top-Up request/read (API-WALLET-002/003), whose routes arrive with `T-005`; the walk seeded the Wallet with a `ledger_entries` credit instead |
| `E-26` | `go test ./internal/pkg/tripay/... ./internal/application/wallet/...`, `python3 scripts/mutant_run.py scripts/t005_mutants.py`, `make verify`, `make swagger-gen`, `make migrate-diff NAME=add_topups`, `make migrate-apply`, `make migrate-rollback` then reapply, `bash scripts/migration-drift-check.sh` | `94d7fda` | tripay and wallet packages `ok`; full suite `ok` under `-race`; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, every repo check passes); Swagger regenerated for `POST /wallet/topups`, `GET /wallet/topups/{reference}`, `POST /payments/tripay/callback`, `POST /cs/manual-topups`, and `POST /cs/wallets/{account_id}/adjustments` with no drift; migration `20261228224600_add_topups` applies, rolls back, reapplies, and the drift check reports no changes. Every mutant in `scripts/t005_mutants.py` turned its declared test red: omitting the QR payload -> `TestTopUpRequest_ReturnsLocalQr`; ignoring the configured bounds -> `TestTopUpRequest_Bounds`; accepting a bad callback signature -> `TestTripayCallback_RejectsBadSignature`; answering an unmatched callback as a conflict -> `TestTripayCallback_UnknownReference`; reporting a duplicate as freshly credited -> `TestTripayCallback_DuplicateCreditsOnce`; crediting an amount mismatch -> `TestTripayCallback_AmountMismatch`; crediting an expired Top-Up -> `TestTripayCallback_ExpiredTopUp`; dropping the manual Top-Up operator -> `TestManualTopUp_RecordsActor`; skipping the cap or applying it to Admin -> `TestWalletAdjust_CapAppliesToCustomerService`; accepting any callback signature -> `TestClient_VerifyCallbackSignature`. Proofs: the declared AC tests plus `TestWalletTopUp_HTTPContract`, `TestTripayCallback_HTTPStatuses`, `TestWalletCSMoney_HTTPContract`, `TestTripayCallback_IgnoresOtherEvents`, `TestTripayCallback_StoresSanitizedRawPayload`, and `TestWalletMoneyRoutes_AreOnExpectedGroups` |
| `E-27` | `go test ./internal/pkg/tripay/... ./internal/application/wallet/... ./internal/application/order/... ./internal/application/settlement/... ./internal/pkg/reason/...`, `python3 scripts/mutant_run.py scripts/t005_mutants.py`, `make verify`, `make swagger-gen`, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh` | `96e685f` | First review round on T-005. All touched packages `ok`; every mutant in `scripts/t005_mutants.py` red, including the bounds mutant retargeted to let out-of-range amounts through; `make verify` clean (gofmt silent, vet silent, lint `0 issues`, full suite `ok` under `-race`, every repo check passes); Swagger unchanged with no drift. Fixes the findings: one shared `internal/pkg/reason` 5–300 window used by order refund, settlement rejection, and wallet adjustment; Tripay create now sends the required customer name/email/phone and optional callback URL, with `expired_time` kept as the Unix timestamp Tripay documents; the key is claimed by a pending Top-Up before the gateway call so a lost key race cannot orphan a transaction; a missed `MarkPaid` answers from the re-read row; a missing `X-Callback-Event` is `400`; non-paid `payment_status` bodies may omit `paid_at`; the adjustment cap and Top-Up bounds read config without copied fallbacks; wallet account resolution carries the profile Tripay needs; the callback read refuses oversized bodies with `MaxBytesReader`; DTO required tags are justified as Swagger transport metadata while the service owns the rules; design revision 10 records the manual Top-Up storage. Proofs: the T-005 tests plus `TestValidate_TrimsAndBounds` and the round-extended `TestTripayCallback_IgnoresOtherEvents`, `TestClient_CreateClosedTransaction`, and `TestManualTopUp_RecordsActor` |
| `E-28` | `make test-integration-pg`, `TEST_POSTGRES_DSN=… go test ./test/integration/ -run Postgres`, `TEST_POSTGRES_DSN=… python3 scripts/t013_mutants.py`, `make verify` | `58226ce`, `e325cb2` | Against a disposable, migrated PostgreSQL: `make test-integration-pg` passed; the Postgres-filtered integration run passed `TestWallet_DebitConcurrentPostgres`, `TestCheckout_ConcurrentIdempotencyPostgres`, `TestWithdrawal_ConcurrentClaimsPostgres`, and `TestResend_ConcurrentCallsMintOneCodePostgres`, and all three new tests skip when `TEST_POSTGRES_DSN` is unset; `make verify` was clean (gofmt silent, vet silent, lint `0 issues`, full suite `ok` under `-race`, every repo check passes). Every mutant in `scripts/t013_mutants.py` turned its declared test red: dropping the ledger `SELECT … FOR UPDATE` -> `TestWallet_DebitConcurrentPostgres`; dropping `idx_orders_account_idempotency` -> `TestCheckout_ConcurrentIdempotencyPostgres` (two Orders and two debits instead of one); dropping `idx_withdrawal_claims_ledger_entry_id` -> `TestWithdrawal_ConcurrentClaimsPostgres` (the claim-index phase); and dropping both the withdrawal row lock and the claim index -> `TestWithdrawal_ConcurrentClaimsPostgres` (the service race). Removing the withdrawal row lock alone leaves the test green because the claim index still refuses the second reservation; the claim-index-only and lock-and-index mutants are the two red proofs, and `TestWallet_DebitConcurrentPostgres` admits the affordable subset of three debits so a single-admission rule cannot pass it.

## Task Graph

```mermaid
flowchart LR
  T11["T-011 Foundation: codes, config, secretbox, wiring"] --> T1["T-001 Provider aggregate"]
  T11 --> T4["T-004 Wallet ledger"]
  T1 --> T2["T-002 Roles and scoping"]
  T1 --> T3["T-003 Catalog and Storefront"]
  T2 --> T6["T-006 Captive sessions"]
  T4 --> T5["T-005 Tripay and CS money"]
  T3 --> T7["T-007 Checkout and cancel"]
  T4 --> T7
  T6 --> T7
  T7 --> T8["T-008 Provisioning port and credentials"]
  T8 --> T9["T-009 Settlement"]
  T8 --> T10["T-010 Timeline, CS surfaces, refund"]
  T6 --> T12["T-012 Portal template integration"]
  T7 --> T12
  T7 --> T13["T-013 PostgreSQL concurrency evidence"]
  T9 --> T13
  T12 --> T14["T-014 Device matrix and adapter fixtures"]
  T13 --> T15["T-015 Final verification"]
  T14 --> T15
```

## Tasks

`T-011` runs **first**: it is the foundation every domain ticket needs (result codes, config,
secretbox, module and route wiring, Swagger). Task IDs are stable identifiers, not a sequence, so
the block stays where it is; the graph below shows the real order.

- [x] `T-001` Build the `provider` domain
  - Jira: [#27](https://github.com/novriyantoAli/wifi-store/issues/27)
  - Depends on: `T-011`
  - Requirements: `REQ-PROV-001`, `REQ-PROV-002`
  - Acceptance criteria: `AC-PROV-001`–`AC-PROV-010`
  - Contract operations: `API-PROV-001`–`API-PROV-004`
  - Scope: `Provider` entity with `pending`/`approved`/`rejected`, bank-vs-legal-name check,
    adapter config (pull token hash, gRPC fingerprint), margin default, both switch columns;
    `ProviderMember`; repository, service, handler, module; decision grants `Role=provider`.
  - Verification: `go test ./internal/application/provider/...`
    Registers `Provider`, `ProviderMember` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -race ./internal/application/provider/...`, `go test -race ./...`,
      `go vet ./...`, `make build`, `make lint`, `make swagger-gen`,
      `make migrate-diff NAME=add_provider_aggregate`, `make migrate-apply`,
      `make migrate-rollback` then regenerate/reapply, `bash scripts/repo-map-check.sh`,
      `bash scripts/agentic-docs-check.sh`
    - Result: provider package and full suite `ok` (including `test/integration`); vet silent; build
      ok; lint `0 issues`; Swagger lists the four provider operations; migration
      `20261224040157_add_provider_aggregate` applies and rolls back cleanly (3 applied, 0 pending);
      repo-map and agentic-docs checks pass (see `E-02`)
    - PR/commit: `ce4e014`
    - Deviations: the checkout-, provisioning-, and settlement-facing behaviour claimed by
      `AC-PROV-007`–`AC-PROV-009` is proved here at the Provider service seams (`Sellable`,
      `ProvisioningConfig`, `AssertWithdrawable`) that those domains will call; their end-to-end
      evidence remains with the owning tickets. Admin authorization is enforced in the provider
      handler for this ticket; `T-002` replaces it with the shared role route groups. The
      `provider` Role value is added now because approval grants it; `T-002` adds
      `customer_service` and `middleware.ProviderScope`.

- [x] `T-002` Add Provider scoping and the two staff roles
  - Jira: [#29](https://github.com/novriyantoAli/wifi-store/issues/29)
  - Depends on: `T-001`
  - Requirements: `REQ-PROV-003`
  - Acceptance criteria: `AC-PROV-011`, `AC-PROV-012`, `AC-PROV-013`, `AC-CATALOG-010`
  - Contract operations: `API-PROV-005`
  - Scope: `Role=provider|customer_service` in `user.entity.UserRole`; `middleware.ProviderScope`
    resolving the membership from the token; admin/CS route groups; rejection of self-approval.
  - Verification: `go test ./internal/pkg/middleware/... ./internal/application/provider/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -race ./internal/pkg/middleware/... ./internal/application/provider/...
      ./internal/server/api/`, `go test ./...`, `go vet ./...`, `make build`, `make lint`,
      `make swagger-gen`, `bash scripts/swagger-drift-check.sh`, `bash scripts/repo-map-check.sh`,
      `bash scripts/agentic-docs-check.sh`, `bash scripts/spec-tasks-check.sh`
    - Result: middleware, provider (package, handler, service), and api packages `ok` under `-race`;
      full suite `ok` (including `test/integration`); vet silent; build ok; lint `0 issues`; Swagger
      regenerated with `GET /provider/me` and no drift; repo-map, agentic-docs, and spec-tasks checks
      pass (see `E-03`)
    - PR/commit: `579d98d`
    - Deviations: `AC-PROV-011` names a Product, Balance, or Order endpoint, none of which exists
      yet; the rule is proved where it originates — two memberships resolve to two Provider ids
      (`TestProviderScope_CrossProviderForbidden`) and a request-supplied `provider_id` is ignored
      (`TestProviderOwnProfile_UsesScopeFromPrincipal`), with the owning tickets re-proving it
      end-to-end. `AC-CATALOG-010`'s margin routes are T-003's (`API-CATALOG-004`, and `API-CATALOG-002` from the Product side): it is proved here
      at the admin group (`TestAdminGroup_RejectsStaffRoles`), which T-003 mounts that route on.
      The Customer-Service group is declared with the other groups in the composition root but
      mounts no route until T-005/T-010; its gate is proved by `TestRequireRole_*`. `API-PROV-005`
      returns `provider.service.Me`, whose `balance` totals stay zero until settlement exists
      (T-009); currency is fixed at `IDR`. `middleware.ProviderScope` takes the role string as an
      argument instead of importing the domain enum, so `internal/pkg` imports no `application`
      package. The provider handler no longer checks admin itself; its former handler-level test
      moved to the composition seam.

- [x] `T-003` Build the `catalog` domain and the public Storefront
  - Jira: [#30](https://github.com/novriyantoAli/wifi-store/issues/30)
  - Depends on: `T-001`
  - Requirements: `REQ-CATALOG-001`, `REQ-CATALOG-002`, `REQ-STORE-001`
  - Acceptance criteria: `AC-CATALOG-001`–`AC-CATALOG-003`, `AC-CATALOG-005`–`AC-CATALOG-007`,
    `AC-CATALOG-010`, `AC-STORE-001`–`AC-STORE-004`
  - Contract operations: `API-CATALOG-001`–`API-CATALOG-004`, `API-STORE-001`
  - Scope: `Product` entity with jsonb specifications and `profile_ref`; price computation
    (`base + (override ?? provider.margin)`); public projection containing no private field;
    publish/archive transitions.
  - Verification: `go test ./internal/application/catalog/...`
    Registers `Product` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -race ./internal/application/catalog/...`, `go test -race ./...`,
      `go vet ./...`, `make build`, `make lint`, `make swagger-gen`,
      `make migrate-diff NAME=add_product_catalog`, `make migrate-apply`, `make migrate-rollback`
      then reapply, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh`,
      `bash scripts/agentic-docs-check.sh`, `bash scripts/swagger-drift-check.sh`; booted
      `./bin/vibe-ddd-golang` against PostgreSQL with `database.sync: false`
    - Result: catalog handler `ok` and service `ok` under `-race`
      (`TestProductCreate_RequiresDeclaredFacts`, `TestProductPublish_RequiresApprovedProvider`,
      `TestProductArchive_HidesFromStorefront`, `TestPrice_ProviderMarginDefault`,
      `TestPrice_ProductOverrideWins`, `TestMargin_RejectsOutOfBounds`,
      `TestStorefront_ListsPublishedProducts`, `TestStorefront_UnapprovedProviderIsNotFound`,
      `TestStorefront_OmitsPrivateFields`, `TestStorefront_SalesSuspendedNotPurchasable`); the
      repository suite added by the review (`TestCatalogRepository_CreateAndGet`,
      `TestCatalogRepository_GetByProviderAndIDScopesRead`,
      `TestCatalogRepository_ListPublishedByProvider`,
      `TestCatalogRepository_UpdateKeepsAdminMargin`,
      `TestCatalogRepository_UpdateMarginOverrideKeepsDeclaredFacts`,
      `TestCatalogRepository_UpdateStatusOnlyKeepsFacts`,
      `TestCatalogRepository_EveryColumnHasAWriter`, `TestProductUpdate_EmptyPatchIsANoOp`,
      `TestPrice_SnapshotMatchesTheStorefront`, `TestStorefront_RejectsMalformedKey`); the
      cross-domain and route guards
      `TestProductUpdate_KeepsAdminMarginOverride`, `TestProductStatus_OnlyListedTransitions`,
      `TestProviderDecision_KeepsMargin`, and `TestMargin_ProviderRoleForbidden`; the fx binding the
      catalog module exists for is pinned by `TestModule_BuildsGraph`;
      full suite `ok` under `-race` (incl. `test/integration`); vet silent; build ok; lint
      `0 issues`; Swagger lists the five new operations with no drift; migration
      `20261224213250_add_product_catalog` applies, rolls back, and reapplies cleanly and status
      shows 5 applied / 0 pending; `make check` passes; booted API: `/healthz` `200`, public
      `GET /api/v1/storefront/kopi-net` `404 NOT_FOUND` without a token, protected
      `POST /api/v1/provider/products` and `PATCH /api/v1/admin/providers/1/margin` `401
      UNAUTHORIZED` (see `E-05`)
    - PR/commit: `10e98fb`
    - Deviations: `AC-PROV-002`'s Storefront half is proved here
      (`TestStorefront_UnapprovedProviderIsNotFound`); its checkout half
      (`TestCheckout_UnapprovedProviderRejected`, see `E-09`) stays with T-007. `AC-CATALOG-001`'s
      "nothing is stored" is proved at the service seam, which owns the rule; the transport-level
      `400` for a missing field is `response.Validate` and is covered by
      `TestCatalogCreate_InvalidPayload`. `AC-CATALOG-003` proves only the Storefront
      disappearance; "Orders already accepted are unaffected" is the Order snapshot T-007 owns.
      `AC-CATALOG-005`/`AC-CATALOG-006` read the price through the Create/Update responses and the
      Storefront list because the approved contract defines no GET Product operation;
      `AC-CATALOG-005` also drives the operation its row names, setting the Provider default through
      `SetProviderMargin` and reading the repriced Storefront afterwards
      (`TestPrice_ProviderMarginChangeRepricesTheStorefront`). `AC-CATALOG-007`
      uses the confirmed default bounds `marketplace.margin_min`/`margin_max` (`0`–`100000`); both
      operations reject out of bounds and write nothing. Provider margin writes go through the narrow
      `provider.repository.UpdateMargin`, so the Provider service keeps its own invariants; ADR 0006
      records why the Admin margin operations live in `catalog` even though the column is the
      Provider's. `API-STORE-001`'s `provider_key` format (`6–40`, `[a-z0-9-]`) is enforced before the
      lookup, and a key outside it gets the same `404` as an unknown one
      (`TestStorefront_RejectsMalformedKey`). The Storefront handler emits
      `Cache-Control: public, max-age=30`, so the operation's "safe, cacheable for 30 seconds"
      attribute holds at the transport, not only as advice to the portal
      (`TestStorefront_PubliclyReachable`), and a failure answers `no-store` so a shared cache cannot
      keep serving `NOT_FOUND` after approval. Enforcing the key format exposed a defect in `T-001`'s
      generator: `slugify` could produce a 4-character key (`"Kopi"`) or a 150-character one, either of
      which the Storefront now refuses, so an approved Provider could never be found. `slugify` is
      bounded to the contract's window here (`TestSlugify_StaysInsideTheStorefrontKeyWindow`), padding
      short names from their own bytes and cutting long ones to leave room for the uniqueness suffix.
      The bounds are declared twice on purpose — the request tags publish them in Swagger, the service
      constants let a direct call be refused the same way — and `TestBounds_MatchTheRequestTags` fails
      if either side moves alone. The service guards that HTTP normally makes unreachable are proved
      directly (`TestProductService_NilRequestsAreInvalidPayload`), the state matrix is tested as a
      table including the states it must reject (`TestCanTransition_IsTheWholeMatrix`,
      `TestResolveStatus_RefusesTheValuesTheContractDoesNotOffer`), and an empty patch is proved to
      write nothing at the repository (`TestCatalogRepository_EmptyPatchWritesNothing`). Two review
      points are worth recording. The first: the `dto` `validate` bounds are counted in runes, and
      `validateFacts` counts the same way, so a 120-character non-ASCII name that the transport
      accepted is not refused one layer down (`TestProductCreate_CountsCharactersNotBytes`,
      `TestBounds_MatchTheRequestTags`). The second: both repositories now answer a write that
      matched nothing the way ADR 0008 decides — gone is `404`, a lost precondition is `409`, and a
      repeat is a no-op — proved by
      `TestProviderRepository_DecisionRefusesANonPendingProvider`,
      `TestCatalogRepository_StatusWriteRefusesAStaleState`,
      `TestCatalogRepository_DeletingTheProductReportsGone`,
      `TestCatalogRepository_RepeatingTheStatusIsANoOp`, and
      `TestProviderRepository_DeletingTheProviderReportsGone`.
      The second review round adds `TestPrice_ProviderMarginChangeRepricesTheStorefront`,
      `TestCatalogUpdate_ProviderMarginIsForbidden`, `TestCatalogUpdate_ProviderMarginForbiddenEndToEnd`,
      `TestProductUpdate_LostStatusRaceIsConflict`, `TestCatalogRepository_DeletingTheProductReportsGone`,
      `TestCatalogRepository_RepeatingTheStatusIsANoOp`,
      `TestCatalogRepository_RepeatingTheMarginIsANoOp`,
      `TestProviderRepository_DeletingTheProviderReportsGone`, and
      `TestProviderRepository_RewritingTheSameSwitchesIsANoOp`, all recorded in `E-06`
      (`2ba355b`). `E-05` keeps citing `10e98fb`, which is where the tests it names live. `AC-CATALOG-010`'s margin-route gate was `E-03`'s
      while no test addressed the margin routes;
      this ticket adds `TestMargin_ProviderRoleForbidden` on both margin routes. The criterion has
      two halves and both are now proved: a Provider Role cannot reach either Admin margin operation
      (`TestMargin_ProviderRoleForbidden`), and a Provider that sends `margin` on its own Product is
      refused with `403 FORBIDDEN` instead of the field being dropped by the decoder
      (`TestCatalogUpdate_ProviderMarginIsForbidden` on the update route,
      `TestCatalogCreate_ProviderMarginIsForbidden` on the create route, and
      `TestCatalogUpdate_ProviderMarginForbiddenEndToEnd` through the composed route).
      A later round closed a defect this one introduced: a patch that carries facts together with a
      status change is one statement, so a lost race dropped both and was answered as a no-op; it is
      now `409` (`TestCatalogRepository_FactsWithALostStatusRaceReportTheRace`) and the `404` mapping
      for a deleted Product has its own proof (`TestProductUpdate_DeletedProductIsNotFound`); the
      create-route refusal is `TestCatalogCreate_ProviderMarginIsForbidden`. All three are `E-07`
      (`6eadfe3`). The review of this ticket fixed two defects rather than deferring them:
      `CatalogRepository.Update` now names the columns a Provider owns, so a Provider edit can no
      longer rewrite `margin_override` from its earlier read and discard an Admin margin
      (`TestCatalogRepository_UpdateKeepsAdminMargin`), and `UpdateMarginOverride` writes that one
      column so a margin write cannot rewrite the declared facts
      (`TestCatalogRepository_UpdateMarginOverrideKeepsDeclaredFacts`); the publish/archive
      transitions are now the requirements' matrix — `draft`→`published`→`archived`, with a repeat
      of the current state a no-op because `API-CATALOG-002` is repeatable — so an archived Product
      cannot be resurrected and a `draft` cannot be archived directly
      (`TestProductStatus_OnlyListedTransitions`). A transition outside the matrix is
      `400 INVALID_PAYLOAD`, the code `API-CATALOG-002`'s failure table already carries: the contract
      lists no separate code for an illegal transition, so none is added. The same
      lost-update class was closed one file over: `provider.repository.Decide` now writes only the
      decision columns, so an approve/reject cannot revert a margin set in between
      (`TestProviderDecision_KeepsMargin`), and the Product write selects only the columns a request
      carried, so a rename cannot write back the status another request just changed
      (`TestCatalogRepository_UpdateStatusOnlyKeepsFacts`). Two handler helpers every domain had
      copied — `parseID` and `providerScope` — now live at the shared seams
      (`reqbind.PathID`, `response.RequireProviderScope`), so the catalog handler keeps no private
      copy; its tests drive `testutil.MockCatalogService` instead of a package-local stub. A lost
      update is a conflict, not a malformed request: `ErrStatusChanged` answers `409 CONFLICT`, the
      code the provider decision already uses for the same race
      (`TestProductUpdate_LostStatusRaceIsConflict`), while a deleted Product stays `404`. `AC-CATALOG-010`'s test
      (`TestMargin_ProviderRoleForbidden`) now exists on both margin routes instead of being cited
      before it did, and `API-CATALOG-004`'s `margin` is published as `x-nullable` so a generated client
      can express "clear the override". The price rule is one named value (`priceOf`) plus
      `CatalogService.Price`, which reports the `PriceQuote` - the three numbers an Order stores
      beside the live facts checkout gates on - so T-007 snapshots a
      computed price instead of duplicating the rule (`AC-CATALOG-009`); what it deliberately leaves
      to T-007 is whether a Customer may buy at all — archived, unapproved, and suspended are
      checkout's refusals.

- [x] `T-004` Build the `wallet` ledger and the checkout debit
  - Jira: [#28](https://github.com/novriyantoAli/wifi-store/issues/28)
  - Depends on: `T-011`
  - Requirements: `REQ-WALLET-001`
  - Acceptance criteria: `AC-WALLET-001`, `AC-WALLET-003`, `AC-WALLET-014` (the Coverage table
    assigns `AC-WALLET-002`'s checkout half to `T-007` and `AC-WALLET-004`'s PostgreSQL proof to
    `T-013`; issue #28 lists both)
  - Contract operations: `API-WALLET-001`
  - Scope: one `ledger_entries` table with two owner kinds; derived balance; `ForUpdate` debit
    helper used by `order.Checkout`; scoped reads; no sensitive fields in responses.
  - Verification: `go test ./internal/application/wallet/...`
    Registers `LedgerEntry` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -race ./internal/application/wallet/...`, `go test -race ./...`,
      `go vet ./...`, `make build`, `make lint`, `make swagger-gen`,
      `make migrate-diff NAME=add_wallet_ledger`, `make migrate-apply`, `make migrate-rollback`
      then reapply, `bash scripts/spec-tasks-check.sh`, `bash scripts/repo-map-check.sh`,
      `bash scripts/agentic-docs-check.sh`, `bash scripts/swagger-drift-check.sh`
    - Result: wallet package, handler, repository, and service `ok` under `-race`; full suite `ok`
      under `-race` (including `test/integration`); vet silent; build ok; lint `0 issues`; Swagger
      regenerated with `GET /wallet` and no drift; migration `20261224141145_add_wallet_ledger`
      applies, rolls back, and reapplies cleanly (4 applied, 0 pending); `make check` passes
      (see `E-04`)
    - PR/commit: `374ec6b`
    - Deviations: `AC-WALLET-002` is proved at the locked `wallet.service.Debit` helper that
      `order.Checkout` calls in T-007 (`TestCheckout_InsufficientBalanceWritesNothing`); the
      HTTP `402` and the absence of an Order row are T-007's end-to-end evidence (`E-10`). `AC-WALLET-003`
      cannot arise through `API-WALLET-001`, which has no account identity: the reachable handler
      ignores `account_id` (`TestWallet_GetUsesPrincipalAccount`), and the owner-only service guard
      (`TestWallet_OtherAccountNotFound`) prepares the addressable Customer-Service read whose `404`
      is `API-WALLET-006` (T-005). `AC-WALLET-004`'s PostgreSQL concurrency proof stays with `T-013`
      (`TestWallet_DebitConcurrentPostgres`, proved in `E-28`) per the Coverage table; this ticket implements and
      leaves the row lock on the PostgreSQL path, skipped by dialect on SQLite, and claims no
      evidence for it. `AC-WALLET-014` is proved for the `API-WALLET-001` body and the append log;
      its `API-WALLET-006` half is T-005's, and the response-log half relies on the existing
      middleware logging only error payloads, which carry no wallet data. Entries are returned
      unpaginated deliberately: `AC-WALLET-001` requires the response balance to equal the sum of
      its entries, so truncating the list needs a pagination contract first. Top-ups, callbacks,
      and CS adjustments are T-005's.

- [x] `T-005` Integrate Tripay and the Customer-Service money paths
  - Jira: [#32](https://github.com/novriyantoAli/wifi-store/issues/32)
  - Depends on: `T-004`
  - Requirements: `REQ-WALLET-002`, `REQ-WALLET-003`
  - Acceptance criteria: `AC-WALLET-005`–`AC-WALLET-013`
  - Contract operations: `API-WALLET-002`–`API-WALLET-006`
  - Scope: `internal/pkg/tripay` client and HMAC verification; locally renderable QR payload;
    top-up lifecycle with expiry; duplicate-safe callback; manual top-up with `evidence_ref`;
    capped adjustments with actor attribution.
  - Verification: `go test ./internal/pkg/tripay/... ./internal/application/wallet/...`
    Registers `TopUp` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/pkg/tripay/... ./internal/application/wallet/...`,
      `python3 scripts/mutant_run.py scripts/t005_mutants.py`, `make verify`, `make swagger-gen`,
      `make migrate-diff NAME=add_topups`, `make migrate-apply`, `make migrate-rollback` then reapply,
      `bash scripts/migration-drift-check.sh`
    - Result: tripay and wallet packages `ok`; full suite `ok` under `-race`; `make verify` clean
      (gofmt silent, vet silent, lint `0 issues`, every repo check passes); Swagger regenerated for
      `POST /wallet/topups`, `GET /wallet/topups/{reference}`, `POST /payments/tripay/callback`,
      `POST /cs/manual-topups`, and `POST /cs/wallets/{account_id}/adjustments` with no drift;
      migration `20261228224600_add_topups` applies, rolls back, and reapplies cleanly and the drift
      check reports no changes; every mutant in `scripts/t005_mutants.py` turned its declared proof
      red (`TestTopUpRequest_ReturnsLocalQr`, `TestTopUpRequest_Bounds`,
      `TestTripayCallback_RejectsBadSignature`, `TestTripayCallback_UnknownReference`,
      `TestTripayCallback_DuplicateCreditsOnce`, `TestTripayCallback_AmountMismatch`,
      `TestTripayCallback_ExpiredTopUp`, `TestManualTopUp_RecordsActor`,
      `TestWalletAdjust_CapAppliesToCustomerService`, and `TestClient_VerifyCallbackSignature`);
      first review round in `E-27`
    - PR/commit: `94d7fda`, `96e685f`
    - Deviations: the migration also creates `adjustments` and records the Top-Up `idempotency_key`,
      as design revision 10 states; a manual Top-Up is stored in `topups` keyed by `evidence_ref`.

- [x] `T-006` Add Captive Sessions and portal runtime classification
  - Jira: [#31](https://github.com/novriyantoAli/wifi-store/issues/31)
  - Depends on: `T-002`
  - Requirements: `REQ-STORE-002`, `REQ-STORE-003`
  - Acceptance criteria: `AC-STORE-005`–`AC-STORE-009`, `AC-STORE-012`
  - Contract operations: `API-STORE-002`, `API-STORE-003`, `API-STORE-004`
  - Scope: opaque session ids; `portals.Classify(userAgent)`; `handoff_allowed` only for
    `browser`; MAC/IP stored and never echoed; re-bind budget updated atomically; expiry.
  - Verification: `go test ./internal/application/store/... ./internal/pkg/portals/...`
    Registers `CaptiveSession` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go build ./...`, `go vet ./...`, `gofmt -l internal/`,
      `go test ./internal/application/store/... ./internal/pkg/portals/...`, `go test -race ./...`,
      `golangci-lint run`, `make swagger-gen`, `make migrate-apply`,
      `bash scripts/migration-drift-check.sh`, `bash scripts/spec-tasks-check.sh`,
      `bash scripts/repo-map-check.sh`, `bash scripts/agentic-docs-check.sh`,
      `bash scripts/swagger-drift-check.sh`; the last full `make verify`
    - Result: build ok; vet silent; gofmt reports nothing; store and portals packages `ok`
      (service `TestCaptiveSession_Create`, `TestCaptiveSession_UnknownProviderNotFound`,
      `TestCaptiveSession_ExpiredRejectsCheckout`,
      `TestCaptiveSession_CheckoutRejectsAnotherProvidersSession`,
      `TestCaptiveSession_DoesNotEchoClientValues`, `TestRebind_BudgetExhausted`,
      `TestRebind_SameClientKeepsBudget`, `TestSessionStatus_NoOrderIsNull`; repository
      `TestCaptiveSessionRepository_RebindIncrementsOnce`,
      `TestCaptiveSessionRepository_RebindStopsAtBudget`,
      `TestCaptiveSessionRepository_RebindExpiredSession`,
      `TestCaptiveSessionRepository_GetByIDUnknownIsNotFound`, `TestRebindMiss_AnswersFromTheRow`,
      `TestCaptiveSessionRepository_EveryColumnHasAWriter`; handler
      `TestCaptiveSessionCreate_ReturnsCreated`, `TestCaptiveSessionCreate_ShortKeyIsNotFound`,
      `TestCaptiveSession_NoResponseIsStored`, `TestCheckout_IgnoresCookies`; portals
      `TestPortalRuntime_ClassifiedFromUserAgent`, `TestPortalRuntime_HandoffAllowedOnlyForBrowser`,
      `TestPortalRuntime_IsValidCoversEveryConstant`); full suite `ok` under `-race` (incl.
      `test/integration`); lint `0 issues`; Swagger lists the three public routes with no drift and
      documents the key rule instead of a `minLength`/`maxLength` the contract's failure table does
      not have; migration `20261226041806_add_captive_sessions` is applied (last applied
      `20261226041806`, no pending), reversible, and `migration-drift-check` reports the committed
      migrations match the registered entities; `make check` passes. Not run here: the booted-API
      probe and the PostgreSQL concurrency path — see `Deviations`
    - Deviations:
      - The session id is `idgen.New`'s nanoid (`cs_` + 21 characters), not the `ulid` `design.md`
        names; `captive_sessions.id` is `varchar(32)`, which fits either. Opaque either way, so the
        requirement (`REQ-STORE-002`) holds; the design's parenthesis is what differs.
      - API-STORE-003 answers `"order": null` on every session this ticket can produce. The three
        order-bearing success rows (`api-contract.md`) and the `SessionOrder` projection need the
        `orders` table, so `T-007`/`T-008` fill them; no `order` port was invented here.
      - `store.RequireLiveForCheckout` is a fourth service method beyond the three the design's
        operation table lists. It is design checkout step 3 (`design.md`) and nothing else: 410 past
        `expires_at`, `404 NOT_FOUND` when the session was opened for another Provider (the code the
        contract gives a Product that belongs to another Provider), nothing written. The refusal
        code is the contract's silence, decided here and recorded so `T-007` does not pick another.
      - AC-STORE-007's "nothing is debited" half and AC-STORE-012's `API-ORDER-001` half cannot be
        proved in this package: no `order.Checkout` and no ledger writer exist until `T-007`.
        `TestCaptiveSession_ExpiredRejectsCheckout` proves the refusal writes nothing (the stored row,
        `updated_at` included) and says so; `TestCheckout_IgnoresCookies` proves cookie-invariance at
        the transport. `T-012` repeats AC-STORE-012 end to end.
      - API-STORE-004's credential re-bind (`AC-ORDER-016`) is not implemented: `credentials` and
        `provisioning` arrive in `T-008`. `Rebind` rewrites `client_mac`/`client_ip` and increments
        `rebinds` in one statement; `T-008` adds the credential write to that statement.
      - Re-bind atomicity is proved sequentially on SQLite. The single-`UPDATE` shape makes it safe
        by construction, and `AC-STORE-008` is not in `T-013`'s PostgreSQL list, so nothing exercises
        the read-then-write race on PostgreSQL. Recorded rather than claimed.
      - `portals.Runtime.IsValid` has no caller: `OpenSession` classifies from the header and never
        accepts a runtime, so the closed vocabulary is enforced by there being no write path that
        takes one. `T-014` owns validating the classification against real device headers.
      - `TestCaptiveSession_NoResponseIsStored` covers `Cache-Control: no-store`, which ADR 0003's
        "nothing is stored on the device" needs; the cookie-invariance row of AC-STORE-012 names
        `TestCheckout_IgnoresCookies` because the ticket's verification column names it.

- [x] `T-007` Build `order` checkout, snapshotting, idempotency, and cancellation
  - Jira: [#33](https://github.com/novriyantoAli/wifi-store/issues/33)
  - Depends on: `T-003`, `T-004`, `T-006`
  - Requirements: `REQ-ORDER-001`, `REQ-ORDER-002`, `REQ-STORE-003`
  - Acceptance criteria: `AC-ORDER-001`–`AC-ORDER-005`, `AC-ORDER-013`, `AC-ORDER-014`,
    `AC-STORE-010`, `AC-STORE-011`, `AC-CATALOG-004`, `AC-CATALOG-008`, `AC-CATALOG-009`,
    `AC-WALLET-002`, `AC-PROV-002` (its checkout half)
  - Contract operations: `API-ORDER-001`, `API-ORDER-002`
  - Scope: one transaction over debit + Order + snapshot + first timeline row; idempotency key
    scoped to the Account; refusal paths (`402`, `409`, `410`); cancel only before dispatch. The
    snapshot comes from `catalog.CatalogService.Price` (`T-003`), which reports base, margin, and
    final price plus the Provider; the availability refusals (`AC-CATALOG-004`'s `404`,
    `PRODUCT_UNAVAILABLE` for archived, unapproved, or suspended) are this ticket's.
  - Verification: `go test ./internal/application/order/...` — including
    `TestCheckout_UnapprovedProviderRejected`, the checkout half of `AC-PROV-002`.
  - Registers `Order`, `OrderEvent` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/order/...`, `go test ./test/integration/...`,
      `make verify`, `make swagger-gen`, `make migrate-diff NAME=add_orders`, `make migrate-apply`,
      `make check-migrations`
    - Result: order and integration packages `ok`; `make verify` clean (gofmt silent, vet silent,
      lint `0 issues`, full suite `ok` under `-race` incl. `test/integration`, `make check` passes);
      Swagger regenerated with no drift; `make migrate-diff NAME=add_orders` generated
      `20261226110506_add_orders` against the configured PostgreSQL, `make migrate-apply` applied
      it, and `make check-migrations` reports no changes (see `E-09`, `E-10`, `E-11`, `E-12`, `E-13`, `E-14`, `E-15`, `E-16`, `E-17`, `E-18`)
    - PR/commit: `f4e54c4`, `e17d4b3`, `941bc34`, `0446ac3`, `a8068f4`, `20644d7`, `0c40c17`, `f3fd679`, `cdca2d0`, `9548edd`, `597104f`, `51876bc`, `6ef2082`, `4920dd3`, `7a62d32`, `c11fbec`, `f4470ff`, `43d874e`, `36571bc`, `8a50a1c`, `4eca86d`, `0008b10`, `ad03b6a`
    - Deviations:
      - `AC-ORDER-005`'s `TestCheckout_ConcurrentIdempotencyPostgres` is `T-013`'s per the coverage
        table (proved in `E-28`), so the PostgreSQL concurrency path is not run here; the unique index
        and the lost-key resolution ship and are exercised sequentially.
      - The store and session gates are proved through the `SessionGateway` fakes; the
        cross-domain `AC-STORE-007` path is assembled in `T-012`'s end-to-end test.
      - `AC-CATALOG-008`'s "is read" half has no read operation until `API-ORDER-003` (`T-010`); it is
        proved here at the stored row and the checkout replay.
      - `API-ORDER-001`'s credential row is `T-008`'s: checkout commits the debit, the Order, and the
        timeline, and provisioning adds the credential in the same transaction.
      - Checkout ends at `paid`; `active`, `provisioning`, `failure_kind`, and dispatch are
        `T-008`'s. The contract revisions this ticket needed are recorded where they were made: 4
        splits `API-ORDER-001`'s `201` by step, 5 lists `API-ORDER-001`'s failures in the order the
        service answers them, 6 names `IDEMPOTENCY_CONFLICT` as the reused code a key conflict
        answers with, 7 completes `API-ORDER-002`'s failure table, 8 states which `Order` fields
        are snapshotted and which are read, 9–11 repair `API-ORDER-002`'s success and failure rows
        and its precedence sentence and record the Wallet `refund` kind as additive, and 12 names the
        session rows it refused and the trimmed-length rule the body bounds apply to.
      - The migration was generated by `make migrate-diff NAME=add_orders` against the configured
        PostgreSQL.
      - The review rounds moved test scaffolding the ticket does not otherwise change: `ordertest`
        and `wallettest` took the order and wallet service doubles out of the shared harness, the
        harness itself moved from `internal/pkg/testutil` to `internal/testutil` so the library
        layer imports no domain, `DeclaredColumns` gained its own test in `internal/pkg/db`, and a
        US-spelling sweep replaced the `misspell` exemption. No request, response, or stored row
        changes; `E-11`, `E-12`, and `E-16` carry the evidence.
      - `api-contract.md` revision 3 drops `API-ORDER-001`'s `409 CONFLICT` for a session that
        already owns an unpaid Order for the same Product: checkout writes `paid` in the same
        transaction that debits, so no unpaid Order exists to refuse, and no requirement asked for
        the refusal (see `E-10`).

- [x] `T-008` Build `provisioning`: port, adapters, credential storage, retries, acknowledgements
  - Jira: [#34](https://github.com/novriyantoAli/wifi-store/issues/34)
  - Depends on: `T-007`
  - Requirements: `REQ-ORDER-002`, `REQ-ORDER-003`, `REQ-ORDER-004`
  - Acceptance criteria: `AC-ORDER-006`–`AC-ORDER-012`, `AC-ORDER-015`–`AC-ORDER-018`,
    `AC-ORDER-020`
  - Contract operations: `API-PROV-006`, `API-PROV-007`, `API-STORE-003`, `API-STORE-004`
  - Scope: `internal/pkg/secretbox`; one credential per Order with encrypted password;
    `Adapter` port with gRPC and pull implementations; RouterOS `.rsc` and JSON documents with
    golden files; acknowledgement port implemented by `order`; retry schedule and window;
    credential returned only to the owning session; the `orders.failure_kind` column and the
    rejection write that sets it (removed from `T-007`'s schema until then).
  - Verification: `go test ./internal/pkg/secretbox/... ./internal/application/provisioning/...`
    Registers `Credential` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/pkg/secretbox/... ./internal/application/provisioning/...`,
      `go test -race -count=1 ./internal/application/provisioning/...
      ./internal/application/order/... ./internal/application/store/...
      ./internal/application/provider/... ./internal/pkg/secretbox/... ./test/integration/`,
      `python3 scripts/mutant_run.py scripts/t008_mutants.py`, `make verify`, `make swagger-gen`,
      `make migrate-diff NAME=add_credentials`, `make migrate-diff NAME=add_credential_sweep_indexes`,
      `make migrate-apply`, `make migrate-rollback` then reapply, `make check-migrations`
    - Result: provisioning, order, store, provider, and secretbox packages `ok`, including
      `test/integration` under `-race`; `make verify` clean (gofmt silent, vet silent, lint
      `0 issues`, every repo check passes); Swagger regenerated with no drift; migrations
      `20261227064357_add_credentials` (adds `orders.failure_kind` and `credentials`) and
      `20261227081423_add_credential_sweep_indexes` apply, roll back, and reapply cleanly, and
      `make check-migrations` reports no changes (see `E-19`).
      All 26 mutants turned their test red: storing the password unsealed -> `TestCheckout_CredentialStoredEncrypted`; writing `provisioning` instead of the transition's target -> `TestCheckout_GrpcAdapterReturnsActive`; routing a pull Provider through gRPC -> `TestCheckout_PullAdapterReturnsProvisioning`; minting a new username on retry -> `TestProvisioning_RetryReusesCredential`; refusing a rejection from provisioning -> `TestProvisioning_DefinitiveRejectionRefundsOnce`; exhausting the window on the first failure -> `TestProvisioning_TimeoutKeepsOrderProvisioning`; making `MarkExhausted` a no-op -> `TestProvisioning_RetryWindowExhausted`; resolving any session's latest Order -> `TestSessionStatus_CredentialOnlyForOwningSession`; not rewriting the bound MAC -> `TestRebind_UpdatesCredentialBinding`; serving a credential before active -> `TestSessionStatus_NoCredentialBeforeActive`; rendering every stored Order active -> `TestOrder_ExpiresAfterActivePeriod`; logging the ciphertext -> `TestLogs_CarryNoCredentialOrAdapterSecret`; serving answered credentials -> `TestPullScript_RendersTheCommittedDocument`; serving released credentials -> `TestPullScript_OmitsReleasedCredentials`; ordering the document newest first -> `TestPullScript_RendersTheCommittedDocument`; accepting another Order's username -> `TestAcknowledge_UsernameMustBelongToOrder`; reporting every credential already answered -> `TestAcknowledge_AppliedMovesActiveAndIsIdempotent`; acknowledging a released credential -> `TestAcknowledge_CancelledOrderConflicts`; dropping the credential from the store's projection -> `TestSessionStatus_ProjectsTheOrderAndCredential`; re-binding without writing the credential binding -> `TestRebind_RecordsTheNewCredentialBinding`; re-binding a pull credential without reopening it -> `TestRebind_ReopensAnAnsweredPullCredential`; failing checkout after the payment commit -> `TestCheckout_ProvisioningFailureAnswersThePaidOrder`; leaving the retry scheduled after an applied answer -> `TestAcknowledge_AppliedClearsScheduledRetry`; swallowing a failed credential write during re-bind -> `TestRebind_CredentialFailureRollsBackTheBudget`; skipping the redelivery after a re-bind -> `TestRebind_RecordsTheNewCredentialBinding`; leaving a dollar unescaped in the RouterOS document -> `TestPullScript_RendersTheCommittedDocument`
    - PR/commit: `ae7cb11`, `d359b5e`, `cef0d35`, `958c3ef`, `26068bf`, `6970f4a`, `d6b1ea4`
    - Deviations:
      - The `.rsc` prototype verdict belongs to `T-014`, which depends on the unbuilt `T-012`, and no
        `prototype/*` branch exists. The document shape is the one `design.md` and `API-PROV-006`
        require — idempotent upsert by `username`, one block per unanswered credential, the
        `profile_ref` and bound MAC on each — and its bytes are pinned by golden files, not by a
        device verdict. `T-014` owns replacing the provisional RouterOS commands.
      - The gRPC adapter's wire contract is likewise provisional: `T-014` owns the adapter fixtures,
        and no Provider surface is specified elsewhere, so the adapter pins the approved certificate
        fingerprint and calls `/wifi.provisioning.v1.CredentialService/Apply` with the JSON
        vocabulary it also serves in the pull document. A gRPC Provider acknowledges through that
        synchronous answer; no separate certificate-authenticated gRPC acknowledgement route is
        mounted, and none is assigned to a ticket.
      - `AC-ORDER-018`'s "Product active period has elapsed" cannot be computed: the period is a
        Provider-declared free-text specification (D02) that D14 says the marketplace does not
        police. A stored `expired` Order renders `expired` with no credential and nothing is revoked
        on the router; no clock transitions `active → expired`. `TestOrder_ExpiresAfterActivePeriod`
        proves the stored-state half.
      - `AC-ORDER-015`'s "another session receives `404 NOT_FOUND`" has no `API-STORE-003` failure
        row: the contract answers a session with no Order as `200` with `"order": null`, so that is
        what another session receives. The credential still never leaves the owning session.
      - `AC-ORDER-010`'s "no Provider Balance entry exists" is `T-009`'s to write: settlement does
        not exist yet, so the rejection path writes no earning and refunds once; the earning half is
        proved by `AC-SETTLE-001`.
      - The requirements' Order state table shows a pull dispatch as `202`; contract revision 12
        fixes `API-ORDER-001` at `201` with the current status, and the contract wins, so a pull
        checkout answers `201` with `provisioning`.
      - `credentials.profile_ref` snapshots the Product's declared profile at checkout, and the
        retry columns (`next_attempt_at`, `exhausted_at`) plus `closed_at` are new facts `design.md`
        records; without the profile snapshot a later Product edit would change which router profile
        an already-paid credential requests.
      - The credential is prepared after the payment transaction commits, as `T-007`'s and
        `design.md`'s transaction boundary requires. A process that dies between that commit and
        `Prepare` leaves a `paid` Order with no credential row, and neither retry sweep scans
        `orders`; checkout still answers the stored Order rather than a `5xx`, and support resolves
        the row. Closing that window needs a recovery sweep over `orders`, which no requirement asks
        for.
      - `marketplace.provisioning_retry_interval` (default 30 s) is an operational cadence bounded by
        D16's ≤ 30 s pull pump, not a business amount; it is the scheduler tick and the backoff base,
        and it changes no price or refund.
      - A re-bind of an answered pull credential reopens it (`acknowledged_at` cleared) so the next
        document serves the new MAC with the same password; without that, `API-PROV-006`'s "not yet
        acknowledged" rule would leave the router on the previous binding (revision 14 records it).

- [x] `T-009` Build `settlement`: earnings view, withdrawal policy, decisions
  - Jira: [#36](https://github.com/novriyantoAli/wifi-store/issues/36)
  - Depends on: `T-008`
  - Requirements: `REQ-SETTLE-001`, `REQ-SETTLE-002`
  - Acceptance criteria: `AC-SETTLE-001`–`AC-SETTLE-003`, `AC-SETTLE-005`–`AC-SETTLE-011`
  - Contract operations: `API-SETTLE-001`–`API-SETTLE-004`
  - Scope: earning entries written by the acknowledgement path (a reversal is `T-010`'s);
    Pending, held,
    available, claimed split; withdrawal reservation with unique claims; Admin decisions and
    actor recording; negative balance handling.
  - Verification: `go test ./internal/application/settlement/...`
    Registers `Withdrawal`, `WithdrawalClaim` in `internal/server/migration` and adds its Atlas migration.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/settlement/...`,
      `go test -race -count=1 ./internal/application/settlement/... ./internal/application/wallet/...
      ./internal/application/order/... ./internal/application/provider/... ./test/integration/`,
      `python3 scripts/mutant_run.py scripts/t009_mutants.py`, `make verify`, `make swagger-gen`,
      `make migrate-diff NAME=add_withdrawals`, `make migrate-apply`, `make migrate-rollback` then
      reapply, `make check-migrations`
    - Result: settlement (package, handler, repository, service), wallet, order, provider, and
      `test/integration` `ok`, the settlement, wallet, order, and provider packages under `-race`;
      `make verify` clean (gofmt silent, vet silent, lint `0 issues`, the full suite `ok` under
      `-race`, every repo check passes); Swagger lists `GET /provider/balance`,
      `POST /provider/withdrawals`, `GET /provider/withdrawals`, and
      `POST /admin/withdrawals/{id}/decision` with no drift; migration
      `20261227120354_add_withdrawals` (regenerated as `20261227172221_add_withdrawals` by
      `E-21`, which is the file at HEAD) applies, rolls back, and reapplies cleanly, and
      `make check-migrations` reports no changes. Every mutant in `scripts/t009_mutants.py` turned
      its test red (the six the review round added belong to `E-21`, and the two this round added
      to `E-22`): crediting the final price -> `TestProviderBalance_CreditsBasePriceOnly`;
      crediting on a rejection -> `TestProviderBalance_NoEntryOnRejection`; dropping a provisioning
      Order from pending -> `TestProviderBalance_PendingUntilAccepted`; counting a claimed earning
      as available -> `TestProviderBalance_ClaimedIsNotAvailable`; claiming a held earning and
      counting it as available -> `TestWithdrawal_HoldAndThresholdBlock`; dropping the threshold ->
      `TestWithdrawal_HoldAndThresholdBlock`; letting a negative balance withdraw ->
      `TestWithdrawal_NegativeBalanceBlocked`; skipping the approval/freeze gate ->
      `TestWithdrawal_UnapprovedProviderBlocked`; reserving a partial amount ->
      `TestWithdrawal_ReservesWholeEarningsOnly`; reporting a repeat as fresh, or a reused key with
      another amount as a replay -> `TestWithdrawal_ReplayedKeyAnswersTheStoredRequest` and
      `TestWithdrawal_ReusedKeyWithAnotherAmountConflicts`; recording a withdrawal without its
      claims -> `TestWithdrawal_RequestWithinPolicy`; dropping the unique claim index, reading every
      Provider's claims, and answering a decision miss as success ->
      `TestWithdrawalRepository_ClaimsAreUniqueAndAtomic`,
      `TestWithdrawalRepository_ClaimedEntryIDsScopesByProvider`, and
      `TestWithdrawalRepository_DecideAnswersFromTheRow`; releasing no claims on a rejection ->
      `TestWithdrawalRepository_ReleaseClaims`; deciding without the actor, or re-deciding a stored
      state -> `TestWithdrawal_DecisionRecordsActor`; accepting a rejection without a reason ->
      `TestWithdrawal_DecisionRefusesOtherStates`; mounting the decision on the provider group,
      renaming the balance route, or deciding as account zero -> `TestWithdrawal_ProviderCannotDecide`,
      `TestSettlementProviderRoutes_UseTheScopedProvider`, and
      `TestWithdrawalDecision_RecordsTheTokenActor`; dropping the balance port ->
      `TestModule_BuildsGraph`; serving a zero balance on the profile ->
      `TestProviderMe_ReturnsTheMembershipProvider`; crediting with no hold ->
      `TestWalletCredit_WritesHeldEarning`; and renaming a withdrawal or claim column ->
      `TestWithdrawalRepository_EveryColumnHasAWriter` and
      `TestWithdrawalClaimRepository_EveryColumnHasAWriter`. Proofs: those tests plus
      `TestWithdrawal_UnapprovedProviderBlocked` and `TestWithdrawal_RequestWithinPolicy`
    - PR/commit: `bf40868`, `5c299fd`, `f410ddb`, `3effb80`
    - Deviations: `AC-SETTLE-010` is the block's only criterion the coverage table assigns a
      different primary owner (T-013, PostgreSQL). The exclusivity it names is implemented and
      proved here at the layers SQLite can observe: `withdrawal_claims.ledger_entry_id` is unique
      in the migration and the entity (`TestWithdrawalRepository_ClaimsAreUniqueAndAtomic`), the
      reservation runs under `LedgerOwner` inside one transaction, and a claimed earning leaves
      available (`TestProviderBalance_ClaimedIsNotAvailable`); the PostgreSQL row-lock proof stays
      `T-013`'s as the coverage row says, and no `TEST_POSTGRES_DSN` test is added here.
      `AC-SETTLE-004` (a refund writes the reversal) is `T-010`'s and is not implemented: the
      settlement derivation pairs a reversal with its earning and a negative balance blocks a
      withdrawal, proved by `TestWithdrawal_NegativeBalanceBlocked`, but nothing writes a reversal
      in this ticket. `ADR 0010` records the reservation rule the contract left open: a withdrawal
      reserves whole earnings oldest first and succeeds only when their total equals the requested
      amount, so the stored, requested, and paid amounts are one number; an amount the whole
      earnings cannot hit exactly is `409 SETTLEMENT_BLOCKED` instead of being rounded, and a
      repeated key with the same amount answers `200` with the stored row (contract revision 17).
      `API-SETTLE-004`'s `reason` is validated (5–300 on a rejection) and logged with the actor, not
      stored: the design's `withdrawals` table has no column for it and `API-SETTLE-003` does not
      render it. The earning entry is written by `wallet.Credit`, called from `order`'s `Applied`
      acknowledgement inside the same transaction, so a crash cannot leave an active Order without
      its earning; `NewWalletService` gained `*config.Config` for `marketplace.provider_hold`, and
      `wallet` remains the only writer of the ledger. `ProviderBalance.pending` counts the Orders
      that can still be credited (`paid`, `provisioning`, `manual_review`) through a
      `settlement.PendingGateway` that `order.Module` implements. `API-PROV-005`'s embedded balance
      is now the settlement derivation through a `provider.BalanceGateway` that
      `settlement.Module` implements, so the two balance surfaces cannot disagree; design revision
      8 records both ports. The review round reworked the reservation's failure answers: the
      repository, not the service, translates each unique index into the sentinel that names the
      lost race (a repeated key versus a claim another withdrawal took), a lost claim answers `409
      SETTLEMENT_BLOCKED` instead of a `500`, and a decision that loses the conditional write
      answers the stored target from the row (ADR 0008, ADR 0009). The `Idempotency-Key` window now
      has one definition (`internal/pkg/idempotency`), shared with `order.Checkout`; the un-earned
      Order states are one predicate on `OrderStatus` (`Uncredited`), read by both the acknowledgement
      path and the pending sum; settlement reads the ledger through a narrow `LedgerReader`; and
      `withdrawal_claims` records `created_at` only, like `provider_members`.

- [x] `T-010` Add the Order timeline and Customer-Service surfaces
  - Jira: [#37](https://github.com/novriyantoAli/wifi-store/issues/37)
  - Depends on: `T-008`
  - Requirements: `REQ-ORDER-004`, `REQ-SETTLE-001`
  - Acceptance criteria: `AC-ORDER-019`, `AC-SETTLE-004`
  - Contract operations: `API-ORDER-003`, `API-ORDER-004`, `API-CS-001`, `API-CS-002`
  - Scope: timeline writes on every transition; CS search by account, provider, phone, status;
    refund with reversal entry and cap; owner/provider/CS visibility rules.
  - Verification: `go test ./internal/application/order/... ./internal/application/settlement/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/order/... ./internal/application/settlement/...`,
      `go test -race -count=1 ./...`, `python3 scripts/mutant_run.py scripts/t010_mutants.py`,
      `make verify`, `make swagger-gen`
    - Result: order and settlement packages `ok`; full suite `ok` under `-race`; `make verify`
      clean (gofmt silent, vet silent, lint `0 issues`, every repo check passes); Swagger
      regenerated for `GET /orders`, `GET /orders/{id}`, `GET /cs/orders`, and
      `POST /cs/orders/{id}/refund` with no drift; all 17 mutants in `scripts/t010_mutants.py`
      red (13 in `E-23`, the four review proofs in `E-24`). Proofs:
      `TestOrderTimeline_VisibleToOwnerAndCustomerService`, `TestOrderRead_VisibilityRules`,
      `TestOrderList_ScopesToOwnerAndPaginates`, `TestCsOrderSearch_FiltersOrders`,
      `TestOrderRefund_WritesReversalEntry`, `TestOrderRefund_RepeatIsIdempotent`,
      `TestOrderRefund_UncreditedOrderWritesNoProviderEntry`,
      `TestOrderRefund_RefusesIneligibleOrders`, `TestProviderGateway_MapsMembershipAnswers`,
      `TestWalletReverse_MayTakeProviderBalanceNegative`, and the handler proofs
      `TestOrderRead_ReturnsTimeline`, `TestOrderList_UsesPrincipalAndQuery`,
      `TestCsOrderSearch_ForwardsFilters`, `TestOrderRefund_ForwardsActorRoleAndReason`,
      `TestOrderRefund_InvalidBodyIsBadRequest`, `TestCustomerServiceGroup_RejectsCustomerAndProvider`
      (see `E-23` and `E-24`)
    - PR/commit: `d86bef0`, `53ba52f`
    - Deviations: a Customer-Service refund sets the Order to `rejected` and retires an open
      credential so a pull document cannot serve a refunded Order; both side effects and the
      operator attribution are recorded in contract revision 18 and design revision 9. The
      `AC-ORDER-019` and `AC-SETTLE-004` proofs live at the service seams over the real SQLite
      repositories and also drive the handler routes, not in `test/integration`; the HTTP
      integration suite pins route mounting and anonymous rejection. CS search resolves an exact
      phone through the user domain's repository behind `order.service.AccountGateway`, so the
      Order repository reads no other domain's table. The refund cap is the configured
      `marketplace.adjustment_cap` compared with the Order's `final_price`; `paid` and `cancelled`
      Orders are refused before the cap, and a `rejected` Order answers `200` with
      `refunded: false`.

- [x] `T-011` Wire the foundation: configuration, result codes, secretbox, and Swagger
  - Jira: [#26](https://github.com/novriyantoAli/wifi-store/issues/26)
  - Depends on: `None` — this ticket runs before every domain ticket
  - Requirements: all (enabling work)
  - Acceptance criteria: none directly; supplies the others
  - Contract operations: all
  - Scope: `config.MarketplaceConfig`; the five new stable codes; `internal/pkg/secretbox`;
    modules in `providers.go`; the public route group for Storefront and captive sessions;
    `ResultSink` registration; Swagger regeneration. **Migration policy:** this ticket adds
    no tables. Each domain ticket registers its own entities in
    `internal/server/migration` (`entities()`, `ListTableEntity()`) and adds its own Atlas
    migration via `make migrate-diff`, so no two tickets edit the same migration file.
  - Verification: `make build`, `go vet ./...`, `make swagger-gen`, and a booted API against
    PostgreSQL with `database.sync: false` showing the five codes and the public route group
    registered (no migration is generated by this ticket)
  - Completion evidence:
    - Status: Complete
    - Command/test: `make build`, `go vet ./...`, `make swagger-gen`, `go test ./...`, `make lint`;
      booted `./bin/vibe-ddd-golang` against PostgreSQL with `database.sync: false`
    - Result: build ok; vet silent; lint `0 issues`; all packages `ok`; Swagger regenerated with
      the five codes and no route drift; `/healthz` `200`; public `POST /api/v1/auth/register`
      `400 INVALID_PAYLOAD` (no bearer) while protected `GET /api/v1/users` `401 UNAUTHORIZED`;
      `/swagger/doc.json` lists all five codes (see `E-01`)
    - PR/commit: `c2c3286`
    - Deviations: `provisioning.ResultSink` and each domain's repository/service/handler land with
      the owning domain ticket (T-001–T-008), because those types do not exist yet. This ticket
      registers a placeholder module package per marketplace domain in `providers.go` and exposes
      the public route group, so domain tickets add providers and routes without touching
      composition again.

- [x] `T-012` Integrate the hotspot template Storefront and status polling
  - Jira: [#35](https://github.com/novriyantoAli/wifi-store/issues/35)
  - Depends on: `T-006`, `T-007`
  - Requirements: `REQ-STORE-001`, `REQ-STORE-002`, `REQ-ORDER-003`
  - Acceptance criteria: `AC-STORE-001`, `AC-STORE-004`, `AC-STORE-012`, `AC-ORDER-015`,
    `AC-ORDER-017`
  - Contract operations: `API-STORE-001`, `API-STORE-003`, `API-STORE-004`
  - Scope: `config/data/voucher.js` gains `providerKey` and `storefrontPath`; product list renders
    `final_price`; credential status polling with `visibilitychange` handling; no cookies, no
    `localStorage`, no off-site redirect; QR rendered from `qr_string`.
  - Verification: manual page walk against the booted API (recorded in the evidence log)
  - Completion evidence:
    - Status: Complete
    - Command/test: booted `./bin/vibe-ddd-golang` against PostgreSQL with `database.sync: false`
      and walked the rendered `login.html` (RouterOS placeholders substituted by a local stub) in
      headless Chromium — Storefront render, suspended Storefront, Captive Session open and
      reload-resume with re-bind, `visibilitychange` polling, Login + Wallet + Order checkout,
      pull-script fetch and `applied` acknowledgement, credential auto-login, stale-cookie
      checkout repeat, local QR decode with jsQR — then `go test ./internal/pkg/middleware/ -count=1`,
      `make verify`, `make check`
    - Result: `TestCors_PreflightAllowsPortalHeaders` `ok`; `make verify` clean (gofmt silent, vet
      silent, lint `0 issues`, full suite `ok` under `-race`, every repo check passes); `make check`
      passes. The walk observed: Storefront rendered `final_price` and specifications with no private
      fields (AC-STORE-001); `sales_suspended` kept the Product listed with the notice and a disabled
      buy button (AC-STORE-004); the Captive Session id travelled in the URL and a reload re-bound
      the same session without spending budget or minting a new one; hiding the page paused status
      reads and returning to it read immediately; the active Order rendered the credential and
      submitted the hidden RouterOS form with the CHAP-hashed password, while the provisioning Order
      rendered no password and another session saw `order: null` (AC-ORDER-015, AC-ORDER-017); the
      checkout calls answered identically with and without a stale cookie, no page request carried a
      Cookie header, and cookies/localStorage/sessionStorage stayed empty (AC-STORE-012); `renderQr`
      produced a locally built SVG that jsQR decoded back to the exact `qr_string`. See `E-25`.
    - PR/commit: `b743f16`, `cf88c4d`, `0556a51`
    - Deviations: the page also carries the in-page checkout flow (Login, Registration + OTP, Wallet,
      Top-Up QR, Order submit) because removing the off-site `appBaseUrl` purchase redirect leaves
      buying in the page and AC-STORE-012 repeats checkout end to end; the Top-Up request/read is
      wired to API-WALLET-002/003, whose routes arrive with `T-005`, so only the local QR rendering
      from `qr_string` was walked here and the walk seeded the Wallet with a ledger credit.
      `middleware.CorsMiddleware` now allows `Idempotency-Key` (contract revision 19) so the
      router-origin page's preflighted checkout calls are not blocked. The vendor template script
      reads `document.cookie` and `localStorage['cart']` for its decorative widgets, so
      `assets/portal-storage.js` runs first on `login.html` and `status.html` and makes both inert
      without editing `app.min.js`. The old `/packages` and `/active-period` template contract was
      removed; `status.html` renders the Storefront read-only. The page renders the Hotspot
      Credential before auto-submitting it, only while the Order is `active`, and `assets/qrcode.js`
      vendors `qrcode-generator` 1.4.4 (MIT) with `assets/qrcode.LICENSE.txt`.

- [x] `T-013` Prove the concurrency claims on PostgreSQL
  - Jira: [#38](https://github.com/novriyantoAli/wifi-store/issues/38)
  - Depends on: `T-007`, `T-009`
  - Requirements: `REQ-WALLET-001`, `REQ-ORDER-001`, `REQ-SETTLE-002`
  - Acceptance criteria: `AC-WALLET-004`, `AC-ORDER-005`, `AC-SETTLE-010`
  - Contract operations: `API-ORDER-001`, `API-SETTLE-002`
  - Scope: the three row-lock / unique-claim tests, each skipped without `TEST_POSTGRES_DSN` and
    run by the CI `migrate` job; mutation check that removing the lock or the claim index turns
    each test red.
  - Verification: `make test-integration-pg` and the same three tests under
    `TEST_POSTGRES_DSN=… go test ./test/integration/ -run Postgres`
  - Completion evidence:
    - Status: Complete
    - Command/test: `make test-integration-pg`, `TEST_POSTGRES_DSN=… go test ./test/integration/ -run Postgres`,
      `TEST_POSTGRES_DSN=… python3 scripts/t013_mutants.py`, `make verify`
    - Result: against a disposable, migrated PostgreSQL the integration suite passed and
      `TestWallet_DebitConcurrentPostgres`, `TestCheckout_ConcurrentIdempotencyPostgres`, and
      `TestWithdrawal_ConcurrentClaimsPostgres` all passed under `-race` and skipped without
      `TEST_POSTGRES_DSN`; `make verify` was clean (gofmt silent, vet silent, lint `0 issues`, full
      suite `ok` under `-race`, every repo check passes). Every mutant in `scripts/t013_mutants.py`
      turned its declared test red: dropping the ledger row lock -> `TestWallet_DebitConcurrentPostgres`;
      dropping `idx_orders_account_idempotency` -> `TestCheckout_ConcurrentIdempotencyPostgres`;
      dropping `idx_withdrawal_claims_ledger_entry_id` -> `TestWithdrawal_ConcurrentClaimsPostgres`;
      dropping both the withdrawal row lock and the claim index -> `TestWithdrawal_ConcurrentClaimsPostgres`
      (see `E-28`).
    - PR/commit: `58226ce`, `e325cb2`
    - Deviations: the withdrawal service has two independent guards for `AC-SETTLE-010` (the
      Provider ledger row lock and `withdrawal_claims.ledger_entry_id`), so removing the row lock
      alone leaves `TestWithdrawal_ConcurrentClaimsPostgres` green while the claim index refuses the
      second reservation. The test proves the claim index in its own repository phase, proves
      exclusivity breaks when both guards are removed, and the wallet row lock and the order
      idempotency index each turn their test red on their own.

- [ ] `T-014` Run the portal device matrix and lock adapter fixtures
  - Jira: [#39](https://github.com/novriyantoAli/wifi-store/issues/39)
  - Depends on: `T-012`
  - Requirements: `REQ-STORE-002`
  - Acceptance criteria: `AC-STORE-006`, `AC-STORE-009`
  - Contract operations: `API-STORE-002`
  - Scope: iOS 15–18 (CNA, Safari) and Android 10–15 (CPL, Chrome, Samsung Internet, WebView)
    recorded for: HTTPS fetch inside the walled garden, custom-scheme navigation, `localStorage`
    persistence, timer throttling in the background, and MAC stability across logins; RouterOS
    versions accepted for `fetch` + `import`, captured as golden fixtures.
  - Verification: matrix table recorded in the evidence log; fixtures committed with `T-008`
  - Completion evidence: Status: Not started · Command: — · Result: — · Deviations: —

- [ ] `T-015` Final verification
  - Jira: [#40](https://github.com/novriyantoAli/wifi-store/issues/40)
  - Depends on: `T-013`, `T-014`
  - Requirements: all
  - Acceptance criteria: all 80
  - Contract operations: all 31
  - Scope: whole-feature gates.
  - Verification:
    - `make build` — pending.
    - `go vet ./...` — pending.
    - `make test` — pending.
    - `make lint` — pending.
    - `make swagger-gen` and contract diff — pending.
    - `TEST_POSTGRES_DSN=… go test -count=1 -race ./...` — pending.
    - `bash scripts/repo-map-check.sh` and `bash scripts/agentic-docs-check.sh` — pending.
  - Completion evidence: Status: Not started · Command: — · Result: — · Deviations: —

## Final Verification

- [ ] Every acceptance criterion has passing evidence.
- [ ] No externally observable behavior lacks a requirement ID.
- [ ] No out-of-scope behavior was implemented (Transfer, RADIUS, usage accounting, cart, coupons).
- [ ] Required ADRs (0003–0006) match the implementation.
- [ ] Generated Swagger matches the approved contract for all 31 operations.
- [ ] Applicable tests, build, lint, and generated-file checks pass.
- [ ] Migration generated, applied, and verified; the API booted with `database.sync: false` and the
  portal flow walked (fake gateway callback, fake provider adapter).
- [ ] PostgreSQL-only concurrency claims pass under `TEST_POSTGRES_DSN`.
- [ ] Device matrix recorded and RouterOS fixtures committed.
- [ ] Deviations are recorded in the design and ADRs rather than only here.

## Approval

- [ ] Requirements and design are Approved and revision-pinned above.
- [ ] Applicable API contract is Approved and revision-pinned above.
- [ ] Every acceptance criterion has exactly one evidence owner.
- [ ] Every task has bounded scope, dependencies, tracker mapping, and verification.
- [ ] Task graph includes all required work and ends at Final Verification.
- [ ] No task introduces behavior or architectural rationale absent from predecessor artifacts.
- **Approved by**: Product owner (grill session), delivery plan
- **Approved at**: 2026-12-23
