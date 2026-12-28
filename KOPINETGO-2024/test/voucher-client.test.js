// Runs with Node alone: `node KOPINETGO-2024/test/voucher-client.test.js`.
const assert = require("node:assert/strict");
const path = require("node:path");
const VoucherClient = require(path.join(__dirname, "..", "assets", "voucher-client.js"));
const qrcode = require(path.join(__dirname, "..", "assets", "qrcode.js"));

function makeDocument() {
  class ClassList {
    constructor(el) { this.el = el; this.set = new Set(); }
    add(...c) { c.forEach((x) => this.set.add(x)); this.sync(); }
    remove(...c) { c.forEach((x) => this.set.delete(x)); this.sync(); }
    toggle(c, force) {
      const on = force === undefined ? !this.set.has(c) : Boolean(force);
      if (on) this.set.add(c); else this.set.delete(c);
      this.sync();
      return on;
    }
    contains(c) { return this.set.has(c); }
    sync() { this.el._className = Array.from(this.set).join(" "); }
  }
  class El {
    constructor(tag, ns) {
      this.tagName = String(tag).toUpperCase();
      this.ns = ns || null;
      this.children = [];
      this.attrs = {};
      this.listeners = {};
      this._className = "";
      this._text = "";
      this.classList = new ClassList(this);
      this.style = {};
    }
    get className() { return this._className; }
    set className(v) {
      this._className = String(v);
      this.classList.set = new Set(this._className.split(/\s+/).filter(Boolean));
    }
    get childNodes() { return this.children; }
    appendChild(child) { this.children.push(child); child.parentNode = this; return child; }
    setAttribute(k, v) {
      this.attrs[k] = String(v);
      if (k === "class") this.className = v;
    }
    getAttribute(k) { return this.attrs[k] !== undefined ? this.attrs[k] : null; }
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); }
    removeEventListener(type, fn) {
      if (this.listeners[type]) this.listeners[type] = this.listeners[type].filter((f) => f !== fn);
    }
    dispatch(type, event) {
      const list = (this.listeners[type] || []).slice();
      list.forEach((fn) => fn(event || {}));
    }
    set textContent(v) { this._text = String(v); this.children = []; }
    get textContent() {
      if (this.children.length === 0) return this._text;
      return this.children.map((c) => c.textContent).join("");
    }
    set innerHTML(v) { this._text = ""; this.children = []; }
    querySelectorAll(sel) {
      const cls = sel.startsWith(".") ? sel.slice(1) : null;
      const out = [];
      const walk = (el) => {
        for (const child of el.children) {
          if (cls && child.classList.contains(cls)) out.push(child);
          walk(child);
        }
      };
      walk(this);
      return out;
    }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    scrollIntoView() {}
    submit() { this.submitted = true; }
  }
  const byId = new Map();
  const document = {
    hidden: false,
    visibilityState: "visible",
    listeners: {},
    createElement(tag) { return new El(tag); },
    createElementNS(ns, tag) { return new El(tag, ns); },
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); },
    removeEventListener(type, fn) {
      if (this.listeners[type]) this.listeners[type] = this.listeners[type].filter((f) => f !== fn);
    },
    dispatch(type, ev) { (this.listeners[type] || []).slice().forEach((fn) => fn(ev || {})); },
    getElementById(id) { return byId.get(id) || null; },
    querySelector(sel) {
      if (sel.startsWith("#")) return byId.get(sel.slice(1)) || null;
      return null;
    },
    register(id) { const el = new El("div"); el.id = id; byId.set(id, el); return el; }
  };
  return document;
}

function jsonResponse(status, payload) {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(payload),
  };
}

function makeFetch(script) {
  const calls = [];
  function fetchImpl(url, init) {
    calls.push({ url, init });
    const handler = script.shift();
    if (!handler) throw new Error("unexpected fetch " + url);
    return Promise.resolve(handler(url, init));
  }
  fetchImpl.calls = calls;
  return fetchImpl;
}

function envelope(data, status = 200, code = "OK") {
  return jsonResponse(status, { requestId: "r", code, message: code, data });
}

