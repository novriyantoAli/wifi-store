# WiFi Store

The WiFi Store is a marketplace where **Providers** sell internet **Products** to **Customers** who
pay from their **Wallet**. The backend owns accounts, wallets, orders, and provider settlement; the
hotspot templates under `KOPINETGO-2024/` are presentation only.

## Language

**Account**:
The record that owns a phone number and an **Order** history. Represented by the `User`
entity; an Account is never created without a verified phone number transitions.
_Avoid_: Profile, member, subscriber, customer record

**Customer**:
A person who buys internet **Products** from **Providers** through the store.
_Avoid_: Client, user (use Account), buyer

**Phone Number**:
The login identity of an **Account**, stored in canonical E.164 form (`+62…`). Two Accounts
never share a Phone Number.
_Avoid_: MSISDN, mobile, WhatsApp number, username

**Registration**:
The two-step act of creating an **Account**: submitting name, phone, and password, then proving
ownership of the Phone Number with an **OTP Challenge**.
_Avoid_: Sign-up, onboarding, enrollment

**OTP Challenge**:
A short-lived one-time code bound to one Phone Number and one **Registration**. Only its hash is
stored; the code itself is delivered by SMS.
_Avoid_: Token, PIN, verification link, magic code

**Login**:
Authentication of an active **Account** with its Phone Number and password. Never a **Hotspot Login**.
_Avoid_: Sign-in (except in UI copy), auth

**Access Token**:
A short-lived signed JWT proving a **Principal** to the API.
_Avoid_: Bearer token, ID token, API key

**Refresh Token**:
A long-lived opaque credential that can be exchanged once for a new token pair. Presenting it
rotates it; a rotated token is dead.
_Avoid_: Session key, remember-me token

**Session**:
The chain of rotated **Refresh Tokens** belonging to one Login on one device. Logging out ends a
Session, or every Session of an Account.
_Avoid_: Device, connection, cookie

**Principal**:
The authenticated caller of a request: an **Account** id plus its **Role**, derived from the
Access Token. For a `provider` Role, the **Provider** id is added per request from
`provider_members`, never from the token.
_Avoid_: Current user, identity context

**Role**:
The authorisation level carried in the Access Token. Values: `customer`, `admin`, `provider`,
`customer_service`. A `provider` Role always belongs to exactly one **Provider**.
_Avoid_: Permission, group, scope

**Account Status**:
The lifecycle state of an **Account**: `pending` before the Phone Number is verified, `active`
afterwards, `suspended` when access is withdrawn.
_Avoid_: Verified flag, enabled, deleted

**Lockout**:
A temporary refusal of **Login** after repeated wrong passwords, independent of Account Status.
_Avoid_: Ban, block, freeze

**SMS Gateway**:
The vendor that delivers an **OTP Challenge** code.
_Avoid_: SMS provider, SMS service

### Provider network

**Admin**:
A person who runs the marketplace itself: approves or rejects **Providers**, sets the **Margin**,
flips the selling and settlement switches, and decides **Settlement** requests. Holds the `admin`
**Role**, and may not approve a **Provider** it owns.
_Avoid_: Superuser, root, operator (that is **Customer Service**), owner
**Customer Service**:
A person who operates the store on the dealer's behalf: judges disputed **Orders** and corrects
**Wallet** and **Provider Balance** amounts within limits.
_Avoid_: Support, helpdesk, operator, CS agent

**Provider**:
A hotspot operator that sells internet **Products** through the store, publishing each **Product**
with its own specifications, and is paid for the access sold at its hotspots.
_Avoid_: Operator, tenant, merchant, partner, reseller, Group (ADR 0007 uses it for the same thing)

**Provider User**:
A person who acts for one **Provider**, authenticated as an **Account** with the `provider` **Role**.
_Avoid_: Admin, owner, staff login

**Hotspot Login**:
Authentication of a **Hotspot Credential** at a **Provider**'s router.
_Avoid_: Login (for Account auth), portal sign-in

**Captive Session**:
A customer's unauthenticated presence at a **Provider**'s hotspot, referenced by the **Storefront**
when an **Order** is started there, together with the **Portal Runtime** that presented the page.
_Avoid_: Portal session, device session, browser session

