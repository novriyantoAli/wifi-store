from mutant_run import Case

WALLET = "./internal/application/wallet/service/"
TRIPAY = "./internal/pkg/tripay/"

# One case per proof T-005 declares: removing the rule the test covers must turn
# that test red (CODING_STANDARDS.md, "A test is evidence only once it can fail").
CASES = [
    Case(
        label="omit the locally renderable QR payload",
        file="internal/application/wallet/service/wallet.money.go",
        old="\t\tQRString:  topup.QRString,",
        new='\t\tQRString:  "",',
        package=WALLET,
        tests=["TestTopUpRequest_ReturnsLocalQr"],
    ),
    Case(
        label="ignore the configured Top-Up bounds",
        file="internal/application/wallet/service/wallet.money.go",
        old="\tif req.Amount < min || req.Amount > max {",
        new="\tif min > max {",
        package=WALLET,
        tests=["TestTopUpRequest_Bounds"],
    ),
    Case(
        label="accept a callback with an invalid signature",
        file="internal/application/wallet/service/wallet.money.go",
        old="\tif !s.gateway.VerifyCallbackSignature(rawBody, signature) {",
        new="\tif false {",
        package=WALLET,
        tests=["TestTripayCallback_RejectsBadSignature"],
    ),
    Case(
        label="answer an unmatched callback as a conflict instead of not found",
        file="internal/application/wallet/service/wallet.money.go",
        old=(
            "\ttopup, err := s.topups.FindByReference(ctx, payload.MerchantRef)\n"
            "\tif err != nil {\n"
            "\t\tif database.IsNotFound(err) {\n"
            '\t\t\treturn nil, response.NewNotFoundException("top-up not found")'
        ),
        new=(
            "\ttopup, err := s.topups.FindByReference(ctx, payload.MerchantRef)\n"
            "\tif err != nil {\n"
            "\t\tif database.IsNotFound(err) {\n"
            '\t\t\treturn nil, response.NewConflictException("top-up not found")'
        ),
        package=WALLET,
        tests=["TestTripayCallback_UnknownReference"],
    ),
    Case(
        label="report a duplicate callback as freshly credited",
        file="internal/application/wallet/service/wallet.money.go",
        old=(
            "\tif topup.Status == entity.TopUpStatusPaid {\n"
            "\t\treturn &dto.CallbackResponse{Credited: false}, nil\n"
            "\t}"
        ),
        new=(
            "\tif topup.Status == entity.TopUpStatusPaid {\n"
            "\t\treturn &dto.CallbackResponse{Credited: true}, nil\n"
            "\t}"
        ),
        package=WALLET,
        tests=["TestTripayCallback_DuplicateCreditsOnce"],
    ),
    Case(
        label="credit a callback whose amount differs",
        file="internal/application/wallet/service/wallet.money.go",
        old="\tif payload.TotalAmount != topup.Amount {",
        new="\tif false {",
        package=WALLET,
        tests=["TestTripayCallback_AmountMismatch"],
    ),
    Case(
        label="credit an expired Top-Up",
        file="internal/application/wallet/service/wallet.money.go",
        old="\tif effectiveTopUpStatus(topup, now) == entity.TopUpStatusExpired {",
        new="\tif false && effectiveTopUpStatus(topup, now) == entity.TopUpStatusExpired {",
        package=WALLET,
        tests=["TestTripayCallback_ExpiredTopUp"],
    ),
    Case(
        label="record a manual Top-Up without its operator",
        file="internal/application/wallet/service/wallet.money.go",
        old=(
            "\t\t\tactor := actorID\n"
            "\t\t\treturn &entity.LedgerEntry{\n"
            "\t\t\t\tOwnerType:     owner.Type,\n"
            "\t\t\t\tOwnerID:       owner.ID,\n"
            "\t\t\t\tKind:          entity.KindTopUp,"
        ),
        new=(
            "\t\t\tactor := uint(1)\n"
            "\t\t\treturn &entity.LedgerEntry{\n"
            "\t\t\t\tOwnerType:     owner.Type,\n"
            "\t\t\t\tOwnerID:       owner.ID,\n"
            "\t\t\t\tKind:          entity.KindTopUp,"
        ),
        package=WALLET,
        tests=["TestManualTopUp_RecordsActor"],
    ),
    Case(
        label="skip the Customer-Service adjustment cap",
        file="internal/application/wallet/service/wallet.money.go",
        old=(
            "\tif role != userEntity.UserRoleAdmin &&\n"
            "\t\toutsideAdjustmentCap(amount, s.cfg.Marketplace.AdjustmentCap) {"
        ),
        new="\tif false {",
        package=WALLET,
        tests=["TestWalletAdjust_CapAppliesToCustomerService"],
    ),
    Case(
        label="apply the adjustment cap to Admin too",
        file="internal/application/wallet/service/wallet.money.go",
        old=(
            "\tif role != userEntity.UserRoleAdmin &&\n"
            "\t\toutsideAdjustmentCap(amount, s.cfg.Marketplace.AdjustmentCap) {"
        ),
        new="\tif outsideAdjustmentCap(amount, s.cfg.Marketplace.AdjustmentCap) {",
        package=WALLET,
        tests=["TestWalletAdjust_CapAppliesToCustomerService"],
    ),
    Case(
        label="accept any callback signature",
        file="internal/pkg/tripay/client.go",
        old="\treturn hmac.Equal([]byte(expected), []byte(provided))",
        new="\treturn hmac.Equal([]byte(expected), []byte(expected))",
        package=TRIPAY,
        tests=["TestClient_VerifyCallbackSignature"],
    ),
]