function errorEnvelope(status, code, message) {
  return jsonResponse(status, { requestId: "r", code, message, data: null });
}

async function flush() { for (let i = 0; i < 20; i++) await Promise.resolve(); }

async function run() {
  // config: derives storefrontPath from providerKey
  const cfg = VoucherClient.resolveConfig({ providerKey: "kopi-net", backendBaseUrl: "http://api.local/api/v1" });
  assert.equal(cfg.storefrontPath, "/storefront/kopi-net");
  assert.equal(cfg.pollIntervalMs, 3000);
  const cfg2 = VoucherClient.resolveConfig({ providerKey: "kopi-net", storefrontPath: "/custom" });
  assert.equal(cfg2.storefrontPath, "/custom");

  // formatPrice
  assert.equal(VoucherClient.formatPrice(6000, "IDR"), "Rp 6.000");
  assert.equal(VoucherClient.formatPrice(1250000, "IDR"), "Rp 1.250.000");


  // --- Storefront render ---
  const doc = makeDocument();
  const container = doc.register("paketInternet");
  const fetchImpl = makeFetch([
    () => envelope({ provider: { key: "kopi-net", name: "Kopi Net" }, sales_suspended: false, products: [
      { id: 12, name: "Harian 10 Mbps", specifications: [{ label: "Masa aktif", value: "1 hari" }, { label: "Kecepatan", value: "10 Mbps" }], final_price: 6000, currency: "IDR", purchasable: true },
      { id: 13, name: "Mingguan", specifications: [], final_price: 25000, currency: "IDR", purchasable: false },
    ] }),
  ]);
  const client = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1", providerKey: "kopi-net" }, fetch: fetchImpl, document: doc, qrcode });
  const bought = [];
  const loadResult = await client.loadStorefront(container, { onBuy: (p) => bought.push(p) });
  assert.equal(loadResult.status, "success");
  assert.equal(fetchImpl.calls[0].url, "http://api.local/api/v1/storefront/kopi-net");
  assert.equal(fetchImpl.calls[0].init.method, "GET");
  assert.equal(fetchImpl.calls[0].init.credentials, "omit");
  assert.equal(fetchImpl.calls[0].init.headers.Authorization, undefined);
  const text = container.textContent;
  assert.ok(text.includes("Harian 10 Mbps"), text);
  assert.ok(text.includes("Rp 6.000"), "final_price rendered: " + text);
  assert.ok(text.includes("Masa aktif"), "spec rendered: " + text);
  assert.ok(!text.includes("base_price"));
  const buttons = container.querySelectorAll(".package-card__buy");
  assert.equal(buttons.length, 2);
  assert.equal(buttons[0].getAttribute("disabled"), null);
  assert.equal(buttons[1].getAttribute("disabled"), "", "unpurchasable product button disabled");
  buttons[0].dispatch("click");
  assert.equal(bought.length, 1);
  assert.equal(bought[0].id, 12);
  buttons[1].dispatch("click");
  assert.equal(bought.length, 1, "disabled button does not buy");

  // sales_suspended notice and disabled buttons
  const suspendedContainer = doc.register("suspended");
  client.renderStorefront(suspendedContainer, { provider: { name: "Kopi Net" }, sales_suspended: true, products: [
    { id: 1, name: "Paket", specifications: [], final_price: 10000, currency: "IDR", purchasable: true },
  ] }, { onBuy: () => {} });
  assert.ok(suspendedContainer.textContent.includes("Penjualan sedang ditutup"));
  assert.equal(suspendedContainer.querySelectorAll(".package-card__buy")[0].getAttribute("disabled"), "");

  // showBuy false (status page)
  const readOnly = doc.register("readonly");
  client.renderStorefront(readOnly, { provider: { name: "Kopi Net" }, products: [
    { id: 1, name: "Paket", specifications: [], final_price: 10000, currency: "IDR", purchasable: true },
  ] }, { showBuy: false });
  assert.equal(readOnly.querySelectorAll(".package-card__buy").length, 0);

  // --- openSession / rebind ---
  const seFetch = makeFetch([
    (url, init) => { assert.equal(url, "http://api.local/api/v1/captive-sessions"); assert.equal(init.method, "POST"); assert.equal(init.credentials, "omit"); const body = JSON.parse(init.body); assert.deepEqual(body, { provider_key: "kopi-net", client: { mac: "AA:BB:CC:DD:EE:FF", ip: "192.168.88.10" } }); return envelope({ session_id: "cs_abc", portal_runtime: "browser", handoff_allowed: true, expires_at: "2026-01-01T00:00:00Z" }, 201, "CREATED"); },
    (url, init) => { assert.equal(url, "http://api.local/api/v1/captive-sessions/cs_abc/rebind"); assert.deepEqual(JSON.parse(init.body), { client: { mac: "AA:BB:CC:DD:EE:FF", ip: "192.168.88.10" } }); return envelope({ session_id: "cs_abc", rebinds_remaining: 2 }); },
  ]);
  const client2 = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1", providerKey: "kopi-net" }, fetch: seFetch, document: doc });
  const session = await client2.openSession({ mac: "AA:BB:CC:DD:EE:FF", ip: "192.168.88.10" });
  assert.equal(session.sessionId, "cs_abc");
  const rebind = await client2.rebindSession("cs_abc", { mac: "AA:BB:CC:DD:EE:FF", ip: "192.168.88.10" });
  assert.equal(rebind.rebindsRemaining, 2);

  // --- status polling with visibilitychange ---
  let now = 0;
  const timers = new Map();
  let nextTimer = 1;
  const fakeSetTimeout = (fn, ms) => { const id = nextTimer++; timers.set(id, { fn, at: now + ms }); return id; };
  const fakeClearTimeout = (id) => { timers.delete(id); };
  const adv = (ms) => {
    now += ms;
    for (const [id, t] of Array.from(timers.entries())) {
      if (t.at <= now) { timers.delete(id); t.fn(); }
    }
  };
  const responses = [];
  const pollDoc = makeDocument();
  const pollFetch = makeFetch([
    () => responses.shift(),
    () => responses.shift(),
    () => responses.shift(),
  ]);
  const pollClient = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1", providerKey: "kopi-net", pollIntervalMs: 3000 }, fetch: pollFetch, document: pollDoc });
  // immediate first poll
  responses.push(envelope({ session_id: "cs_1", order: null }));
  const seen = [];
  const handle = pollClient.startStatusPolling("cs_1", { document: pollDoc, setTimeout: fakeSetTimeout, clearTimeout: fakeClearTimeout, onStatus: (st) => { seen.push(st.order); } });
  await flush();
  assert.equal(seen.length, 1);
  // schedule next timer
  assert.equal(timers.size, 1);
  // hide before timer fires: visibilitychange removes timer
  pollDoc.hidden = true; pollDoc.visibilityState = "hidden";
  pollDoc.dispatch("visibilitychange");
  assert.equal(timers.size, 0, "hidden page pauses polling");
  adv(10000);
  await Promise.resolve();
  assert.equal(seen.length, 1, "no poll while hidden");
  // visible again: immediate poll
  responses.push(envelope({ session_id: "cs_1", order: { id: 7, status: "active", product: { id: 12, name: "Harian" }, provider: { key: "kopi-net", name: "Kopi Net" }, credential: { username: "u1", password: "p1" } } }));
  pollDoc.hidden = false; pollDoc.visibilityState = "visible";
  pollDoc.dispatch("visibilitychange");
  await flush();
  assert.equal(seen.length, 2);
  assert.equal(seen[1].credential.password, "p1");
  handle.stop();
  assert.equal(handle.isStopped(), true);
  assert.equal(timers.size, 0);

  // 410 stops polling and calls onExpired
  const expFetch = makeFetch([() => errorEnvelope(410, "CAPTIVE_SESSION_EXPIRED", "captive session expired")]);
  const expClient = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1" }, fetch: expFetch, document: pollDoc });
  let expired = false;
  const expHandle = expClient.startStatusPolling("cs_x", { document: pollDoc, setTimeout: fakeSetTimeout, clearTimeout: fakeClearTimeout, onExpired: () => { expired = true; } });
  await flush();
  assert.equal(expired, true);
  assert.equal(expHandle.isStopped(), true);

  // top-up polling shares the visibility-aware loop
  const topupTimers = new Map();
  let topupNow = 0;
  let topupNext = 1;
  const topupSetTimeout = (fn, ms) => { const id = topupNext++; topupTimers.set(id, { fn, at: topupNow + ms }); return id; };
  const topupClearTimeout = (id) => { topupTimers.delete(id); };
  const topupResponses = [];
  const topupFetch = makeFetch([
    () => topupResponses.shift(),
    () => topupResponses.shift(),
  ]);
  const topupClient = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1" }, fetch: topupFetch, document: pollDoc });
  topupResponses.push(envelope({ reference: "t1", amount: 50000, status: "pending", expires_at: "x" }));
  const topupSeen = [];
  const topupHandle = topupClient.startTopUpPolling("tok", "t1", {
    document: pollDoc,
    setTimeout: topupSetTimeout,
    clearTimeout: topupClearTimeout,
    onTopUp: (t) => { topupSeen.push(t.status); return t.status === "pending"; },
  });
  await flush();
  assert.deepEqual(topupSeen, ["pending"]);
  assert.equal(topupTimers.size, 1);
  // next read reports paid -> loop stops
  topupResponses.push(envelope({ reference: "t1", amount: 50000, status: "paid", expires_at: "x" }));
  for (const [id, t] of Array.from(topupTimers.entries())) { topupTimers.delete(id); t.fn(); }
  await flush();
  assert.deepEqual(topupSeen, ["pending", "paid"]);
  assert.equal(topupHandle.isStopped(), true);
  assert.equal(topupTimers.size, 0, "settled top-up stops polling");

  // --- renderSessionStatus: credential only while active (AC-ORDER-015/017) ---
  const statusEl = doc.register("captiveStatus");
  let gotCredential = null;
  const active = client.renderSessionStatus(statusEl, { session_id: "cs_1", order: { id: 7, status: "active", product: { id: 12, name: "Harian" }, provider: { key: "kopi-net", name: "Kopi Net" }, credential: { username: "u1", password: "secret-pw" } } }, { onCredential: (c) => { gotCredential = c; } });
  assert.equal(active.terminal, true);
  assert.equal(gotCredential.password, "secret-pw");
  assert.ok(statusEl.textContent.includes("secret-pw"));
  assert.ok(statusEl.textContent.includes("u1"));

  const pendingEl = doc.register("pending");
  const pending = client.renderSessionStatus(pendingEl, { session_id: "cs_1", order: { id: 7, status: "provisioning", product: { id: 12, name: "Harian" }, provider: { key: "kopi-net", name: "Kopi Net" }, credential: { username: "u1", password: "leak-pw" } } }, { onCredential: () => { throw new Error("must not deliver credential before active"); } });
  assert.equal(pending.terminal, false);
  assert.equal(pending.credential, null);
  assert.ok(!pendingEl.textContent.includes("leak-pw"), "no password before active");
  assert.equal(pendingEl.querySelectorAll(".credential").length, 0);

  const rejectedEl = doc.register("rejected");
  const rejected = client.renderSessionStatus(rejectedEl, { order: { id: 7, status: "rejected", product: {}, provider: {}, credential: { username: "u", password: "leak" } } });
  assert.equal(rejected.terminal, true);
  assert.ok(!rejectedEl.textContent.includes("leak"));
  assert.ok(rejectedEl.textContent.includes("dikembalikan"));

  // --- checkout / auth calls: bearer + Idempotency-Key + credentials omit ---
  const checkoutFetch = makeFetch([
    (url, init) => { assert.equal(url, "http://api.local/api/v1/auth/login"); assert.deepEqual(JSON.parse(init.body), { phone: "+62812", password: "pw" }); assert.equal(init.credentials, "omit"); return envelope({ user: { id: 1 }, token: { access_token: "tok" } }); },
    (url, init) => { assert.equal(url, "http://api.local/api/v1/wallet"); assert.equal(init.headers.Authorization, "Bearer tok"); assert.equal(init.credentials, "omit"); return envelope({ account_id: 1, balance: 5000, currency: "IDR", entries: [] }); },
    (url, init) => { assert.equal(url, "http://api.local/api/v1/wallet/topups"); assert.equal(init.method, "POST"); assert.equal(init.headers.Authorization, "Bearer tok"); assert.equal(init.headers["Idempotency-Key"], "topup-abcdef"); assert.deepEqual(JSON.parse(init.body), { amount: 50000 }); return envelope({ reference: "t1", amount: 50000, currency: "IDR", qr_string: "000201-qris-payload", expires_at: "x", status: "pending" }, 201, "CREATED"); },
    (url, init) => { assert.equal(url, "http://api.local/api/v1/orders"); assert.equal(init.headers.Authorization, "Bearer tok"); assert.equal(init.headers["Idempotency-Key"], "idem-key-1"); assert.deepEqual(JSON.parse(init.body), { product_id: 12, captive_session_id: "cs_1" }); return envelope({ id: 7, status: "paid" }, 201, "CREATED"); },
    () => errorEnvelope(402, "INSUFFICIENT_BALANCE", "Wallet balance is insufficient"),
  ]);
  const checkoutClient = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1", providerKey: "kopi-net" }, fetch: checkoutFetch, document: doc });
  const auth = await checkoutClient.loginAccount("+62812", "pw");
  assert.equal(auth.token.access_token, "tok");
  const wallet = await checkoutClient.fetchWallet("tok");
  assert.equal(wallet.balance, 5000);
  const topup = await checkoutClient.requestTopUp("tok", 50000, "topup-abcdef");
  assert.equal(topup.qr_string, "000201-qris-payload");
  const order = await checkoutClient.submitOrder("tok", 12, "cs_1", "idem-key-1");
  assert.equal(order.id, 7);
  await assert.rejects(() => checkoutClient.submitOrder("tok", 12, "cs_1", "idem-key-2"), (err) => err.code === "INSUFFICIENT_BALANCE" && err.status === 402);

  // registration flow
  const regFetch = makeFetch([
    (url, init) => { assert.equal(url, "http://api.local/api/v1/auth/register"); assert.deepEqual(JSON.parse(init.body), { name: "A", phone: "+62812", password: "password1" }); return envelope({ phone: "+62812", otp_expires_in: 300, dev_otp: "123456" }, 202, "ACCEPTED"); },
    (url, init) => { assert.equal(url, "http://api.local/api/v1/auth/register/verify"); assert.deepEqual(JSON.parse(init.body), { phone: "+62812", otp: "123456" }); return envelope({ user: { id: 2 }, token: { access_token: "tok2" } }, 201, "CREATED"); },
  ]);
  const regClient = VoucherClient.createVoucherClient({ config: { backendBaseUrl: "http://api.local/api/v1" }, fetch: regFetch, document: doc });
  const reg = await regClient.registerAccount({ name: "A", phone: "+62812", password: "password1" });
  assert.equal(reg.dev_otp, "123456");
  const verified = await regClient.verifyRegistration({ phone: "+62812", otp: "123456" });
  assert.equal(verified.token.access_token, "tok2");

  // idempotency key window
  const key = client.createIdempotencyKey("order");
  assert.ok(key.length >= 8 && key.length <= 128);

  // --- QR rendering locally from qr_string ---
  const qrEl = doc.register("qr");
  const svg = client.renderQr(qrEl, "00020101021226680014ID.CO.QRIS.WWW01189360001400000000000215ID10200300000030303UMI51440014ID.CO.QRIS.WWW0215ID10200300000030303UMI5204541153033605802ID5912KOPI NET IND6007GORONTA", { label: "QR Top Up" });
  assert.equal(svg.tagName, "SVG");
  assert.equal(qrEl.children.length, 1);
  const path = svg.children[1];
  assert.ok(path.getAttribute("d").startsWith("M"), "QR path has modules");
  assert.ok(path.getAttribute("d").length > 500, "QR encodes a real payload");
  assert.ok(qrEl.textContent === "" || qrEl.textContent !== undefined);

  console.log("ALL CLIENT TESTS PASSED");
}

run().catch((e) => { console.error(e); process.exit(1); });