**Portal Runtime**:
The browser environment that presents a **Storefront** to a **Captive Session**. The vocabulary is
closed: `captive_assistant` (the operating system's captive sheet), `captive_login_app`, `browser`,
`in_app_webview`, or `unknown` for a User-Agent nothing recognises. It decides whether the customer
can be handed off to the application — only `browser` may — and whether anything can be stored on
the device.
_Avoid_: Browser, user agent, WebView

**Hotspot Credential**:
The username and password a **Provider**'s router accepts at **Hotspot Login**.
_Avoid_: Voucher code, voucher, coupon, access code

### Commerce

**Wallet**:
An **Account**'s prepaid balance in the store, used to pay for **Orders**.
_Avoid_: Saldo, credit, deposit, e-money

**Ledger Entry**:
One append-only money movement belonging to a **Wallet** or **Provider Balance**. A balance is the
sum of its owner's entries; an entry is never edited or deleted.
_Avoid_: Transaction, balance change, mutation

**Ledger Account**:
The conceptual aggregate of one **Ledger Owner**'s entries. It has no stored balance and no table
of its own; the balance is derived from the entries.
_Avoid_: Balance row, wallet table

**Ledger Owner**:
The **Account** or **Provider** a **Ledger Entry** belongs to. One ledger table serves both, told
apart by the owner type.
_Avoid_: Account (when the Provider case matters), owner id

**Top-Up**:
Money added to a **Wallet**.
_Avoid_: Deposit, refill, isi ulang, top up (as noun)

**Refund**:
An **Order**'s final price returned to the paying **Wallet**: when the Order is canceled before
dispatch, when provisioning rejects it, or by **Customer Service** on a reviewed Order. A **Ledger
Entry** of kind `refund`, signed positive; a Provider earning's counterpart is a reversal, not a
refund.
_Avoid_: Reversal, chargeback, cashback

**Order Status**:
The closed set an **Order** moves through: `paid`, `provisioning`, `active`, `expired`, `rejected`,
`cancelled`, `manual_review`. Checkout writes `paid`, cancellation writes `cancelled`, and
provisioning writes the rest.
_Avoid_: Order state, phase, status code

**Provisioning**:
Placing an **Order**'s **Hotspot Credential** at its **Provider**, either through a synchronous gRPC
call or by the Provider's router fetching a pull document and acknowledging what it applied. One
credential is generated per Order and retried with the same username and password inside the retry
window; only a definitive rejection refunds the **Wallet**.
_Avoid_: Fulfillment, activation

**Transfer**:
Money moved from one **Wallet** to another.
_Avoid_: P2P, send money, remittance

**Storefront**:
The list of one **Provider**'s **Products** as the store presents them.
_Avoid_: Shop, stand, toko, catalog

**Storefront Key**:
The lower-case, hyphenated name a **Provider** is addressed by in a **Storefront** path: 6 to 40
characters of `[a-z0-9-]`. It is generated from the Provider's name when the Provider applies, and
both the generator and the Storefront read one definition of its shape, so a key that is written is
a key that resolves.
_Avoid_: Slug, handle, URL name, username

**Product**:
A purchasable internet plan offered by a **Provider**, carrying specifications such as active
period and speed.
_Avoid_: Package, paket, plan, voucher, SKU, catalog (the Go package is named `catalog`, but the
thing itself is a Product or a Storefront)

**Margin**:
The dealer's mark-up added to a **Product**'s base price to make the **Final Price**. It is an
**Admin**-owned Provider default that a single **Product** may override, and an **Order**
snapshots the value that applied when it was accepted.
_Avoid_: Fee, commission, tax, dealer cut

**Price Snapshot**:
The base price, **Margin**, and **Final Price** an **Order** stores when it is created. A later
price change never rewrites it.
_Avoid_: Frozen price, price lock

**Final Price**:
What a **Customer** pays for a **Product**: its base price plus the **Margin** that applies. A
**Provider** sees it in its own Product responses but never sets the **Margin** behind it, because
**Admin** owns the **Margin**; an **Order** stores the **Final Price** that applied when it was
accepted.
_Avoid_: Selling price, total, harga jual, price after tax

**Order**:
A **Customer**'s purchase of one **Product**, paid from the **Wallet**.
_Avoid_: Purchase (as noun), transaction, checkout, cart

**Provider Balance**:
What a **Provider** has earned in the store and may withdraw.
_Avoid_: Pendapatan, earnings, payout account

**Settlement**:
The movement of a **Provider Balance** to the **Provider**'s bank account.
_Avoid_: Payout, disbursement, transfer (reserved for **Wallet** to **Wallet**)

**Withdrawal**:
A **Provider**'s request to move available earnings to its bank account. It reserves whole
earnings as **Claims** in one transaction; only an **Admin** approves or rejects it, and a
rejection releases the claims back to available.
_Avoid_: Payout, cash-out, disbursement, transfer

**Provider Hold**:
The interval a freshly credited earning stays unavailable before a **Withdrawal** may reserve it.
_Avoid_: Cooling period, lockup, escrow

**Claim**:
One earning a **Withdrawal** has reserved. An earning is claimed by at most one withdrawal, which is
what makes two simultaneous requests unable to reserve the same money.
_Avoid_: Reservation (for the row), lock, lien
