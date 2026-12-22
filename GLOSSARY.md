# WiFi Store

The WiFi Store service sells internet access to walk-in customers: a customer creates an
account with a phone number, then buys and uses vouchers. The backend owns accounts and
sessions; the hotspot templates under `KOPINETGO-2024/` are presentation only.

## Language

**Account**:
The record that owns a phone number and a subscription history. Represented by the `User`
entity; an Account is never created without a verified phone number transitions.
_Avoid_: Profile, member, subscriber, customer record

**Customer**:
A person who buys internet access from the store. The only **Role** that exists today.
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
Authentication of an active **Account** with its Phone Number and password.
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
Access Token.
_Avoid_: Current user, identity context

**Role**:
The authorisation level carried in the Access Token. Values: `customer`, `admin`.
_Avoid_: Permission, group, scope

**Account Status**:
The lifecycle state of an **Account**: `pending` before the Phone Number is verified, `active`
afterwards, `suspended` when access is withdrawn.
_Avoid_: Verified flag, enabled, deleted

**Lockout**:
A temporary refusal of **Login** after repeated wrong passwords, independent of Account Status.
_Avoid_: Ban, block, freeze
