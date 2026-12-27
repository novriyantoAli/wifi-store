from mutant_run import Case

SERVICE = "./internal/application/provisioning/service/"
ORDER = "./internal/application/order/service/"

CASES = [
    Case(
        label="store the password in plaintext",
        file="internal/application/provisioning/service/provisioning.service.go",
        old="ciphertext, err := s.box.Seal(password, orderAAD(input.OrderID))",
        new="ciphertext, err := password, error(nil)",
        package=SERVICE,
        tests=["TestCheckout_CredentialStoredEncrypted"],
    ),
    Case(
        label="refuse an applied answer from provisioning",
        file="internal/application/order/repository/order.repo.go",
        old='\tcolumns := map[string]any{\n\t\t"status":     to,',
        new='\tcolumns := map[string]any{\n\t\t"status":     entity.OrderStatusProvisioning,',
        package=SERVICE,
        tests=["TestCheckout_GrpcAdapterReturnsActive"],
    ),
    Case(
        label="route a pull provider through gRPC",
        file="internal/application/provisioning/service/adapter.go",
        old="\t\treturn s.Pull, nil",
        new="\t\treturn s.GRPC, nil",
        package=SERVICE,
        tests=["TestCheckout_PullAdapterReturnsProvisioning"],
    ),
    Case(
        label="mint a new username on retry",
        file="internal/application/provisioning/service/provisioning.service.go",
        old="\t\tUsername:    credential.Username,",
        new="\t\tUsername:    credential.Username + strconv.FormatInt(int64(credential.Attempts), 10),",
        package=SERVICE,
        tests=["TestProvisioning_RetryReusesCredential"],
    ),
    Case(
        label="refuse a rejection from provisioning",
        file="internal/application/order/service/result.sink.go",
        old=(
            "\t\tcase entity.OrderStatusPaid, entity.OrderStatusProvisioning:\n"
            "\t\t\t_, moved, err := s.move(txCtx, order, []entity.OrderStatus{order.Status},\n"
            "\t\t\t\tentity.OrderStatusRejected, entity.FailureKindProviderRejected,"
        ),
        new=(
            "\t\tcase entity.OrderStatusPaid:\n"
            "\t\t\t_, moved, err := s.move(txCtx, order, []entity.OrderStatus{order.Status},\n"
            "\t\t\t\tentity.OrderStatusRejected, entity.FailureKindProviderRejected,"
        ),
        package=SERVICE,
        tests=["TestProvisioning_DefinitiveRejectionRefundsOnce"],
    ),
    Case(
        label="exhaust the window on the first failure",
        file="internal/application/provisioning/service/provisioning.service.go",
        old="\tif now.Before(windowEnd) {",
        new="\tif false {",
        package=SERVICE,
        tests=["TestProvisioning_TimeoutKeepsOrderProvisioning"],
    ),
    Case(
        label="measure the window forward",
        file="internal/application/provisioning/repository/credential.repo.go",
        old="\treturn r.claim(ctx, id, \"exhausted_at\", at)",
        new="\treturn false, nil",
        package=SERVICE,
        tests=["TestProvisioning_RetryWindowExhausted"],
    ),
    Case(
        label="resolve any session's latest order",
        file="internal/application/order/repository/order.repo.go",
        old='\t\tWhere("captive_session_id = ?", sessionID).',
        new='\t\tWhere("1 = 1").',
        package=SERVICE,
        tests=["TestSessionStatus_CredentialOnlyForOwningSession"],
    ),
    Case(
        label="re-bind without changing the stored MAC",
        file="internal/application/provisioning/repository/credential.repo.go",
        old='\t\t"bound_mac":  mac,',
        new='\t\t"bound_mac":  gorm.Expr("bound_mac"),',
        package=SERVICE,
        tests=["TestRebind_UpdatesCredentialBinding"],
    ),
    Case(
        label="show a credential before the order is active",
        file="internal/application/order/service/store.gateway.go",
        old="\tif order.Status != entity.OrderStatusActive {",
        new="\tif false {",
        package=SERVICE,
        tests=["TestSessionStatus_NoCredentialBeforeActive"],
    ),
    Case(
        label="render every stored order as active",
        file="internal/application/order/service/store.gateway.go",
        old="\t\tStatus:       order.Status.String(),",
        new="\t\tStatus:       entity.OrderStatusActive.String(),",
        package=SERVICE,
        tests=["TestOrder_ExpiresAfterActivePeriod"],
    ),
    Case(
        label="log the credential ciphertext",
        file="internal/application/provisioning/repository/credential.repo.go",
        old='\t\tzap.Uint("provider_id", credential.ProviderID))',
        new=(
            '\t\tzap.Uint("provider_id", credential.ProviderID),\n'
            '\t\tzap.String("password", credential.PasswordCiphertext))'
        ),
        package=SERVICE,
        tests=["TestLogs_CarryNoCredentialOrAdapterSecret"],
    ),
    Case(
        label="serve answered credentials",
        file="internal/application/provisioning/repository/credential.repo.go",
        old='\t\tWhere("provider_id = ? AND acknowledged_at IS NULL AND closed_at IS NULL", providerID).',
        new='\t\tWhere("provider_id = ? AND closed_at IS NULL", providerID).',
        package=SERVICE,
        tests=["TestPullScript_RendersTheCommittedDocument"],
    ),
    Case(
        label="serve released credentials",
        file="internal/application/provisioning/repository/credential.repo.go",
        old='\t\tWhere("provider_id = ? AND acknowledged_at IS NULL AND closed_at IS NULL", providerID).',
        new='\t\tWhere("provider_id = ? AND acknowledged_at IS NULL", providerID).',
        package=SERVICE,
        tests=["TestPullScript_OmitsReleasedCredentials"],
    ),
    Case(
        label="order the document newest first",
        file="internal/application/provisioning/repository/credential.repo.go",
        old='\t\tWhere("provider_id = ? AND acknowledged_at IS NULL AND closed_at IS NULL", providerID).\n\t\tOrder("order_id ASC").',
        new='\t\tWhere("provider_id = ? AND acknowledged_at IS NULL AND closed_at IS NULL", providerID).\n\t\tOrder("order_id DESC").',
        package=SERVICE,
        tests=["TestPullScript_RendersTheCommittedDocument"],
    ),
    Case(
        label="accept a username from another order",
        file="internal/application/provisioning/repository/credential.repo.go",
        old='\t\tWhere("order_id = ? AND username = ?", orderID, username).',
        new='\t\tWhere("order_id = ?", orderID).',
        package=SERVICE,
        tests=["TestAcknowledge_UsernameMustBelongToOrder"],
    ),
    Case(
        label="count every repeat as accepted",
        file="internal/application/provisioning/entity/credential.entity.go",
        old="func (c *Credential) HasProviderAnswer() bool {\n\treturn c.AcknowledgedAt != nil\n}",
        new="func (c *Credential) HasProviderAnswer() bool {\n\treturn true\n}",
        package=SERVICE,
        tests=["TestAcknowledge_AppliedMovesActiveAndIsIdempotent"],
    ),
    Case(
        label="acknowledge a released credential",
        file="internal/application/provisioning/service/provisioning.service.go",
        old="\t\tif credential.ClosedAt != nil {\n\t\t\treturn response.NewConflictException(\"order is not awaiting provisioning\")\n\t\t}",
        new="\t\tif false {\n\t\t\treturn response.NewConflictException(\"order is not awaiting provisioning\")\n\t\t}",
        package=SERVICE,
        tests=["TestAcknowledge_CancelledOrderConflicts"],
    ),
]

