// Post-deploy probe for the portal: see README.md beside this file.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
const { chromium } = require("playwright-core");
const jsQR = require("jsqr");

const OUT = process.env.PORTAL_WALK_OUT || "/tmp/portal-walk";
const PORT = Number(process.env.PORTAL_WALK_PORT || 8090);
const BASE = "http://127.0.0.1:" + PORT;
const API = process.env.PORTAL_WALK_API || "http://localhost:8080/api/v1";
fs.mkdirSync(OUT, { recursive: true });
const accounts = JSON.parse(fs.readFileSync(path.join(OUT, "accounts.json"), "utf8"));
const provider = accounts.provider;
const md5 = (s) => crypto.createHash("md5").update(s).digest("hex");

const CHAP_ID = "42";
const CHAP_CHALLENGE = "challenge-xyz";

async function api(method, path, { body, token, headers } = {}) {
  const res = await fetch(API + path, {
    method,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
      ...(headers || {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let json = null;
  try { json = JSON.parse(text); } catch (e) { json = text; }
  return { status: res.status, body: json };
}

async function loginToken(phone, password) {
  const r = await api("POST", "/auth/login", { body: { phone, password } });
  assert.equal(r.status, 200, JSON.stringify(r.body));
  return r.body.data.token.access_token;
}

(async () => {
  fs.writeFileSync(path.join(OUT, "router-login.jsonl"), "");
  const browser = await chromium.launch({
    executablePath:
      process.env.PORTAL_WALK_CHROMIUM ||
      process.env.HOME + "/.cache/ms-playwright/chromium_headless_shell-1148/chrome-linux/headless_shell",
    args: ["--no-sandbox"],
  });
  const context = await browser.newContext({ viewport: { width: 420, height: 900 } });
  const page = await context.newPage();

  const requests = [];
  const apiResponses = [];
  const consoleErrors = [];
  const pageErrors = [];

  page.on("request", (req) => {
    requests.push({
      url: req.url(),
      method: req.method(),
      headers: req.headers(),
      postData: req.postData(),
      at: Date.now(),
    });
  });
  page.on("response", async (res) => {
    const url = res.url();
    if (url.startsWith(API)) {
      let body = null;
      try { body = await res.json(); } catch (e) {}
      apiResponses.push({ url, status: res.status(), method: res.request().method(), body, at: Date.now() });
    }
  });
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => pageErrors.push(String(err)));

  // Record the auto-login form submission instead of navigating away from the
  // portal, so the DOM assertions after the credential arrives can run.
  await page.addInitScript(() => {
    const origSubmit = HTMLFormElement.prototype.submit;
    HTMLFormElement.prototype.submit = function () {
      if (this.name === "sendin") {
        window.__sendin = {
          username: this.username ? this.username.value : null,
          password: this.password ? this.password.value : null,
          credentialText: document.querySelector(".credential")
            ? document.querySelector(".credential").textContent
            : null,
        };
        return;
      }
      return origSubmit.apply(this, arguments);
    };
  });

  // ---------- 1. Storefront render (AC-STORE-001) ----------
  await page.goto(BASE + "/login.html", { waitUntil: "domcontentloaded" });
  await page.waitForSelector(".package-card", { timeout: 10000 });
  const storefrontText = await page.textContent("#paketInternet");
  assert.ok(storefrontText.includes("Kopi Net"), storefrontText);
  assert.ok(storefrontText.includes("Harian 10 Mbps"), storefrontText);
  assert.ok(storefrontText.includes("Rp 6.000"), "final_price must render: " + storefrontText);
  assert.ok(storefrontText.includes("Masa aktif"), storefrontText);
  assert.ok(storefrontText.includes("1 hari"), storefrontText);
  assert.ok(storefrontText.includes("Kecepatan"), storefrontText);
  assert.ok(storefrontText.includes("10 Mbps"), storefrontText);
  assert.ok(!storefrontText.includes("base_price"), "no private fields on the page");
  assert.equal(await page.locator(".package-card__buy").count(), 1);
  await page.screenshot({ path: path.join(OUT, "shot-01-storefront.png") });

  // session id travels in the URL (ADR 0003)
  await page.waitForFunction(() => new URL(window.location.href).searchParams.get("session"), null, { timeout: 5000 });
  const sessionId = await page.evaluate(() => new URL(window.location.href).searchParams.get("session"));
  assert.ok(sessionId.startsWith("cs_"), sessionId);
  const openSessionReqs = requests.filter((r) => r.method === "POST" && r.url.endsWith("/api/v1/captive-sessions"));
  assert.equal(openSessionReqs.length, 1, "one Captive Session opened");
  assert.deepEqual(JSON.parse(openSessionReqs[0].postData), {
    provider_key: "kopi-net",
    client: { mac: "AA:BB:CC:DD:EE:01", ip: "192.168.88.10" },
  });

  // no cookies / no localStorage / no sessionStorage (AC-STORE-012, D10)
  assert.deepEqual(await context.cookies(), [], "browser holds no cookies");
  const storage = await page.evaluate(() => ({
    cookie: document.cookie,
    local: window.localStorage.length,
    session: window.sessionStorage.length,
  }));
  assert.equal(storage.cookie, "");
  assert.equal(storage.local, 0);
  assert.equal(storage.session, 0);

  // ---------- 2. QR rendered locally from a qr_string ----------
  const qrPayload =
    "00020101021226680014ID.CO.QRIS.WWW01189360001400000000000215ID10200300000030303UMI51440014ID.CO.QRIS.WWW0215ID10200300000030303UMI5204541153033605802ID5912KOPI NET IND6007GORONTA6304ABCD";
  const requestsBeforeQr = requests.length;
  const raster = await page.evaluate(async (payload) => {
    const client = window.VoucherClient.client;
    client.renderQr(document.getElementById("topupQr"), payload, { label: "QR Top-Up" });
    const svg = document.querySelector("#topupQr svg");
    const xml = new XMLSerializer().serializeToString(svg);
    const blob = new Blob([xml], { type: "image/svg+xml" });
    const url = URL.createObjectURL(blob);
    const img = new Image();
    await new Promise((resolve, reject) => {
      img.onload = resolve;
      img.onerror = reject;
      img.src = url;
    });
    URL.revokeObjectURL(url);
    const vb = svg.getAttribute("viewBox").split(" ").map(Number);
    const scale = 4;
    const w = vb[2] * scale;
    const h = vb[3] * scale;
    const canvas = document.createElement("canvas");
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext("2d");
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, w, h);
    ctx.drawImage(img, 0, 0, w, h);
    const data = ctx.getImageData(0, 0, w, h);
    return { width: w, height: h, data: Array.from(data.data), viewBox: svg.getAttribute("viewBox") };
  }, qrPayload);
  const decoded = jsQR(new Uint8ClampedArray(raster.data), raster.width, raster.height);
  assert.ok(decoded, "rendered QR decodes");
  assert.equal(decoded.data, qrPayload, "QR encodes qr_string verbatim");
  const requestsDuringQr = requests.slice(requestsBeforeQr).map((r) => r.url);
  assert.deepEqual(
    requestsDuringQr.filter((u) => !u.includes("/captive-sessions/") && !u.startsWith("blob:")),
    [],
    "renderQr makes no network request: " + JSON.stringify(requestsDuringQr)
  );

  // ---------- 3. Login + Wallet + pay from the page (AC-STORE-012 end to end) ----------
  await page.click(".package-card__buy");
  await page.waitForSelector("#portalCheckout:not(.hidden)");
  await page.screenshot({ path: path.join(OUT, "shot-03-checkout.png") });
  await page.fill("#loginPhone", "081299990003");
  await page.fill("#loginPassword", "password123");
  await page.click("#loginSubmit");
  await page.waitForSelector("#walletPanel:not(.hidden)", { timeout: 8000 });
  await page.waitForFunction(
    () => /^Rp [0-9.]+$/.test((document.getElementById("walletBalance") || {}).textContent || ""),
    null,
    { timeout: 8000 }
  );
  const balanceText = await page.textContent("#walletBalance");
  const payLabel = await page.textContent("#payButton");
  assert.equal(payLabel, "Bayar Rp 6.000");
  assert.equal(await page.isDisabled("#payButton"), false);
  await page.click("#payButton");

  // Order created, status polling shows progress with NO credential (AC-ORDER-017)
  await page.waitForFunction(
    () => (document.getElementById("captiveStatus") || {}).textContent.includes("Pesanan sedang diproses"),
    null,
    { timeout: 8000 }
  );
  await page.waitForSelector("#portalCheckout.hidden", { state: "attached", timeout: 5000 });
  assert.equal(await page.locator("#captiveStatus .credential").count(), 0, "no credential before active");
  const provisioningStatus = apiResponses
    .filter((r) => r.url.includes("/api/v1/captive-sessions/") && r.method === "GET" && r.body && r.body.data)
    .map((r) => r.body.data)
    .filter((d) => d.order && d.order.status !== "active");
  assert.ok(provisioningStatus.length >= 1, "status read while provisioning");
  for (const d of provisioningStatus) {
    assert.equal(d.order.credential, undefined, "accepted response for non-active Order carries no credential");
  }
  const orderId = provisioningStatus[provisioningStatus.length - 1].order.id;
  await page.screenshot({ path: path.join(OUT, "shot-04-provisioning.png") });

  // ---------- 4. visibilitychange: hidden pauses polling, visible polls immediately ----------
  const statusGet = () =>
    requests.filter(
      (r) => r.method === "GET" && r.url.startsWith(API + "/captive-sessions/" + encodeURIComponent(sessionId))
    );
  const beforeHide = statusGet().length;
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", { configurable: true, get: () => true });
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.waitForTimeout(7000);
  const duringHide = statusGet().length;
  assert.equal(duringHide, beforeHide, "no status poll while the page is hidden");
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", { configurable: true, get: () => false });
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "visible" });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.waitForTimeout(800);
  assert.ok(statusGet().length > duringHide, "visible tab polls immediately");

  // ---------- 5. Reload resumes the same session and re-binds without spending budget ----------
  const sessionPostsBeforeReload = requests.filter(
    (r) => r.method === "POST" && r.url.endsWith("/api/v1/captive-sessions")
  ).length;
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector(".package-card", { timeout: 10000 });
  await page.waitForFunction(
    () => (document.getElementById("captiveStatus") || {}).textContent.includes("Pesanan sedang diproses"),
    null,
    { timeout: 8000 }
  );
  const sessionIdAfterReload = await page.evaluate(() => new URL(window.location.href).searchParams.get("session"));
  assert.equal(sessionIdAfterReload, sessionId, "reload resumes the session in the URL");
  const sessionPostsAfterReload = requests.filter(
    (r) => r.method === "POST" && r.url.endsWith("/api/v1/captive-sessions")
  ).length;
  assert.equal(sessionPostsAfterReload, sessionPostsBeforeReload, "no new session minted on reload");
  const rebinds = apiResponses.filter((r) => r.url.endsWith("/rebind"));
  assert.equal(rebinds.length, 1, "resume re-binds the reported address");
  assert.equal(rebinds[0].status, 200);
  assert.equal(rebinds[0].body.data.rebinds_remaining, 2, "same address spends no re-bind budget");

  // ---------- 6. Router acknowledges; page receives credential and auto-submits (AC-ORDER-015) ----------
  const docResp = await fetch(API + "/provider-provisioning/" + provider.pull_token + "/script?format=json");
  assert.equal(docResp.status, 200);
  const pullDoc = await docResp.json();
  const credential = pullDoc.credentials.find((c) => c.order_id === orderId);
  assert.ok(credential, "pull document carries the page's Order credential: " + JSON.stringify(pullDoc));
  assert.equal(credential.mac, "aa:bb:cc:dd:ee:01", "credential bound to the session MAC");
  const ack = await api("POST", "/provider-provisioning/" + provider.pull_token + "/ack", {
    body: { items: [{ order_id: credential.order_id, username: credential.username, result: "applied" }] },
  });
  assert.equal(ack.status, 200, JSON.stringify(ack.body));
  assert.equal(ack.body.data.accepted, 1);

  await page.waitForFunction(() => Boolean(window.__sendin), null, { timeout: 10000 });
  const sendin = await page.evaluate(() => window.__sendin);
  assert.ok(sendin.credentialText.includes(credential.username), sendin.credentialText);
  assert.ok(sendin.credentialText.includes(credential.password), sendin.credentialText);
  assert.equal(sendin.username, credential.username);
  assert.equal(
    sendin.password,
    md5(CHAP_ID + credential.password + CHAP_CHALLENGE),
    "hidden RouterOS form receives the CHAP-hashed credential"
  );
  assert.equal(await page.locator("#captiveStatus .credential").count(), 1);
  await page.screenshot({ path: path.join(OUT, "shot-05-active.png") });

  // ---------- 7. Every request stays on the portal/router or the API; no cookies anywhere ----------
  const allowedHosts = new Set(["127.0.0.1:8090", "localhost:8080"]);
  for (const req of requests) {
    if (req.url.startsWith("blob:") || req.url.startsWith("data:")) continue;
    const host = new URL(req.url).host;
    assert.ok(allowedHosts.has(host), "unexpected off-site request: " + req.url);
    assert.equal(req.headers["cookie"], undefined, "no request carries a cookie: " + req.url);
  }
  assert.equal(await page.evaluate(() => document.cookie), "");

  // ---------- 8. AC-STORE-012: checkout endpoints ignore stale cookies ----------
  const customerToken = await loginToken("081299990003", "password123");
  const runKey = "walk-" + Date.now();
  const clientAddr = { mac: "AA:BB:CC:DD:EE:02", ip: "192.168.88.11" };
  const sessionWithCookie = await api("POST", "/captive-sessions", {
    body: { provider_key: "kopi-net", client: clientAddr },
    headers: { Cookie: "stale=abc" },
  });
  const sessionWithoutCookie = await api("POST", "/captive-sessions", {
    body: { provider_key: "kopi-net", client: clientAddr },
  });
  assert.equal(sessionWithCookie.status, 201);
  assert.equal(sessionWithoutCookie.status, 201);
  assert.equal(sessionWithCookie.body.code, sessionWithoutCookie.body.code);
  assert.deepEqual(
    Object.keys(sessionWithCookie.body.data).sort(),
    Object.keys(sessionWithoutCookie.body.data).sort()
  );

  const statusWithCookie = await api(
    "GET",
    "/captive-sessions/" + sessionWithCookie.body.data.session_id,
    { headers: { Cookie: "stale=abc" } }
  );
  const statusWithoutCookie = await api("GET", "/captive-sessions/" + sessionWithoutCookie.body.data.session_id);
  assert.equal(statusWithCookie.status, 200);
  assert.equal(statusWithoutCookie.status, 200);
  const stableStatus = (d) => ({
    portal_runtime: d.portal_runtime,
    handoff_allowed: d.handoff_allowed,
    order: d.order,
    has_expires_at: Boolean(d.expires_at),
  });
  assert.deepEqual(stableStatus(statusWithCookie.body.data), stableStatus(statusWithoutCookie.body.data));

  const checkoutWithCookie = await api("POST", "/orders", {
    token: customerToken,
    body: { product_id: provider.product_id, captive_session_id: sessionWithCookie.body.data.session_id },
    headers: { Cookie: "stale=abc", "Idempotency-Key": runKey + "-cookie" },
  });
  const checkoutWithoutCookie = await api("POST", "/orders", {
    token: customerToken,
    body: { product_id: provider.product_id, captive_session_id: sessionWithoutCookie.body.data.session_id },
    headers: { "Idempotency-Key": runKey + "-plain" },
  });
  assert.equal(checkoutWithCookie.status, 201, JSON.stringify(checkoutWithCookie.body));
  assert.equal(checkoutWithoutCookie.status, 201, JSON.stringify(checkoutWithoutCookie.body));
  assert.equal(checkoutWithCookie.body.data.status, checkoutWithoutCookie.body.data.status);
  assert.ok(["paid", "active", "provisioning"].includes(checkoutWithCookie.body.data.status));
  assert.equal(checkoutWithCookie.body.data.final_price, checkoutWithoutCookie.body.data.final_price);

  // ---------- 9. Another Captive Session never sees the Order (AC-ORDER-015) ----------
  const otherSession = await api("POST", "/captive-sessions", {
    body: { provider_key: "kopi-net", client: { mac: "AA:BB:CC:DD:EE:03", ip: "192.168.88.12" } },
  });
  const otherStatus = await api("GET", "/api/v1/captive-sessions".replace("/api/v1", "") + "/" + otherSession.body.data.session_id);
  assert.equal(otherStatus.status, 200);
  assert.equal(otherStatus.body.data.order, null, "another session owns no Order");
  // Direct read of the owning session still returns the credential (active Order).
  const ownedStatus = await api("GET", "/captive-sessions/" + sessionId);
  assert.equal(ownedStatus.status, 200);
  assert.equal(ownedStatus.body.data.order.status, "active");
  assert.equal(ownedStatus.body.data.order.credential.username, credential.username);

  // ---------- 10. sales_suspended lists products with purchasable false (AC-STORE-004) ----------
  const adminToken = await loginToken("081299990001", "password123");
  const suspended = await api("PATCH", "/admin/providers/" + provider.id + "/switches", {
    token: adminToken,
    body: { sales_suspended: true, settlement_frozen: false },
  });
  assert.equal(suspended.status, 200, JSON.stringify(suspended.body));
  // A fresh context: the Storefront response is cacheable for 30 seconds
  // (API-STORE-001), so the first page's context may serve it from cache.
  const context2 = await browser.newContext({ viewport: { width: 420, height: 900 } });
  const page2 = await context2.newPage();
  const page2Errors = [];
  page2.on("pageerror", (e) => page2Errors.push(String(e)));
  await page2.goto(BASE + "/login.html", { waitUntil: "domcontentloaded" });
  await page2.waitForSelector(".package-card", { timeout: 10000 });
  const suspendedText = await page2.textContent("#paketInternet");
  assert.ok(suspendedText.includes("Penjualan sedang ditutup oleh penyedia"), suspendedText);
  assert.ok(suspendedText.includes("Rp 6.000"), "the Product is still listed");
  assert.equal(await page2.isDisabled(".package-card__buy"), true, "purchasable false disables buying");
  await page2.screenshot({ path: path.join(OUT, "shot-06-suspended.png") });
  await context2.close();
  const restore = await api("PATCH", "/admin/providers/" + provider.id + "/switches", {
    token: adminToken,
    body: { sales_suspended: false, settlement_frozen: false },
  });
  assert.equal(restore.status, 200);

  // ---------- summary ----------
  const result = {
    sessionId,
    orderId,
    credentialUsername: credential.username,
    walletBalance: balanceText,
    routerSubmit: sendin,
    statusRequests: statusGet().length,
    requestCount: requests.length,
    apiResponseCount: apiResponses.length,
    consoleErrors,
    pageErrors,
    page2Errors,
    screenshotDir: OUT,
  };
  fs.writeFileSync(path.join(OUT, "walk-result.json"), JSON.stringify(result, null, 2));
  console.log(JSON.stringify(result, null, 2));
  await browser.close();
  console.log("WALK PASSED");
})().catch((err) => {
  console.error("WALK FAILED:", err);
  process.exit(1);
});
