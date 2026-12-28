// @ts-check
/**
 * Portal client — the single client-side seam for the Storefront, Captive
 * Session, and checkout flow.
 *
 * This is the only module the Login Page talks to for Storefront Products,
 * Captive Sessions, Wallet Top-Ups, Orders, the local QR renderer, and the
 * RouterOS Hotspot Login form. It is deliberately transport/DOM agnostic:
 * `fetch`, `md5`, `document`, the QR encoder and the submit hook are injectable
 * so every behavior can be exercised at this boundary without reaching into
 * RouterOS internals or the page markup.
 *
 * Loaded as a classic script on the Login Page (sets `window.VoucherClient`).
 */
(function (root, factory) {
  var api = factory();
  var globalRoot = /** @type {any} */ (root);

  if (typeof module === "object" && module.exports) {
    module.exports = api;
  } else {
    globalRoot.VoucherClient = api;
  }
})(typeof globalThis !== "undefined" ? globalThis : this, function () {
  "use strict";

  /**
   * @typedef {Object} VoucherConfig
   * @property {string} backendBaseUrl Base URL of the backend API, including the /api/v1 prefix.
   * @property {string} providerKey Storefront Key of the Provider this page serves.
   * @property {string} storefrontPath Path of the public Storefront endpoint (/storefront/<providerKey>).
   * @property {number} pollIntervalMs Interval between Captive Session status and Top-Up reads.
   */

  /**
   * @typedef {Object} Specification
   * @property {string} label
   * @property {string} value
   */

  /**
   * @typedef {Object} StorefrontProduct
   * @property {number|null} id
   * @property {string} name
   * @property {Specification[]} specifications
   * @property {number} finalPrice
   * @property {string} currency
   * @property {boolean} purchasable
   */

  /**
   * @typedef {Object} Storefront
   * @property {{key: string, name: string}} provider
   * @property {boolean} salesSuspended
   * @property {StorefrontProduct[]} products
   */

  /**
   * @typedef {Object} CaptiveSession
   * @property {string} sessionId
   * @property {string} portalRuntime
   * @property {boolean} handoffAllowed
   * @property {string} expiresAt
   */

  /** @type {VoucherConfig} */
  var DEFAULT_CONFIG = {
    backendBaseUrl: "",
    providerKey: "",
    storefrontPath: "",
    pollIntervalMs: 3000,
  };

  /**
   * @typedef {Object} LoginPayload
   * @property {string} username
   * @property {string} password
   */

  /**
   * @typedef {Object} LoginCredentials
   * @property {string} [mode] Login mode id; defaults to the deployment default (Phone Number + PIN).
   * @property {string} [phoneNumber]
   * @property {string} [pin]
   * @property {string} [accessCode]
   * @property {string} [username]
   * @property {string} [password]
   * @property {string} [chapId]
   * @property {string} [chapChallenge]
   * @property {(payload: LoginPayload) => void} [submit]
   */

  /**
   * @typedef {Object} VoucherClientOptions
   * @property {Partial<VoucherConfig>} [config]
   * @property {LoginConfig} [login]
   * @property {typeof fetch} [fetch]
   * @property {(input: string) => string} [md5]
   * @property {Document} [document]
   * @property {((payload: LoginPayload) => void) | null} [submitLogin]
   * @property {(typeNumber: number, level: string) => any} [qrcode] Local QR encoder factory.
   */

  var MESSAGES = {
    loading: "Memuat paket...",
    empty: "Belum ada paket tersedia.",
    error: "Gagal memuat paket. Silakan coba lagi.",
    notConfigured: "Daftar paket belum dikonfigurasi. Hubungi admin.",
    packageTitle: "Paket Internet",
    packageSubtitle: "Pilih paket sesuai kebutuhan Anda.",
    packageUnavailable: "Paket ini belum dapat dibeli.",
    salesSuspended: "Penjualan sedang ditutup oleh penyedia.",
    expired: "Masa aktif Anda telah berakhir. Silakan beli paket baru.",
    sessionExpired: "Sesi Anda telah berakhir. Muat ulang halaman untuk memulai lagi.",
    sessionMissing: "Sesi captive belum dikonfigurasi. Hubungi admin.",
    sessionUnknown: "Sesi tidak ditemukan. Muat ulang halaman untuk memulai lagi.",
    orderIdle: "Belum ada pesanan. Pilih paket untuk mulai membeli.",
    orderWaiting: "Pesanan sedang diproses. Status akan diperbarui otomatis.",
    orderActive: "Pesanan aktif. Masuk ke hotspot...",
    orderExpired: "Masa aktif pesanan telah berakhir.",
    orderCancelled: "Pesanan dibatalkan.",
    orderRejected: "Pesanan ditolak. Saldo Anda telah dikembalikan.",
    orderManualReview: "Pesanan sedang diperiksa. Status akan terus dipantau.",
    credentialUsername: "Username",
    credentialPassword: "Password",
    wrongPin: "PIN salah. Periksa kembali PIN Anda.",
    generic: "Login gagal. Periksa Phone Number dan PIN Anda.",
    phoneRequired: "Phone Number wajib diisi.",
    pinRequired: "PIN wajib diisi.",
    invalidPin: "PIN harus 6 digit angka.",
    accessCodeRequired: "Kode Akses wajib diisi.",
    usernameRequired: "Username wajib diisi.",
    passwordRequired: "Password wajib diisi.",
    wrongAccessCode: "Kode Akses salah.",
    wrongUserPassword: "Username atau password salah.",
    genericAccessCode: "Login gagal. Periksa Kode Akses Anda.",
    genericUser: "Login gagal. Periksa username dan password Anda.",
  };

  /**
   * Error carrying a machine-readable `code` so callers can branch on failures.
   * @param {string} code
   * @param {string} message
   * @param {unknown} [cause]
   */
  function VoucherError(code, message, cause) {
    Error.call(this, message);
    this.name = "VoucherError";
    this.message = message;
    this.code = code;
    if (cause !== undefined) {
      this.cause = cause;
    }
    if (typeof Error.captureStackTrace === "function") {
      Error.captureStackTrace(this, VoucherError);
    } else {
      this.stack = new Error(message).stack;
    }
  }
  VoucherError.prototype = Object.create(Error.prototype);
  VoucherError.prototype.constructor = VoucherError;

  /** @returns {Record<string, unknown>} */
  function readGlobalConfig() {
    if (typeof globalThis !== "undefined" && globalThis.cfgVoucher) {
      return globalThis.cfgVoucher;
    }
    return {};
  }

  /**
   * The Package section's own labels, from the deployment's `cfgIP` (the section
   * that used to render the manual list). Reusing them keeps the heading and
   * subtitle a configuration concern, exactly like the FAQ section, and gives the
   * backend list the title the page already advertises.
   * @returns {{title: string, subtitle: string}}
   */
  function readPackageLabels() {
    var config = typeof globalThis !== "undefined" ? globalThis.cfgIP : undefined;
    var label = (config && config.label) || {};
    return {
      title: label.title || MESSAGES.packageTitle,
      subtitle: label.sub_title || label.subtitle || MESSAGES.packageSubtitle,
    };
  }

  /** @returns {Record<string, unknown>} */
  function readGlobalLoginConfig() {
    if (typeof globalThis !== "undefined" && globalThis.cfgLogin) {
      return globalThis.cfgLogin;
    }
    return {};
  }

  /**
   * @typedef {Object} LoginModeField
   * @property {string} key Credential key the field supplies.
   * @property {"primary"|"secondary"} slot Form slot the field occupies.
   * @property {string} placeholder Field placeholder.
   * @property {"text"|"password"} type Input type.
   * @property {boolean} reveal Whether the show/hide eye toggle is offered.
   */

  /**
   * @typedef {Object} LoginMode
   * @property {string} id
   * @property {string} label Segmented-control label.
   * @property {string} title Form title.
   * @property {LoginModeField[]} fields
   */

  /**
   * @typedef {Object} LoginConfig
   * @property {string} [defaultMode] Enabled mode id the form starts in.
   * @property {Record<string, {status?: unknown, label?: string}>} [modes]
   */

  /**
   * Descriptors for the three hotspot login modes (ADR 0006). The form title,
   * field shape and placeholders come from here rather than from the page
   * markup, so enabling a mode is a configuration change only.
   *
   * @type {Record<string, LoginMode & {
   *   defaultStatus: boolean,
   *   credentialError: string,
   *   genericError: string,
   *   messages: Record<string, string>,
   *   errors: Record<string, string>,
   *   validate: (input: Record<string, any>) => string|null,
   *   credentials: (input: Record<string, any>) => {username: unknown, password: unknown}
   * }>}
   */
  var LOGIN_MODES = {
    phone: {
      id: "phone",
      label: "Nomor HP",
      title: "Login",
      defaultStatus: true,
      fields: [
        { key: "phoneNumber", slot: "primary", placeholder: "Phone Number", type: "text", reveal: false },
        { key: "pin", slot: "secondary", placeholder: "PIN", type: "password", reveal: true },
      ],
      credentialError: MESSAGES.wrongPin,
      genericError: MESSAGES.generic,
      messages: {
        missing_phone_number: MESSAGES.phoneRequired,
        missing_pin: MESSAGES.pinRequired,
        invalid_pin: MESSAGES.invalidPin,
      },
      errors: {
        missing_phone_number: "Phone Number is required",
        missing_pin: "PIN is required",
        invalid_pin: "PIN must be 6 digits",
      },
      validate: function (input) {
        if (isBlank(input.phoneNumber)) {
          return "missing_phone_number";
        }
        if (isBlank(input.pin)) {
          return "missing_pin";
        }
        if (!/^\d{6}$/.test(String(input.pin))) {
          return "invalid_pin";
        }
        return null;
      },
      credentials: function (input) {
        return { username: input.phoneNumber, password: input.pin };
      },
    },
    accessCode: {
      id: "accessCode",
      label: "Kode Akses",
      title: "Login",
      defaultStatus: false,
      fields: [
        { key: "accessCode", slot: "primary", placeholder: "Kode Akses", type: "text", reveal: false },
      ],
      credentialError: MESSAGES.wrongAccessCode,
      genericError: MESSAGES.genericAccessCode,
      messages: { missing_access_code: MESSAGES.accessCodeRequired },
      errors: { missing_access_code: "Access Code is required" },
      validate: function (input) {
        if (isBlank(input.accessCode)) {
          return "missing_access_code";
        }
        return null;
      },
      credentials: function (input) {
        // An Access Code is a single secret: username = password. CHAP hashing
        // still applies before submission.
        return { username: input.accessCode, password: input.accessCode };
      },
    },
    user: {
      id: "user",
      label: "User",
      title: "Login",
      defaultStatus: false,
      fields: [
        { key: "username", slot: "primary", placeholder: "Username", type: "text", reveal: false },
        { key: "password", slot: "secondary", placeholder: "Password", type: "password", reveal: true },
      ],
      credentialError: MESSAGES.wrongUserPassword,
      genericError: MESSAGES.genericUser,
      messages: {
        missing_username: MESSAGES.usernameRequired,
        missing_password: MESSAGES.passwordRequired,
      },
      errors: {
        missing_username: "Username is required",
        missing_password: "Password is required",
      },
      validate: function (input) {
        if (isBlank(input.username)) {
          return "missing_username";
        }
        if (isBlank(input.password)) {
          return "missing_password";
        }
        return null;
      },
      credentials: function (input) {
        return { username: input.username, password: input.password };
      },
    },
  };

  /** Canonical order of the mode toggles; the first enabled one is the default. */
  var LOGIN_MODE_ORDER = ["phone", "accessCode", "user"];
  var DEFAULT_LOGIN_MODE = "phone";

  /**
   * Default DOM slots the Login Page form exposes to the mode control.
   * `primary`/`secondary` are the two credential field slots.
   */
  var DEFAULT_LOGIN_SLOTS = {
    title: "labelForm",
    primary: { group: "domUsername", input: "username", reveal: "iconTypePasswordUser" },
    secondary: { group: "domPassword", input: "password", reveal: "iconTypePassword" },
  };

  /**
   * Merge the deployment login config (cfgLogin) with explicit overrides.
   * @param {LoginConfig} [overrides]
   * @returns {LoginConfig}
   */
  function resolveLoginConfig(overrides) {
    /** @type {LoginConfig} */
    var merged = { modes: {} };
    var sources = [readGlobalLoginConfig(), overrides || {}];

    for (var i = 0; i < sources.length; i++) {
      var source = /** @type {any} */ (sources[i]);
      // The default mode is a deployment choice like the toggles, so it is merged
      // the same way; an empty value keeps whatever an earlier source set.
      if (source && source.defaultMode !== undefined && source.defaultMode !== "") {
        merged.defaultMode = String(source.defaultMode);
      }

      var modes = source && source.modes;
      if (!modes) {
        continue;
      }
      for (var key in modes) {
        if (!Object.prototype.hasOwnProperty.call(modes, key)) {
          continue;
        }
        var setting = modes[key] || {};
        var existing = /** @type {Record<string, any>} */ (merged.modes)[key] || {};
        var next = {};
        if (existing.status !== undefined) {
          next.status = existing.status;
        }
        if (existing.label !== undefined) {
          next.label = existing.label;
        }
        if (setting.status !== undefined) {
          next.status = setting.status;
        }
        if (setting.label !== undefined) {
          next.label = setting.label;
        }
        /** @type {Record<string, any>} */ (merged.modes)[key] = next;
      }
    }

    return merged;
  }

  /**
   * Resolve the login modes enabled by configuration, in canonical order.
   * Always returns at least the default mode so the Login Page stays usable.
   * @param {LoginConfig} [config]
   * @returns {LoginMode[]}
   */
  function resolveLoginModes(config) {
    var settings = (config && config.modes) || {};
    /** @type {LoginMode[]} */
    var modes = [];

    for (var i = 0; i < LOGIN_MODE_ORDER.length; i++) {
      var id = LOGIN_MODE_ORDER[i];
      var descriptor = LOGIN_MODES[id];
      var setting = /** @type {Record<string, any>} */ (settings)[id] || {};
      var status = setting.status === undefined ? descriptor.defaultStatus : Boolean(setting.status);
      if (!status) {
        continue;
      }
      modes.push({
        id: id,
        label: setting.label !== undefined && setting.label !== "" ? String(setting.label) : descriptor.label,
        title: descriptor.title,
        fields: descriptor.fields,
      });
    }

    if (modes.length === 0) {
      var fallback = LOGIN_MODES[DEFAULT_LOGIN_MODE];
      modes.push({ id: fallback.id, label: fallback.label, title: fallback.title, fields: fallback.fields });
    }

    return modes;
  }

  /**
   * Merge defaults, the deployment config and explicit overrides into one
   * normalized, immutable config object.
   * @param {Partial<VoucherConfig>} [overrides]
   * @returns {VoucherConfig}
   */
  function resolveConfig(overrides) {
    /** @type {Record<string, any>} */
    var merged = {};
    var sources = [DEFAULT_CONFIG, readGlobalConfig(), overrides || {}];

    for (var i = 0; i < sources.length; i++) {
      var source = sources[i];
      for (var key in source) {
        if (Object.prototype.hasOwnProperty.call(source, key) && source[key] !== undefined) {
          merged[key] = source[key];
        }
      }
    }

    merged.providerKey = merged.providerKey == null ? "" : String(merged.providerKey).trim();
    var derivedStorefront = merged.providerKey ? "/storefront/" + merged.providerKey : "";
    merged.storefrontPath = normalizePath(merged.storefrontPath || derivedStorefront, "");
    merged.pollIntervalMs =
      Number(merged.pollIntervalMs) > 0
        ? Number(merged.pollIntervalMs)
        : DEFAULT_CONFIG.pollIntervalMs;

    return Object.freeze(/** @type {VoucherConfig} */ (merged));
  }

  /** @param {unknown} path @param {string} fallback */
  function normalizePath(path, fallback) {
    var value = path == null ? fallback : String(path);
    if (value && value.charAt(0) !== "/") {
      value = "/" + value;
    }
    return value || fallback;
  }

  /**
   * @param {string} base
   * @param {string} path
   */
  function joinUrl(base, path) {
    var trimmedBase = String(base || "").replace(/\/+$/, "");
    var trimmedPath = String(path || "").replace(/^\/+/, "");
    return trimmedPath ? trimmedBase + "/" + trimmedPath : trimmedBase;
  }

  /** @param {unknown} value */
  function isBlank(value) {
    return value === undefined || value === null || value === "";
  }

  /**
   * Render a whole-IDR amount the way the Storefront shows it.
   * @param {unknown} amount
   * @param {unknown} [currency]
   * @returns {string}
   */
  function formatPrice(amount, currency) {
    var value = Number(amount);
    if (!isFinite(value)) {
      return String(amount == null ? "" : amount);
    }
    var sign = value < 0 ? "-" : "";
    var digits = String(Math.abs(Math.round(value)));
    var grouped = "";
    while (digits.length > 3) {
      grouped = "." + digits.slice(-3) + grouped;
      digits = digits.slice(0, -3);
    }
    grouped = digits + grouped;
    var symbol = !currency || String(currency) === "IDR" ? "Rp " : String(currency) + " ";
    return sign + symbol + grouped;
  }

  /**
   * The router-reported client address, trimmed and shaped for API-STORE-002/004.
   * @param {{mac?: unknown, ip?: unknown}|null|undefined} client
   * @returns {{mac: string, ip: string}}
   */
  function normalizeClientAddress(client) {
    var value = client || {};
    return {
      mac: String(value.mac || "").trim(),
      ip: String(value.ip || "").trim(),
    };
  }

  /**
   * Normalize API-STORE-001 into the shape the renderer consumes. An explicit
   * allow-list: base price, margin, bank, and adapter fields are never copied
   * and could not be rendered (AC-STORE-003).
   * @param {any} payload
   * @returns {Storefront}
   */
  function normalizeStorefront(payload) {
    var value = payload || {};
    var provider = value.provider || {};
    var list = Array.isArray(value.products) ? value.products : [];
    var salesSuspended = Boolean(
      value.sales_suspended !== undefined ? value.sales_suspended : value.salesSuspended
    );
    return {
      provider: {
        key: provider.key != null ? String(provider.key) : "",
        name: provider.name != null ? String(provider.name) : "",
      },
      salesSuspended: salesSuspended,
      products: list.map(function (raw) {
        var product = raw || {};
        var specs = Array.isArray(product.specifications) ? product.specifications : [];
        return {
          id: product.id != null ? Number(product.id) : null,
          name: product.name != null ? String(product.name) : "",
          specifications: specs.map(function (spec) {
            return {
              label: spec && spec.label != null ? String(spec.label) : "",
              value: spec && spec.value != null ? String(spec.value) : "",
            };
          }),
          finalPrice: Number(
            product.final_price != null
              ? product.final_price
              : product.finalPrice != null
                ? product.finalPrice
                : 0
          ),
          currency: product.currency != null ? String(product.currency) : "IDR",
          purchasable: !salesSuspended && product.purchasable !== false,
        };
      }),
    };
  }

  /** @returns {typeof fetch | null} */
  function globalFetch() {
    if (typeof globalThis !== "undefined" && typeof globalThis.fetch === "function") {
      return globalThis.fetch.bind(globalThis);
    }
    return null;
  }

  /** @returns {((input: string) => string) | null} */
  function globalMd5() {
    if (typeof globalThis !== "undefined" && typeof globalThis.hexMD5 === "function") {
      return globalThis.hexMD5;
    }
    return null;
  }

  /**
   * Build the interface consumed by the Login Page and by tests.
   * @param {VoucherClientOptions} [options]
   */
  function createVoucherClient(options) {
    var opts = options || {};
    var config = resolveConfig(opts.config);
    var fetchImpl = opts.fetch || null;
    var md5Impl = opts.md5 || null;
    var doc = opts.document || (typeof document !== "undefined" ? document : null);
    var qrFactory = opts.qrcode || null;
    var submitLogin = opts.submitLogin || null;
    var loginConfig = resolveLoginConfig(opts.login);
    /** @returns {LoginMode[]} */
    function loginModes() {
      return resolveLoginModes(loginConfig);
    }

    /**
     * The mode the form starts in: `cfgLogin.defaultMode` when it names an enabled
     * mode, otherwise the first enabled one in canonical order (ADR 0006). A
     * default that is disabled or unknown is ignored instead of breaking the page.
     * @returns {string}
     */
    function defaultLoginMode() {
      var modes = loginModes();
      var requested = loginConfig && loginConfig.defaultMode ? String(loginConfig.defaultMode) : "";

      for (var i = 0; i < modes.length; i++) {
        if (modes[i].id === requested) {
          return modes[i].id;
        }
      }
      return modes.length ? modes[0].id : DEFAULT_LOGIN_MODE;
    }

    /**
     * Look up a mode descriptor, rejecting a mode the seam does not know.
     * @param {string} [mode]
     * @returns {typeof LOGIN_MODES[string]}
     */
    function loginModeDescriptor(mode) {
      var id = isBlank(mode) ? defaultLoginMode() : String(mode);
      var descriptor = LOGIN_MODES[id];
      if (!descriptor) {
        throw new VoucherError("unknown_mode", "Unknown login mode: " + id);
      }
      return descriptor;
    }

    /**
     * @param {string|Element|null|undefined} ref
     * @returns {Element|null}
     */
    function resolveElement(ref) {
      if (!ref) {
        return null;
      }
      if (typeof ref === "string") {
        if (!doc) {
          return null;
        }
        var first = ref.charAt(0);
        if (first === "#" || first === "." || first === "[") {
          return doc.querySelector(ref);
        }
        return doc.getElementById(ref);
      }
      return ref;
    }

    /**
     * @param {{group?: string|Element, input?: string|Element, reveal?: string|Element}} base
     * @param {{group?: string|Element, input?: string|Element, reveal?: string|Element}} [override]
     */
    function mergeSlot(base, override) {
      var out = { group: base.group, input: base.input, reveal: base.reveal };
      var source = override || {};
      for (var key in source) {
        if (Object.prototype.hasOwnProperty.call(source, key) && source[key] !== undefined) {
          out[key] = source[key];
        }
      }
      return out;
    }

    /** @param {Record<string, any>} [overrides] */
    function resolveFieldSlots(overrides) {
      var slots = overrides || {};
      return {
        title: slots.title !== undefined ? slots.title : DEFAULT_LOGIN_SLOTS.title,
        primary: mergeSlot(DEFAULT_LOGIN_SLOTS.primary, slots.primary),
        secondary: mergeSlot(DEFAULT_LOGIN_SLOTS.secondary, slots.secondary),
      };
    }

    /**
     * Fill one form slot from a mode field, hiding the slot when the mode does
     * not use it.
     * @param {LoginModeField|undefined} field
     * @param {Record<string, any>} slot
     * @param {boolean} reset
     */
    function applyFieldSlot(field, slot, reset) {
      var group = resolveElement(slot.group);
      var input = /** @type {HTMLInputElement|null} */ (resolveElement(slot.input));
      var reveal = /** @type {HTMLElement|null} */ (resolveElement(slot.reveal));

      if (!field) {
        if (group) {
          group.classList.add("hidden");
        }
        return;
      }

      if (group) {
        group.classList.remove("hidden");
      }
      if (input) {
        input.setAttribute("placeholder", field.placeholder);
        input.setAttribute("type", field.type);
        if (reset) {
          input.value = "";
        }
      }
      if (reveal) {
        reveal.style.display = field.reveal ? "" : "none";
      }
    }

    /**
     * Apply a mode descriptor to the form: title, field shape and placeholders.
     * The initial application keeps prefilled values (RouterOS `$(username)`),
     * while a mode switch resets them.
     * @param {typeof LOGIN_MODES[string]} descriptor
     * @param {Record<string, any>} [fields]
     * @param {{reset?: boolean, applyTitle?: boolean}} [options]
     */
    function applyLoginFields(descriptor, fields, options) {
      var slots = resolveFieldSlots(fields);
      var reset = Boolean(options && options.reset);
      // With a single enabled mode the page (cfgLogin.label) keeps owning the
      // title; the descriptor only takes over once modes can be switched.
      var applyTitle = !options || options.applyTitle !== false;

      var titleEl = resolveElement(slots.title);
      if (titleEl && applyTitle) {
        titleEl.textContent = descriptor.title;
      }

      /** @type {Record<string, LoginModeField>} */
      var layout = {};
      for (var i = 0; i < descriptor.fields.length; i++) {
        layout[descriptor.fields[i].slot] = descriptor.fields[i];
      }

      applyFieldSlot(layout.primary, slots.primary, reset);
      applyFieldSlot(layout.secondary, slots.secondary, reset);
    }

    /**
     * @param {LoginMode} mode
     * @param {string} active
     * @param {(id: string) => void} onSelect
     * @returns {Element}
     */
    function buildModeTab(mode, active, onSelect) {
      var tab = createTextElement("button", "login-modes__tab", mode.label);
      tab.setAttribute("type", "button");
      tab.setAttribute("role", "tab");
      tab.setAttribute("data-mode", mode.id);
      tab.setAttribute("aria-selected", mode.id === active ? "true" : "false");
      if (mode.id === active) {
        tab.classList.add("login-modes__tab--active");
      }
      tab.addEventListener("click", function () {
        onSelect(mode.id);
      });
      return tab;
    }

    /**
     * @param {LoginMode[]} modes
     * @param {string} [requested]
     * @returns {string}
     */
    function resolveActiveMode(modes, requested) {
      for (var i = 0; i < modes.length; i++) {
        if (modes[i].id === requested) {
          return String(requested);
        }
      }
      return modes.length ? modes[0].id : DEFAULT_LOGIN_MODE;
    }

    /**
     * Render the single login mode control: a segmented control for the enabled
     * modes (only when more than one is enabled) plus the active mode's form
     * shape. Returns the active mode so the page can pass it to `login`.
     * @param {Element|string} container
     * @param {{config?: LoginConfig, modes?: LoginMode[], activeMode?: string, fields?: Record<string, any>, ariaLabel?: string, onChange?: (mode: string) => void}} [options]
     * @returns {{mode: string, modes: string[], element: Element}}
     */
    function renderLoginModes(container, options) {
      var opts = options || {};
      var target = resolveContainer(container);
      var modes = opts.modes && opts.modes.length ? opts.modes : resolveLoginModes(opts.config !== undefined ? opts.config : loginConfig);
      var requested = opts.activeMode !== undefined ? opts.activeMode : defaultLoginMode();
      var active = resolveActiveMode(modes, requested);

      var control = createElement("div", "login-modes");
      control.setAttribute("role", "tablist");
      control.setAttribute("aria-label", opts.ariaLabel || "Mode login");

      /** @param {string} modeId */
      function select(modeId) {
        if (modeId === active) {
          return;
        }
        active = modeId;
        var tabs = control.querySelectorAll(".login-modes__tab");
        for (var i = 0; i < tabs.length; i++) {
          var isActive = tabs[i].getAttribute("data-mode") === active;
          tabs[i].classList.toggle("login-modes__tab--active", isActive);
          tabs[i].setAttribute("aria-selected", isActive ? "true" : "false");
        }
        applyLoginFields(loginModeDescriptor(active), opts.fields, { reset: true, applyTitle: true });
        if (typeof opts.onChange === "function") {
          opts.onChange(active);
        }
      }

      if (modes.length > 1) {
        for (var i = 0; i < modes.length; i++) {
          control.appendChild(buildModeTab(modes[i], active, select));
        }
      }

      target.innerHTML = "";
      if (modes.length > 1) {
        target.classList.remove("hidden");
        target.appendChild(control);
      } else {
        target.classList.add("hidden");
      }

      applyLoginFields(loginModeDescriptor(active), opts.fields, { reset: false, applyTitle: modes.length > 1 });

      return {
        mode: active,
        modes: modes.map(function (mode) {
          return mode.id;
        }),
        element: target,
      };
    }

    /**
     * Map the form slot values onto the credential keys the active mode expects,
     * so the page never hardcodes which input belongs to which mode.
     * @param {string} mode
     * @param {{primary?: string, secondary?: string}} values
     * @returns {Record<string, string>}
     */
    function loginCredentials(mode, values) {
      var descriptor = loginModeDescriptor(mode);
      var input = values || {};
      /** @type {Record<string, string>} */
      var credentials = {};
      for (var i = 0; i < descriptor.fields.length; i++) {
        var key = descriptor.fields[i].key;
        var value = input[descriptor.fields[i].slot];
        credentials[key] = value == null ? "" : String(value);
      }
      return credentials;
    }

    /**
     * One transport for every backend call. Cookies are never sent or kept
     * (AC-STORE-012, D10): `credentials: "omit"` on every request and nothing
     * writes `document.cookie`.
     * @param {string} method
     * @param {string} path
     * @param {{body?: unknown, token?: string, headers?: Record<string,string>}} [options]
     * @returns {Promise<any>}
     */
    function apiRequest(method, path, options) {
      var opts = options || {};
      if (!config.backendBaseUrl) {
        return Promise.reject(new VoucherError("config_missing", "Backend base URL is not configured"));
      }
      var doFetch = fetchImpl || globalFetch();
      if (typeof doFetch !== "function") {
        return Promise.reject(new VoucherError("fetch_unavailable", "No fetch implementation is available"));
      }

      var headers = { Accept: "application/json" };
      if (opts.body !== undefined) {
        headers["Content-Type"] = "application/json";
      }
      if (opts.token) {
        headers.Authorization = "Bearer " + String(opts.token);
      }
      var extra = opts.headers || {};
      for (var key in extra) {
        if (Object.prototype.hasOwnProperty.call(extra, key)) {
          headers[key] = extra[key];
        }
      }

      /** @type {Record<string, any>} */
      var request = { method: method, credentials: "omit", headers: headers };
      if (opts.body !== undefined) {
        request.body = JSON.stringify(opts.body);
      }

      var url = joinUrl(config.backendBaseUrl, path);
      return Promise.resolve()
        .then(function () {
          return doFetch(url, request);
        })
        .then(function (response) {
          var status = response && typeof response.status === "number" ? response.status : 0;
          return Promise.resolve()
            .then(function () {
              return response && typeof response.json === "function" ? response.json() : null;
            })
            .catch(function () {
              return null;
            })
            .then(function (payload) {
              var envelope = payload && typeof payload === "object" ? payload : {};
              var ok = response && response.ok === false
                ? false
                : status
                  ? status >= 200 && status < 300
                  : true;
              if (ok) {
                return envelope.data !== undefined ? envelope.data : envelope;
              }
              var code = envelope.code ? String(envelope.code) : "http_error";
              var message = envelope.message
                ? String(envelope.message)
                : "Request failed with status " + status;
              var error = new VoucherError(code, message, response);
              /** @type {any} */ (error).status = status;
              throw error;
            });
        })
        .catch(function (error) {
          if (error instanceof VoucherError) {
            throw error;
          }
          throw new VoucherError("network_error", "Request failed", error);
        });
    }

    /**
     * @param {any} raw
     * @returns {CaptiveSession}
     */
    function normalizeSession(raw) {
      var value = raw || {};
      return {
        sessionId: value.session_id != null ? String(value.session_id) : "",
        portalRuntime: value.portal_runtime != null ? String(value.portal_runtime) : "unknown",
        handoffAllowed: Boolean(value.handoff_allowed),
        expiresAt: value.expires_at != null ? String(value.expires_at) : "",
      };
    }

    /**
     * @param {any} raw
     * @returns {any}
     */
    function normalizeSessionStatus(raw) {
      var value = raw || {};
      var order = value.order && typeof value.order === "object" ? value.order : null;
      var normalizedOrder = null;
      if (order) {
        var product = order.product || {};
        var provider = order.provider || {};
        var status = order.status != null ? String(order.status) : "unknown";
        var credential = order.credential && typeof order.credential === "object" ? order.credential : null;
        // The password is only ever exposed while the Order is active
        // (AC-ORDER-015, AC-ORDER-017); a status that is not active never
        // renders one even if a body carried it.
        normalizedOrder = {
          id: order.id != null ? Number(order.id) : null,
          status: status,
          product: {
            id: product.id != null ? Number(product.id) : null,
            name: product.name != null ? String(product.name) : "",
          },
          provider: {
            key: provider.key != null ? String(provider.key) : "",
            name: provider.name != null ? String(provider.name) : "",
          },
          credential:
            status === "active" && credential
              ? {
                  username: credential.username != null ? String(credential.username) : "",
                  password: credential.password != null ? String(credential.password) : "",
                }
              : null,
        };
      }
      var session = normalizeSession(value);
      session.order = normalizedOrder;
      return session;
    }

    /**
     * Read the Storefront (API-STORE-001). Public: no token, no cookie.
     * @returns {Promise<Storefront>}
     */
    function fetchStorefront() {
      var path = config.storefrontPath || (config.providerKey ? "/storefront/" + config.providerKey : "");
      if (!path) {
        return Promise.reject(new VoucherError("config_missing", "Provider key is not configured"));
      }
      return apiRequest("GET", path).then(normalizeStorefront);
    }

    /**
     * @param {Element|string} container
     * @param {"loading"|"empty"|"error"} state
     * @param {string} [message]
     * @returns {Element}
     */
    function renderStatus(container, state, message) {
      var target = resolveContainer(container);
      var text = message || MESSAGES[state] || "";
      target.innerHTML = "";
      target.appendChild(createTextElement("p", "package-status package-status--" + state, text));
      return target;
    }

    /**
     * @param {StorefrontProduct} product
     * @param {{onBuy?: (product: StorefrontProduct) => void}} opts
     * @param {boolean} showBuy
     * @returns {Element}
     */
    function buildProductCard(product, opts, showBuy) {
      var card = createElement("div", "package-card");

      var head = createElement("div", "package-card__head");
      head.appendChild(createTextElement("div", "package-card__name", product.name));
      head.appendChild(
        createTextElement("div", "package-card__price", formatPrice(product.finalPrice, product.currency))
      );
      card.appendChild(head);

      if (product.specifications.length > 0) {
        var meta = createElement("div", "package-card__meta");
        for (var i = 0; i < product.specifications.length; i++) {
          var spec = product.specifications[i];
          var pill = createElement("span", "package-card__spec");
          if (spec.label) {
            pill.appendChild(createTextElement("span", "package-card__spec-label", spec.label));
          }
          pill.appendChild(createTextElement("span", "package-card__spec-value", spec.value));
          meta.appendChild(pill);
        }
        card.appendChild(meta);
      }

      if (showBuy) {
        var button = createTextElement("button", "package-card__buy", "Beli");
        button.setAttribute("type", "button");
        if (!product.purchasable) {
          button.setAttribute("disabled", "");
          button.setAttribute("aria-disabled", "true");
          button.setAttribute("title", MESSAGES.packageUnavailable);
        }

        button.addEventListener("click", function () {
          if (!product.purchasable) {
            return;
          }
          if (typeof opts.onBuy === "function") {
            opts.onBuy(product);
          }
        });
        card.appendChild(button);
      }
      return card;
    }

    /**
     * Render one Storefront: Provider name, each Product's name, specifications,
     * and final_price. A Product with `purchasable: false` is still listed with
     * its buy button disabled (AC-STORE-004).
     * @param {Element|string} container
     * @param {Storefront|any} storefront
     * @param {{onBuy?: (product: StorefrontProduct) => void, showBuy?: boolean}} [options]
     * @returns {Element}
     */
    function renderStorefront(container, storefront, options) {
      var target = resolveContainer(container);
      var opts = options || {};
      var store = normalizeStorefront(storefront);
      var labels = readPackageLabels();
      target.innerHTML = "";

      var section = createElement("section", "package-list");
      var intro = createElement("div", "package-list__intro");
      intro.appendChild(
        createTextElement("p", "package-list__title", store.provider.name || labels.title || MESSAGES.packageTitle)
      );
      if (labels.subtitle) {
        intro.appendChild(createTextElement("p", "package-list__subtitle", labels.subtitle));
      }
      section.appendChild(intro);

      if (store.salesSuspended) {
        section.appendChild(createTextElement("p", "storefront-notice", MESSAGES.salesSuspended));
      }

      var list = createElement("div", "package-list__items");
      if (store.products.length === 0) {
        list.appendChild(createTextElement("p", "package-list__empty", MESSAGES.empty));
      } else {
        for (var i = 0; i < store.products.length; i++) {
          list.appendChild(buildProductCard(store.products[i], opts, opts.showBuy !== false));
        }
      }
      section.appendChild(list);
      target.appendChild(section);
      return section;
    }

    /**
     * Load and render the Storefront. A failed fetch never rejects: it degrades
     * to an error state so the rest of the Login Page keeps working.
     * @param {Element|string} container
     * @param {{onBuy?: (product: StorefrontProduct) => void, showBuy?: boolean}} [options]
     * @returns {Promise<{status: "success"|"empty"|"error", storefront: (Storefront|null), error: (Error|null)}>}
     */
    function loadStorefront(container, options) {
      renderStatus(container, "loading");
      return fetchStorefront().then(
        function (storefront) {
          renderStorefront(container, storefront, options);
          return {
            status: storefront.products.length ? "success" : "empty",
            storefront: storefront,
            error: null,
          };
        },
        function (error) {
          var isUnconfigured = Boolean(error && error.code === "config_missing");
          renderStatus(container, "error", isUnconfigured ? MESSAGES.notConfigured : undefined);
          return { status: "error", storefront: null, error: error };
        }
      );
    }

    /**
     * Open a Captive Session (API-STORE-002) for the configured Provider and the
     * address the router reported (`$(mac)` / `$(ip)`).
     * @param {{mac: string, ip: string}} client
     * @returns {Promise<CaptiveSession>}
     */
    function openSession(client) {
      if (!config.providerKey) {
        return Promise.reject(new VoucherError("config_missing", MESSAGES.sessionMissing));
      }
      return apiRequest("POST", "/captive-sessions", {
        body: { provider_key: config.providerKey, client: normalizeClientAddress(client) },
      }).then(normalizeSession);
    }

    /**
     * Read one Captive Session's status (API-STORE-003).
     * @param {string} sessionId
     * @returns {Promise<any>}
     */
    function readSession(sessionId) {
      return apiRequest("GET", "/captive-sessions/" + encodeURIComponent(String(sessionId))).then(
        normalizeSessionStatus
      );
    }

    /**
     * Re-bind a Captive Session to the address this page load reported
     * (API-STORE-004). Repeating the stored address spends no budget, so a
     * resume can always call it.
     * @param {string} sessionId
     * @param {{mac: string, ip: string}} client
     * @returns {Promise<{sessionId: string, rebindsRemaining: number}>}
     */
    function rebindSession(sessionId, client) {
      return apiRequest(
        "POST",
        "/captive-sessions/" + encodeURIComponent(String(sessionId)) + "/rebind",
        { body: { client: normalizeClientAddress(client) } }
      ).then(function (raw) {
        var value = raw || {};
        return {
          sessionId: value.session_id != null ? String(value.session_id) : String(sessionId),
          rebindsRemaining: Number(value.rebinds_remaining != null ? value.rebinds_remaining : 0),
        };
      });
    }

    /**
     * The one interval loop behind Captive Session and Top-Up polling: immediate
     * first read, one read in flight at a time, pause while the page is hidden,
     * and a read immediately when it becomes visible again. Background timers are
     * throttled in captive sheets, so the visibility transition is the reliable
     * moment to refresh.
     * @param {() => Promise<any>} read
     * @param {{
     *   intervalMs?: number,
     *   document?: Document,
     *   setTimeout?: (fn: () => void, ms: number) => any,
     *   clearTimeout?: (handle: any) => void,
     *   onResult?: (result: any) => (boolean|void),
     *   onExpired?: (error: any) => void,
     *   onError?: (error: any) => void,
     * }} [options]
     * @returns {{stop: () => void, isStopped: () => boolean}}
     */
    function startPolling(read, options) {
      var opts = options || {};
      var visibilityDoc =
        opts.document || (typeof document !== "undefined" ? document : null);
      var schedule =
        opts.setTimeout || (typeof setTimeout === "function" ? setTimeout : null);
      var cancel =
        opts.clearTimeout || (typeof clearTimeout === "function" ? clearTimeout : null);
      var interval = Number(opts.intervalMs) > 0 ? Number(opts.intervalMs) : config.pollIntervalMs;
      var stopped = false;
      var timer = null;
      var inFlight = false;

      function isHidden() {
        if (!visibilityDoc) {
          return false;
        }
        return visibilityDoc.hidden === true || visibilityDoc.visibilityState === "hidden";
      }

      function scheduleNext() {
        if (stopped || isHidden() || typeof schedule !== "function") {
          return;
        }
        timer = schedule(tick, interval);
      }

      function stop() {
        stopped = true;
        if (timer !== null && typeof cancel === "function") {
          cancel(timer);
        }
        timer = null;
        if (visibilityDoc && typeof visibilityDoc.removeEventListener === "function") {
          visibilityDoc.removeEventListener("visibilitychange", onVisibilityChange);
        }
      }

      function tick() {
        timer = null;
        if (stopped || isHidden()) {
          return;
        }
        if (inFlight) {
          scheduleNext();
          return;
        }
        inFlight = true;
        read().then(
          function (result) {
            inFlight = false;
            if (stopped) {
              return;
            }
            var keepGoing = true;
            if (typeof opts.onResult === "function") {
              keepGoing = opts.onResult(result) !== false;
            }
            if (keepGoing === false) {
              stop();
              return;
            }
            scheduleNext();
          },
          function (error) {
            inFlight = false;
            if (stopped) {
              return;
            }
            var code = error && error.code ? String(error.code) : "";
            if (code === "CAPTIVE_SESSION_EXPIRED") {
              stop();
              if (typeof opts.onExpired === "function") {
                opts.onExpired(error);
              }
              return;
            }
            if (typeof opts.onError === "function") {
              opts.onError(error);
            }
            if (code === "NOT_FOUND") {
              stop();
              return;
            }
            scheduleNext();
          }
        );
      }

      function onVisibilityChange() {
        if (stopped) {
          return;
        }
        if (isHidden()) {
          if (timer !== null && typeof cancel === "function") {
            cancel(timer);
          }
          timer = null;
          return;
        }
        if (timer === null && !inFlight) {
          tick();
        }
      }

      if (visibilityDoc && typeof visibilityDoc.addEventListener === "function") {
        visibilityDoc.addEventListener("visibilitychange", onVisibilityChange);
      }
      if (!isHidden()) {
        tick();
      }

      return {
        stop: stop,
        isStopped: function () {
          return stopped;
        },
      };
    }

    /**
     * Poll API-STORE-003 on the shared interval loop; onStatus returns false to
     * stop (a terminal Order or a delivered credential).
     * @param {string} sessionId
     * @param {{
     *   intervalMs?: number,
     *   document?: Document,
     *   setTimeout?: (fn: () => void, ms: number) => any,
     *   clearTimeout?: (handle: any) => void,
     *   onStatus?: (status: any) => (boolean|void),
     *   onExpired?: (error: any) => void,
     *   onError?: (error: any) => void,
     * }} [options]
     * @returns {{stop: () => void, isStopped: () => boolean}}
     */
    function startStatusPolling(sessionId, options) {
      var opts = options || {};
      return startPolling(
        function () {
          return readSession(sessionId);
        },
        {
          intervalMs: opts.intervalMs,
          document: opts.document,
          setTimeout: opts.setTimeout,
          clearTimeout: opts.clearTimeout,
          onResult: opts.onStatus,
          onExpired: opts.onExpired,
          onError: opts.onError,
        }
      );
    }

    /**
     * Poll API-WALLET-003 while a Top-Up QR is on screen; onTopUp returns false to
     * stop (paid or expired).
     * @param {string} token
     * @param {string} reference
     * @param {{
     *   intervalMs?: number,
     *   document?: Document,
     *   setTimeout?: (fn: () => void, ms: number) => any,
     *   clearTimeout?: (handle: any) => void,
     *   onTopUp?: (topup: any) => (boolean|void),
     *   onExpired?: (error: any) => void,
     *   onError?: (error: any) => void,
     * }} [options]
     * @returns {{stop: () => void, isStopped: () => boolean}}
     */
    function startTopUpPolling(token, reference, options) {
      var opts = options || {};
      return startPolling(
        function () {
          return readTopUp(token, reference);
        },
        {
          intervalMs: opts.intervalMs,
          document: opts.document,
          setTimeout: opts.setTimeout,
          clearTimeout: opts.clearTimeout,
          onResult: opts.onTopUp,
          onExpired: opts.onExpired,
          onError: opts.onError,
        }
      );
    }

    /**
     * Render one API-STORE-003 body: progress while the Order is not active, the
     * credential while it is (bound to the owning session), and never a password
     * for any other status (AC-ORDER-015, AC-ORDER-017).
     * @param {Element|string} container
     * @param {any} session
     * @param {{onCredential?: (credential: {username: string, password: string}, order: any) => void}} [options]
     * @returns {{terminal: boolean, order: any, credential: {username: string, password: string}|null}}
     */
    function renderSessionStatus(container, session, options) {
      var target = resolveContainer(container);
      var opts = options || {};
      var status = normalizeSessionStatus(session || {});
      var order = status.order;
      target.innerHTML = "";

      var wrap = createElement("div", "session-status");

      if (!order) {
        wrap.className += " session-status--idle";
        wrap.appendChild(createTextElement("p", "session-status__message", MESSAGES.orderIdle));
        target.appendChild(wrap);
        return { terminal: false, order: null, credential: null };
      }

      if (order.status === "active") {
        if (order.credential) {
          wrap.className += " session-status--active";
          wrap.appendChild(createTextElement("p", "session-status__message", MESSAGES.orderActive));
          var credBox = createElement("dl", "credential");
          credBox.appendChild(createTextElement("dt", "credential__label", MESSAGES.credentialUsername));
          credBox.appendChild(createTextElement("dd", "credential__value", order.credential.username));
          credBox.appendChild(createTextElement("dt", "credential__label", MESSAGES.credentialPassword));
          credBox.appendChild(createTextElement("dd", "credential__value", order.credential.password));
          wrap.appendChild(credBox);
          target.appendChild(wrap);
          if (typeof opts.onCredential === "function") {
            opts.onCredential(order.credential, order);
          }
          return { terminal: true, order: order, credential: order.credential };
        }
        wrap.className += " session-status--pending";
        wrap.appendChild(createTextElement("p", "session-status__message", MESSAGES.orderWaiting));
        target.appendChild(wrap);
        return { terminal: false, order: order, credential: null };
      }

      if (order.status === "paid" || order.status === "provisioning") {
        wrap.className += " session-status--pending";
        wrap.appendChild(
          createTextElement(
            "p",
            "session-status__message",
            MESSAGES.orderWaiting + " (" + order.status + ")"
          )
        );
        target.appendChild(wrap);
        return { terminal: false, order: order, credential: null };
      }

      var message = MESSAGES.orderExpired;
      if (order.status === "cancelled") {
        message = MESSAGES.orderCancelled;
      } else if (order.status === "rejected") {
        message = MESSAGES.orderRejected;
      } else if (order.status === "manual_review") {
        message = MESSAGES.orderManualReview;
      }
      wrap.className += " session-status--terminal";
      wrap.appendChild(createTextElement("p", "session-status__message", message));
      target.appendChild(wrap);
      return { terminal: order.status !== "manual_review", order: order, credential: null };
    }

    /**
     * Start Registration through the existing auth API (D28).
     * @param {{name: string, phone: string, password: string, email?: string}} input
     * @returns {Promise<any>}
     */
    function registerAccount(input) {
      return apiRequest("POST", "/auth/register", { body: input });
    }

    /**
     * Verify the registration OTP and receive the first token pair.
     * @param {{phone: string, otp: string}} input
     * @returns {Promise<any>}
     */
    function verifyRegistration(input) {
      return apiRequest("POST", "/auth/register/verify", { body: input });
    }

    /**
     * @param {string} phone
     * @returns {Promise<any>}
     */
    function resendRegistrationOTP(phone) {
      return apiRequest("POST", "/auth/register/resend-otp", { body: { phone: phone } });
    }

    /**
     * @param {string} phone
     * @param {string} password
     * @returns {Promise<any>}
     */
    function loginAccount(phone, password) {
      return apiRequest("POST", "/auth/login", { body: { phone: phone, password: password } });
    }

    /**
     * Read the authenticated Account's Wallet (API-WALLET-001).
     * @param {string} token
     * @returns {Promise<any>}
     */
    function fetchWallet(token) {
      return apiRequest("GET", "/wallet", { token: token });
    }

    /**
     * Request a Top-Up (API-WALLET-002) and return the locally renderable
     * `qr_string` — never a redirect URL.
     * @param {string} token
     * @param {number} amount
     * @param {string} idempotencyKey
     * @returns {Promise<any>}
     */
    function requestTopUp(token, amount, idempotencyKey) {
      return apiRequest("POST", "/wallet/topups", {
        token: token,
        body: { amount: amount },
        headers: { "Idempotency-Key": idempotencyKey },
      });
    }

    /**
     * Read one Top-Up while its QR is on screen (API-WALLET-003).
     * @param {string} token
     * @param {string} reference
     * @returns {Promise<any>}
     */
    function readTopUp(token, reference) {
      return apiRequest("GET", "/wallet/topups/" + encodeURIComponent(String(reference)), {
        token: token,
      });
    }

    /**
     * Place an Order (API-ORDER-001). The Idempotency-Key header makes a retry
     * replay the original Order instead of buying twice.
     * @param {string} token
     * @param {number} productId
     * @param {string} sessionId
     * @param {string} idempotencyKey
     * @returns {Promise<any>}
     */
    function submitOrder(token, productId, sessionId, idempotencyKey) {
      return apiRequest("POST", "/orders", {
        token: token,
        body: { product_id: productId, captive_session_id: sessionId },
        headers: { "Idempotency-Key": idempotencyKey },
      });
    }

    /**
     * An Idempotency-Key inside the published 8–128 character window.
     * @param {string} [prefix]
     * @returns {string}
     */
    function createIdempotencyKey(prefix) {
      var bytes = [];
      if (
        typeof globalThis !== "undefined" &&
        globalThis.crypto &&
        typeof globalThis.crypto.getRandomValues === "function"
      ) {
        var raw = new Uint8Array(16);
        globalThis.crypto.getRandomValues(raw);
        for (var i = 0; i < raw.length; i++) {
          bytes.push(raw[i]);
        }
      } else {
        for (var j = 0; j < 16; j++) {
          bytes.push(Math.floor(Math.random() * 256));
        }
      }
      var hex = "";
      for (var k = 0; k < bytes.length; k++) {
        hex += (bytes[k] < 16 ? "0" : "") + bytes[k].toString(16);
      }
      return (prefix || "idem") + "-" + hex;
    }

    /** @returns {any} */
    function globalQrEncoder() {
      if (typeof globalThis !== "undefined" && typeof globalThis.qrcode === "function") {
        return globalThis.qrcode;
      }
      return null;
    }

    /**
     * Render a QR code locally from a `qr_string` payload. No network request,
     * no third-party image URL: the SVG is built from the text itself (D10).
     * @param {Element|string} container
     * @param {string} qrString
     * @param {{level?: string, margin?: number, label?: string, qrcode?: any}} [options]
     * @returns {Element}
     */
    function renderQr(container, qrString, options) {
      var target = resolveContainer(container);
      var opts = options || {};
      var payload = String(qrString == null ? "" : qrString);
      if (!payload) {
        throw new VoucherError("missing_qr", "A QR payload is required");
      }
      if (!doc || typeof doc.createElementNS !== "function") {
        throw new VoucherError("document_unavailable", "A document is required to render a QR");
      }
      var encode = opts.qrcode || qrFactory || globalQrEncoder();
      if (typeof encode !== "function") {
        throw new VoucherError("qrcode_unavailable", "No local QR encoder is available");
      }

      var qr = encode(0, opts.level || "M");
      qr.addData(payload);
      qr.make();
      var count = qr.getModuleCount();
      var margin = opts.margin != null ? Number(opts.margin) : 4;
      var size = count + margin * 2;
      var ns = "http://www.w3.org/2000/svg";

      var svg = doc.createElementNS(ns, "svg");
      svg.setAttribute("viewBox", "0 0 " + size + " " + size);
      svg.setAttribute("role", "img");
      svg.setAttribute("class", "qr-code");
      svg.setAttribute("aria-label", opts.label || "QR");

      var background = doc.createElementNS(ns, "rect");
      background.setAttribute("width", String(size));
      background.setAttribute("height", String(size));
      background.setAttribute("fill", "#ffffff");
      svg.appendChild(background);

      var segments = [];
      for (var row = 0; row < count; row++) {
        for (var col = 0; col < count; col++) {
          if (qr.isDark(row, col)) {
            segments.push("M" + (col + margin) + " " + (row + margin) + "h1v1h-1z");
          }
        }
      }
      var path = doc.createElementNS(ns, "path");
      path.setAttribute("d", segments.join(""));
      path.setAttribute("fill", "#000000");
      path.setAttribute("shape-rendering", "crispEdges");
      svg.appendChild(path);

      target.innerHTML = "";
      target.appendChild(svg);
      return svg;
    }

    /** @param {Element|string} container */
    function resolveContainer(container) {
      var target = null;
      if (typeof container === "string") {
        target = doc ? doc.querySelector(container) : null;
      } else {
        target = container;
      }
      if (!target) {
        throw new VoucherError("missing_container", "A container element is required to render the page");
      }
      return target;
    }

    /**
     * @param {keyof HTMLElementTagNameMap} tag
     * @param {string} className
     */
    function createElement(tag, className) {
      var element = doc.createElement(tag);
      element.className = className;
      return element;
    }

    /**
     * @param {keyof HTMLElementTagNameMap} tag
     * @param {string} className
     * @param {string} text
     */
    function createTextElement(tag, className, text) {
      var element = createElement(tag, className);
      element.textContent = text;
      return element;
    }

    /**
     * Hash a Hotspot Credential secret for CHAP submission. Never returns the raw
     * secret.
     * @param {string} secret
     * @param {string} [chapId]
     * @param {string} [chapChallenge]
     * @returns {string}
     */
    function chapHash(secret, chapId, chapChallenge) {
      var md5 = md5Impl || globalMd5();
      if (typeof md5 !== "function") {
        throw new VoucherError("md5_unavailable", "No MD5 implementation is available for CHAP hashing");
      }
      return md5(String(chapId || "") + String(secret == null ? "" : secret) + String(chapChallenge || ""));
    }

    /**
     * Build the hotspot login payload for the active login mode, hashing the
     * credential with CHAP, and hand it to the submit hook when one is
     * available. `mode` defaults to the deployment's default mode (Phone Number
     * + PIN), and an unknown mode is rejected.
     * @param {LoginCredentials} credentials
     * @returns {LoginPayload}
     */
    function login(credentials) {
      var input = credentials || /** @type {LoginCredentials} */ ({});
      var descriptor = loginModeDescriptor(input.mode);

      var validationError = descriptor.validate(input);
      if (validationError) {
        throw new VoucherError(validationError, descriptor.errors[validationError] || validationError);
      }

      var pair = descriptor.credentials(input);
      var payload = {
        username: String(pair.username),
        password: chapHash(String(pair.password), input.chapId, input.chapChallenge),
      };

      var submit = input.submit || submitLogin;
      if (typeof submit === "function") {
        submit(payload);
      }
      return payload;
    }

    /**
     * Translate a client-side login validation failure (from `login`) into a
     * message the Login Page can show the user. The credential messages follow
     * the active mode.
     * @param {unknown} error
     * @param {string} [mode]
     * @returns {string}
     */
    function describeLoginError(error, mode) {
      var descriptor = loginModeDescriptor(mode);
      var code = error && typeof error === "object" ? /** @type {any} */ (error).code : undefined;
      if (code && descriptor.messages[code]) {
        return descriptor.messages[code];
      }
      return descriptor.genericError;
    }

    /**
     * Translate a raw hotspot error / RouterOS expiry value into a human message,
     * distinguishing an expired account from a wrong credential. The expired
     * message is shared by every mode; the credential message follows the mode.
     * @param {string} [error]
     * @param {string} [expiry]
     * @param {string} [mode]
     * @returns {string}
     */
    function describeError(error, expiry, mode) {
      var descriptor = loginModeDescriptor(mode);
      var errorText = String(error == null ? "" : error).toLowerCase();
      var expiryText = String(expiry == null ? "" : expiry).toLowerCase();

      var expiryPattern = /expire|expired|kedaluwarsa|habis|no\s*quota|out\s*of\s*(time|quota)|uptime\s*limit|limit\s*reached|quota\s*(reached|exceeded)/;
      var isExpired =
        expiryPattern.test(errorText) ||
        expiryPattern.test(expiryText) ||
        expiryText === "0";

      if (isExpired) {
        return MESSAGES.expired;
      }
      if (/invalid\s*password|wrong\s*password|bad\s*password|\bpassword\b|\bpin\b|salah/.test(errorText)) {
        return descriptor.credentialError;
      }
      return descriptor.genericError;
    }

    return {
      config: config,
      fetchStorefront: fetchStorefront,
      loadStorefront: loadStorefront,
      renderStorefront: renderStorefront,
      renderStatus: renderStatus,
      openSession: openSession,
      readSession: readSession,
      rebindSession: rebindSession,
      startStatusPolling: startStatusPolling,
      startTopUpPolling: startTopUpPolling,
      renderSessionStatus: renderSessionStatus,
      registerAccount: registerAccount,
      verifyRegistration: verifyRegistration,
      resendRegistrationOTP: resendRegistrationOTP,
      loginAccount: loginAccount,
      fetchWallet: fetchWallet,
      requestTopUp: requestTopUp,
      readTopUp: readTopUp,
      submitOrder: submitOrder,
      createIdempotencyKey: createIdempotencyKey,
      renderQr: renderQr,
      chapHash: chapHash,
      loginModes: loginModes,
      defaultLoginMode: defaultLoginMode,
      loginModeDescriptor: loginModeDescriptor,
      renderLoginModes: renderLoginModes,
      loginCredentials: loginCredentials,
      login: login,
      describeError: describeError,
      describeLoginError: describeLoginError,
    };
  }

  var api = {
    createVoucherClient: createVoucherClient,
    resolveConfig: resolveConfig,
    resolveLoginConfig: resolveLoginConfig,
    resolveLoginModes: resolveLoginModes,
    formatPrice: formatPrice,
    VoucherError: VoucherError,
    DEFAULT_CONFIG: DEFAULT_CONFIG,
    messages: MESSAGES,
    client: createVoucherClient(),
  };

  return api;
});