CASES += [
    Case(
        label="drop the credential from the store projection",
        file="internal/application/store/service/store.service.go",
        old="\tif view.Credential != nil {",
        new="\tif false {",
        package="./internal/application/store/service/",
        tests=["TestSessionStatus_ProjectsTheOrderAndCredential"],
    ),
    Case(
        label="re-bind without writing the credential binding",
        file="internal/application/store/service/store.service.go",
        old="\t\tdeliver, bindErr = s.orders.BindCredential(txCtx, sessionID, mac)\n\t\treturn bindErr",
        new="\t\tdeliver, bindErr = false, error(nil)\n\t\treturn bindErr",
        package="./internal/application/store/service/",
        tests=["TestRebind_RecordsTheNewCredentialBinding"],
    ),
    Case(
        label="re-bind a pull credential without reopening it",
        file="internal/application/provisioning/service/provisioning.service.go",
        old="\t\tif credential.HasProviderAnswer() {\n\t\t\tif err := s.repo.ReopenForRebind(ctx, credential.ID, now); err != nil {",
        new="\t\tif false {\n\t\t\tif err := s.repo.ReopenForRebind(ctx, credential.ID, now); err != nil {",
        package=SERVICE,
        tests=["TestRebind_ReopensAnAnsweredPullCredential"],
    ),
    Case(
        label="fail checkout after the payment commit",
        file="internal/application/order/service/order.service.go",
        old="\tif err := s.provision(ctx, order, quote, session); err != nil {",
        new="\tif err := s.provision(ctx, order, quote, session); err != nil {\n\t\treturn nil, err",
        package=SERVICE,
        tests=["TestCheckout_ProvisioningFailureAnswersThePaidOrder"],
    ),
]

