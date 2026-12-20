const assert = require("node:assert/strict");
const { chromium } = require("playwright");

const local = process.argv[2];
assert.match(local, /^http:\/\/127\.0\.0\.1:\d+$/);
const standard = "https://qiezi.fleyx.com";
const custom = "https://stats.test";
const config = (options) => ({ CONFIG: { web_analytics: { qieziStatistics: options } } });

async function run(browser) {
  const initial = process.argv[3] ? JSON.parse(process.argv[3]) : {};
  let pv = initial.pv ?? 0;
  for (const file of ["qiezi_statistic.js", "qiezi_statistic.min.js"]) {
    let pagePv = initial[file] ?? 0;
    for (const [settings, service, notAdd] of [
      [{ qieziStatisticKey: "test" }, standard, "false"],
      [{ qieziStatisticHost: custom, qieziStatisticKey: "test" }, custom, "false"],
      [config({ app_key: "test", app_host: custom }), custom, "undefined"],
      [config({ app_key: "test", ignore_local: true }), standard, "true"],
    ]) {
      const page = await browser.newPage({ serviceWorkers: "block" });
      page.setDefaultTimeout(4000);
      const path = "/post/" + file;
      const origin = notAdd === "true" ? "http://localhost" : "https://blog.test";
      const script = "/qiezijs/1.0/" + file;
      const requests = [];
      // Fulfill every request locally. Never continue or fetch the original URL.
      await page.route("**/*", async (route) => {
        const url = new URL(route.request().url());
        if (url.origin === origin && url.pathname === path) {
          return route.fulfill({ contentType: "text/html", body: `
            <div id="qieziStatisticHtmlHostPv" style="display:none"><span id="qieziStatisticHtmlHostPvValue"></span></div>
            <div id="qieziStatisticHtmlHostUv" style="display:none"><span id="qieziStatisticHtmlHostUvValue"></span></div>
            <div id="qieziStatisticHtmlPost" style="display:none"><span id="qieziStatisticHtmlPostPv"></span></div>
            <script>Object.assign(window, ${JSON.stringify(settings)})</script>
            <script src="${service + script}"></script>` });
        }
        requests.push(url);
        if (url.origin !== service || ![script, "/qiezi/api/application/visit"].includes(url.pathname)) {
          return route.abort();
        }
        const res = await fetch(local + url.pathname + url.search, { redirect: "error" });
        return route.fulfill({ status: res.status, contentType: res.headers.get("content-type"), body: await res.text() });
      });
      await page.goto(origin + path + "?query=1#hash");
      if (notAdd !== "true") { pv++; pagePv++; }
      assert.equal(requests.length, 2);
      assert.equal(requests[0].pathname, script);
      assert.equal(requests[1].pathname, "/qiezi/api/application/visit");
      assert.deepEqual(Object.fromEntries(requests[1].searchParams), {
        callBack: "qieziStatisticHtmlCallBack", key: "test", path, notAdd,
      });
      for (const [id, value] of Object.entries({ HostPvValue: pv, HostUvValue: (initial.uv ?? 0) + 1, PostPv: pagePv })) {
        const element = page.locator("#qieziStatisticHtml" + id);
        await element.waitFor({ state: "visible" });
        assert.equal(await element.innerText(), String(value));
      }
      await page.close();
    }
  }
}

(async () => {
  const browser = await chromium.launch({ args: ["--host-resolver-rules=MAP * ~NOTFOUND", "--no-proxy-server"] });
  try { await run(browser); } finally { await browser.close(); }
})();
