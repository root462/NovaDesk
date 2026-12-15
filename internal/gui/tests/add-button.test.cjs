// Run with Node's test runner and Playwright on the module path; see README.md.
// The Providers page's "Add provider" sits at the right end of the page's head
// beside the search once a provider has been added, instead of in a bar
// under the list; before the first provider it stays the empty page's action.
// No backend, the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const presets = ["anthropic", "openai", "deepseek", "moonshot", "xai", "openrouter", "siliconflow", "groq"]
  .map((id, i) => ({ id, name: id, icon: "openai", kind: i < 5 ? "vendor" : "relay", chat: `https://api.${id}.example.com/v1`, added: false }));
const providers = Array.from({ length: 22 }, (_, i) => ({
  id: "p" + i, name: "Provider " + i, icon: ["openai", "deepseek", "claude"][i % 3], preset: "", host: "api.example.com",
  models: [], agents: [], key: { set: true, masked: "sk-…ab12" },
}));

function server(lang) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json({ providers, presets, excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": Add provider sits at the right of the Providers head once one exists", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async () => {
        const page = await (await browser.newContext({ viewport: { width: 900, height: 800 } })).newPage();
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang));
        await page.goto("http://novadesk.test/?view=providers");
        await page.locator("#providers .row").first().waitFor();
        await page.waitForFunction(() => document.querySelector("#addProvider")?.parentElement?.id === "pvHead");
        const pos = await page.evaluate(() => {
          const v = document.querySelector("#view-providers"), h = document.querySelector("#pvHead"), b = document.querySelector("#addProvider");
          const vr = v.getBoundingClientRect(), hr = h.getBoundingClientRect(), br = b.getBoundingClientRect();
          const first = v.querySelector("#providers .row").getBoundingClientRect();
          return {
            parent: b.parentElement.id, display: getComputedStyle(b).display,
            headVisible: !h.hidden && hr.height > 0,
            inside: br.left >= vr.left - 1 && br.right <= vr.right + 1 && br.top >= hr.top - 1 && br.bottom <= hr.bottom + 1,
            topRight: Math.abs(br.right - hr.right) <= 1, aboveRows: br.bottom <= first.top + 1,
            after: getComputedStyle(v.querySelector(".after-list")).display,
          };
        });
        assert.equal(pos.parent, "pvHead");
        assert.ok(pos.headVisible, "the head shows with providers");
        assert.ok(pos.inside && pos.topRight && pos.aboveRows, JSON.stringify(pos));
        assert.notEqual(pos.display, "none");
        assert.equal(pos.after, "none", "no empty add row under the list");
        assert(await page.locator("#addProvider").isVisible());

        await page.locator("#addProvider").click();
        await page.locator("#addSheet .tile").first().waitFor();
        await page.locator("#addSheet .row-head button").last().click();
        await page.locator("#addSheet").waitFor({ state: "hidden" });
        await page.waitForTimeout(400);
        const after = await page.evaluate(() => {
          const v = document.querySelector("#view-providers");
          return { parent: document.querySelector("#addProvider").parentElement.id, room: !!v.querySelector(".view-room"), after: getComputedStyle(v.querySelector(".after-list")).display };
        });
        assert.deepEqual(after, { parent: "pvHead", room: false, after: "none" });
        assert.deepEqual(errors, []);
      });
    }
  });
}
