const http = require("http");
const fs = require("fs");
const path = require("path");
const url = require("url");

const ROOT = path.resolve(__dirname, "../../../KOPINETGO-2024");
const PORT = Number(process.env.PORTAL_WALK_PORT || 8090);
const OUT = process.env.PORTAL_WALK_OUT || "/tmp/portal-walk";
fs.mkdirSync(OUT, { recursive: true });
const STATE = {
  chord: "42",
  challenge: "challenge-xyz",
  mac: "AA:BB:CC:DD:EE:01",
  ip: "192.168.88.10",
};
const VARS = {
  mac: STATE.mac,
  "mac-esc": STATE.mac.replace(/:/g, "%3A"),
  ip: STATE.ip,
  "link-login-only": "http://127.0.0.1:8090/router-login",
  "link-orig": "http://example.invalid/orig",
  "link-orig-esc": "http%3A%2F%2Fexample.invalid%2Forig",
  "chap-id": STATE.chord,
  "chap-challenge": STATE.challenge,
  username: "",
  trial: "",
  error: "",
};

function renderTemplate(text) {
  // Resolve $(if cond) ... $(endif) blocks (non-nested in these templates).
  let out = text;
  const ifRe = /\$\(if ([^)]+)\)([\s\S]*?)\$\(endif\)/g;
  let prev;
  do {
    prev = out;
    out = out.replace(ifRe, (m, cond, body) => {
      const value = VARS[cond.trim()];
      return value ? body : "";
    });
  } while (out !== prev);
  // Substitute known placeholders only, so `$(` guards in scripts stay intact.
  for (const key of Object.keys(VARS)) {
    out = out.split("$(" + key + ")").join(VARS[key]);
  }
  return out;
}

const MIME = { ".html": "text/html", ".js": "application/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg" };

const server = http.createServer((req, res) => {
  const parsed = url.parse(req.url, true);
  const pathname = parsed.pathname;

  if (req.method === "POST" && pathname === "/router-login") {
    let body = "";
    req.on("data", (c) => (body += c));
    req.on("end", () => {
      const params = new URLSearchParams(body);
      const record = {
        username: params.get("username"),
        password: params.get("password"),
        all: Object.fromEntries(params.entries()),
        at: new Date().toISOString(),
      };
      fs.appendFileSync(path.join(OUT, "router-login.jsonl"), JSON.stringify(record) + "\n");
      res.writeHead(200, { "Content-Type": "text/html" });
      res.end("<html><body>router login captured</body></html>");
    });
    return;
  }

  if (req.method !== "GET") {
    res.writeHead(405);
    res.end("method not allowed");
    return;
  }

  let filePath = path.join(ROOT, pathname === "/" ? "/login.html" : pathname);
  if (!filePath.startsWith(ROOT) || !fs.existsSync(filePath) || fs.statSync(filePath).isDirectory()) {
    res.writeHead(404);
    res.end("not found");
    return;
  }

  let content = fs.readFileSync(filePath);
  if (pathname === "/login.html") {
    content = Buffer.from(renderTemplate(content.toString("utf8")));
  } else if (pathname === "/config/data/voucher.js") {
    let js = content.toString("utf8");
    js = js.replace(/backendBaseUrl:\s*""/, 'backendBaseUrl: "http://localhost:8080/api/v1"');
    js = js.replace(/providerKey:\s*""/, 'providerKey: "kopi-net"');
    js = js.replace(/storefrontPath:\s*""/, 'storefrontPath: "/storefront/kopi-net"');
    content = Buffer.from(js);
  } else if (pathname === "/status.html") {
    content = Buffer.from(renderTemplate(content.toString("utf8")));
  }
  const ext = path.extname(filePath);
  res.writeHead(200, { "Content-Type": MIME[ext] || "application/octet-stream", "Cache-Control": "no-store" });
  res.end(content);
});

server.listen(PORT, "127.0.0.1", () => console.log("walk server on " + PORT));
