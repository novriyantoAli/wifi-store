from mutant_run import Case

ORDER_SVC = "./internal/application/order/service/"
ORDER_REPO = "./internal/application/order/repository/"
WALLET_SVC = "./internal/application/wallet/service/"

# One case per proof this ticket declares: removing the rule the test covers must
# turn that test red (CODING_STANDARDS.md, "A test is evidence only once it can
# fail").
CASES = [
    Case(
        label="hide the timeline from Customer Service",
        file="internal/application/order/service/order.service.go",
        old="\tcase userEntity.UserRoleAdmin, userEntity.UserRoleCustomerService:",
        new="\tcase userEntity.UserRoleAdmin:",
        package=ORDER_SVC,
        tests=["TestOrderTimeline_VisibleToOwnerAndCustomerService"],
    ),
    Case(
        label="let a provider user read another provider's order",
        file="internal/application/order/service/order.service.go",
        old="\t\tif providerID != order.ProviderID {",
        new="\t\tif false && providerID != order.ProviderID {",
        package=ORDER_SVC,
        tests=["TestOrderRead_VisibilityRules"],
    ),
    Case(
        label="show another account's order to a customer",
        file="internal/application/order/service/order.service.go",
        old=(
            "\tdefault:\n"
            "\t\treturn response.NewNotFoundException(\"order not found\")\n"
            "\t}\n"
            "}"
        ),
        new=(
            "\tdefault:\n"
            "\t\treturn nil\n"
            "\t}\n"
            "}"
        ),
        package=ORDER_SVC,
        tests=["TestOrderRead_VisibilityRules"],
    ),
    Case(
        label="match the phone filter as a substring",
        file="internal/application/order/repository/order.repo.go",
        old="Where(\"phone = ?\", filter.Phone)",
        new="Where(\"phone LIKE ?\", \"%\"+filter.Phone+\"%\")",
        package=ORDER_SVC,
        tests=["TestCsOrderSearch_FiltersOrders"],
    ),
    Case(
        label="ignore the account scope on the order list",
        file="internal/application/order/repository/order.repo.go",
        old="\tif filter.AccountID != 0 {",
        new="\tif false && filter.AccountID != 0 {",
        package=ORDER_SVC,
        tests=["TestOrderList_ScopesToOwnerAndPaginates"],
    ),
    Case(
        label="let Customer Service refund a paid order",
        file="internal/application/order/entity/order.entity.go",
        old=(
            "\treturn []OrderStatus{\n"
            "\t\tOrderStatusProvisioning,\n"
            "\t\tOrderStatusActive,"
        ),
        new=(
            "\treturn []OrderStatus{\n"
            "\t\tOrderStatusPaid,\n"
            "\t\tOrderStatusProvisioning,\n"
            "\t\tOrderStatusActive,"
        ),
        package=ORDER_SVC,
        tests=["TestOrderRefund_RefusesIneligibleOrders"],
    ),
    Case(
        label="skip the wallet refund on a Customer-Service refund",
        file="internal/application/order/service/order.service.go",
        old=(
            "\t\tif _, err := s.wallet.Refund(txCtx, &walletService.RefundInput{\n"
            "\t\t\tAccountID:   order.AccountID,\n"
            "\t\t\tReferenceID: order.ID,\n"
            "\t\t\tMemo:        reason,\n"
            "\t\t}); err != nil {\n"
            "\t\t\treturn err\n"
            "\t\t}"
        ),
        new="\t\t// wallet refund skipped",
        package=ORDER_SVC,
        tests=["TestOrderRefund_WritesReversalEntry"],
    ),
    Case(
        label="write a positive reversal instead of the negative debt",
        file="internal/application/wallet/service/wallet.service.go",
        old="\t\t\t\tAmount:        -earning.Amount,",
        new="\t\t\t\tAmount:        earning.Amount,",
        package=ORDER_SVC,
        tests=["TestOrderRefund_WritesReversalEntry"],
    ),
    Case(
        label="apply the Customer-Service cap to Admin too",
        file="internal/application/order/service/order.service.go",
        old="\tif role != userEntity.UserRoleAdmin && order.FinalPrice > s.adjustmentCap() {",
        new="\tif order.FinalPrice > s.adjustmentCap() {",
        package=ORDER_SVC,
        tests=["TestOrderRefund_RefusesIneligibleOrders"],
    ),
    Case(
        label="report a repeat refund as fresh money",
        file="internal/application/order/service/order.service.go",
        old=(
            "\treturn &dto.RefundResponse{\n"
            "\t\tOrderID:  order.ID,\n"
            "\t\tStatus:   order.Status.String(),\n"
            "\t\tRefunded: false,\n"
            "\t}, true"
        ),
        new=(
            "\treturn &dto.RefundResponse{\n"
            "\t\tOrderID:  order.ID,\n"
            "\t\tStatus:   order.Status.String(),\n"
            "\t\tRefunded: true,\n"
            "\t}, true"
        ),
        package=ORDER_SVC,
        tests=["TestOrderRefund_RepeatIsIdempotent"],
    ),
    Case(
        label="leave the credential open on a Customer-Service refund",
        file="internal/application/order/service/order.service.go",
        old=(
            "\t\tif err := s.provisioning.Release(txCtx, order.ID); err != nil {\n"
            "\t\t\treturn err\n"
            "\t\t}\n"
            "\t\tif err := s.repo.AppendEvent(txCtx, &entity.OrderEvent{\n"
            "\t\t\tOrderID: order.ID,\n"
            "\t\t\tStatus:  entity.OrderStatusRejected,"
        ),
        new=(
            "\t\tif err := error(nil); err != nil {\n"
            "\t\t\treturn err\n"
            "\t\t}\n"
            "\t\tif err := s.repo.AppendEvent(txCtx, &entity.OrderEvent{\n"
            "\t\t\tOrderID: order.ID,\n"
            "\t\t\tStatus:  entity.OrderStatusRejected,"
        ),
        package=ORDER_SVC,
        tests=["TestOrderRefund_WritesReversalEntry"],
    ),
    Case(
        label="answer a missing provider membership as an internal error",
        file="internal/application/order/service/order.service.go",
        old="\t\tif errors.Is(err, middleware.ErrNoMembership) {",
        new="\t\tif false {",
        package=ORDER_SVC,
        tests=["TestProviderGateway_MapsMembershipAnswers"],
    ),
    Case(
        label="write a reversal for an order that was never credited",
        file="internal/application/wallet/service/wallet.service.go",
        old="\t\t\t\t\treturn nil, errNoEntryToReverse",
        new="\t\t\t\t\treturn &entity.LedgerEntry{OwnerType: owner.Type, OwnerID: owner.ID, Kind: entity.KindReversal, Amount: -1, Currency: entity.CurrencyIDR, ReferenceType: entity.ReferenceTypeOrder, ReferenceID: req.OrderID}, nil",
        package=ORDER_SVC,
        tests=["TestOrderRefund_UncreditedOrderWritesNoProviderEntry"],
    ),
]
