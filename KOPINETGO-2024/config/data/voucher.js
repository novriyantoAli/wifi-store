/**
 * Centralized configuration for the portal Storefront and Captive Session flow.
 *
 * Deployment-specific values live here and nowhere else. The voucher client
 * module (`assets/voucher-client.js`) reads this object as its default
 * configuration; individual clients can still be created with explicit
 * overrides via `VoucherClient.createVoucherClient({ config: {...} })`.
 *
 * Keep this file free of behavior — it is data only.
 */
var cfgVoucher = {
  // Base URL of the backend API, including the API prefix (no trailing slash).
  // Every endpoint the portal calls is mounted under /api/v1.
  backendBaseUrl: "",

  // Storefront Key of the Provider this hotspot serves (6–40 characters of
  // [a-z0-9-]). It opens the Captive Session for this Provider.
  providerKey: "",

  // Path of the public Storefront endpoint: /storefront/<providerKey>.
  // Leave empty and the client derives it from providerKey.
  storefrontPath: "",

  // How often the page polls its Captive Session status (API-STORE-003) and a
  // pending Top-Up (API-WALLET-003). The contract recommends 3 seconds as a
  // provisional default for the status read.
  pollIntervalMs: 3000,
};