CASES += [
    Case(
        label="leave the retry scheduled after an applied answer",
        file="internal/application/provisioning/repository/credential.repo.go",
        old="func (r *credentialRepository) ClearScheduledRetry(\n\tctx context.Context, id uint, at time.Time,\n) error {\n\treturn r.db.WithContext(ctx).\n\t\tModel(&entity.Credential{}).\n\t\tWhere(\"id = ?\", id).\n\t\tUpdates(map[string]any{\n\t\t\t\"next_attempt_at\": nil,",
        new="func (r *credentialRepository) ClearScheduledRetry(\n\tctx context.Context, id uint, at time.Time,\n) error {\n\treturn r.db.WithContext(ctx).\n\t\tModel(&entity.Credential{}).\n\t\tWhere(\"id = ?\", id).\n\t\tUpdates(map[string]any{\n\t\t\t\"next_attempt_at\": time.Now(),",
        package=SERVICE,
        tests=["TestAcknowledge_AppliedClearsScheduledRetry"],
    ),
    Case(
        label="swallow a failed credential write during re-bind",
        file="internal/application/store/service/store.service.go",
        old="\t\tdeliver, bindErr = s.orders.BindCredential(txCtx, sessionID, mac)\n\t\treturn bindErr",
        new="\t\tdeliver, bindErr = s.orders.BindCredential(txCtx, sessionID, mac)\n\t\tif bindErr != nil {\n\t\t\tbindErr = nil\n\t\t}\n\t\treturn bindErr",
        package="./internal/application/store/service/",
        tests=["TestRebind_CredentialFailureRollsBackTheBudget"],
    ),
    Case(
        label="skip the redelivery after a re-bind",
        file="internal/application/store/service/store.service.go",
        old="\tif deliver {",
        new="\tif deliver && false {",
        package="./internal/application/store/service/",
        tests=["TestRebind_RecordsTheNewCredentialBinding"],
    ),
    Case(
        label="leave a dollar unescaped in the RouterOS document",
        file="internal/application/provisioning/service/document.go",
        old="strings.NewReplacer(`\\`, `\\\\`, `\"`, `\\\"`, `$`, `\\$`)",
        new="strings.NewReplacer(`\\`, `\\\\`, `\"`, `\\\"`)",
        package=SERVICE,
        tests=["TestPullScript_RendersTheCommittedDocument"],
    ),
]
