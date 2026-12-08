import {spawn} from "node:child_process";
import {once} from "node:events";
import {mkdtemp, rm} from "node:fs/promises";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {setTimeout as delay} from "node:timers/promises";

const directory = await mkdtemp(join(tmpdir(), "languagerelay-browser-"));

async function until(work, name) {
  for (let i = 0; i < 120; i++) {
    if (await work()) return;
    await delay(75);
  }
  throw new Error("Timed out: " + name);
}

async function remote(browser) {
  let startup = "";
  browser.stderr.on("data", chunk => {startup += chunk;});
  await until(() => startup.includes("DevTools listening on"), "browser opened");
  const port = /127[.]0[.]0[.]1:(\d+)\/devtools/.exec(startup)[1];
  const tabs = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json();
  const socket = new WebSocket(tabs.find(item => item.type === "page").webSocketDebuggerUrl);
  await once(socket, "open");
  let next = 0;
  const handlers = new Map();
  socket.addEventListener("message", event => {
    const reply = JSON.parse(event.data);
    handlers.get(reply.id)?.(reply);
  });
  function send(method, params = {}) {
    const id = ++next;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        handlers.delete(id);
        reject(new Error("Browser request timed out: " + method));
      }, 8000);
      handlers.set(id, reply => {
        clearTimeout(timer);
        handlers.delete(id);
        if (reply.error) reject(new Error(reply.error.message));
        else resolve(reply.result);
      });
      socket.send(JSON.stringify({id, method, params}));
    });
  }
  return {
    send,
    close() {socket.close();},
    async evaluate(action, ...args) {
      const payload = "(" + action.toString() + ")(..." + JSON.stringify(args) + ")";
      const reply = await send("Runtime.evaluate", {
        expression: payload, awaitPromise: true, returnByValue: true,
      });
      if (reply.exceptionDetails) {
        throw new Error(reply.exceptionDetails.exception?.description ?? reply.exceptionDetails.text);
      }
      return reply.result.value;
    },
  };
}

async function release(child) {
  if (child && child.exitCode === null && child.signalCode === null) {
    const closed = once(child, "close");
    child.kill();
    await closed;
  }
}

let server;
let browser;
let page;
try {
  const exe = join(directory, process.platform === "win32" ? "relay.exe" : "relay");
  const build = spawn("go", ["build", "-o", exe, "./cmd/languagerelay"], {stdio: "inherit"});
  const [code] = await once(build, "close");
  if (code !== 0) throw new Error("Go build failed");
  const {createServer} = await import("node:net");
  const probe = createServer();
  probe.listen(0, "127.0.0.1");
  await once(probe, "listening");
  const port = probe.address().port;
  await new Promise(resolve => probe.close(resolve));
  const address = "127.0.0.1:" + port;
  const origin = "http://" + address;
  server = spawn(exe, ["-addr", address, "-data", join(directory, "shows")], {stdio: ["ignore","ignore","pipe"]});
  await until(() => fetch(origin + "/healthz").then(res => res.ok).catch(() => false), "service open");
  browser = spawn(process.env.CHROMIUM_BIN ?? "chromium", [
    "--headless", "--disable-gpu", "--remote-debugging-port=0",
    "--remote-debugging-address=127.0.0.1", "--window-size=1360,920",
    "--user-data-dir=" + join(directory, "profile"), "about:blank",
  ], {stdio: ["ignore", "ignore", "pipe"]});
  page = await remote(browser);
  const run = page.evaluate;
  await page.send("Page.navigate", {url: origin});
  await until(() => run(() => document.querySelector("#shows option")?.textContent === "暂无场次"), "empty archive");
  await run(() => {document.getElementById("import").open = true;});
  const {root} = await page.send("DOM.getDocument");
  const {nodeId} = await page.send("DOM.querySelector", {nodeId: root.nodeId, selector: "#input-file"});
  await page.send("DOM.setFileInputFiles", {nodeId, files: [join(process.cwd(), "fixtures", "forum.json")]});
  await run(() => document.getElementById("check-file").click());
  await until(() => run(() => !document.getElementById("publish").disabled), "source inspected");
  if ((await (await fetch(origin + "/shows")).json()).shows.length) throw new Error("Preview mutated archive.");
  await run(() => document.getElementById("publish").click());
  await until(() => run(() => document.querySelectorAll("#results article").length === 7), "published results");
  await run(() => {
    document.getElementById("segment").value = "intro";
    document.getElementById("moment").value = "1800";
    document.querySelector("#scope button").click();
  });
  await until(() => run(() => document.querySelector('[data-demand="intro-de"] .status')?.textContent === "按时" &&
    document.querySelectorAll("#results article").length === 3), "native cutoff checked");
  await run(() => {
    const select = document.querySelector("#filters select[name=target]");
    select.value = "de";
    select.dispatchEvent(new Event("input", {bubbles:true}));
  });
  const exported = await run(async () => {
    const csv = async id => (await fetch(document.getElementById(id).href)).text();
    return [await csv("desk-csv"), await csv("evidence-link"), await csv("briefing-link")];
  });
  if (exported[0].includes("intro-fr") || !exported[1].includes("intro-fr") ||
      !exported[2].includes("intro-relay-de") || exported[2].includes("intro-fr")) {
    throw new Error("Current filter and native evidence exports disagreed.");
  }
  await run(() => document.querySelector('[data-panel="timeline-panel"]').click());
  await until(() => run(() => Boolean(document.querySelector('.handoff[data-id="intro-relay-de"]'))), "live handoff markup");
  await run(() => document.querySelector('.handoff[data-id="intro-relay-de"]').dispatchEvent(new MouseEvent("click")));
  await until(() => run(() => document.getElementById("track-values").textContent.includes("intro-pivot")), "evidence timeline inspection");
  await run(() => {
    document.querySelector('[data-panel="compare-panel"]').click();
    document.querySelector("#compare-form input").value = "1799";
    document.querySelector("#compare-form button").click();
  });
  await until(() => run(() => document.getElementById("compare-table").textContent.includes("断开") &&
    document.getElementById("compare-table").textContent.includes("按时")), "native comparison");
  await run(() => {
    document.querySelector('[data-panel="review-panel"]').click();
    document.querySelector('[data-demand="intro-de"] > button').click();
  });
  await until(() => run(() => document.getElementById("notes").textContent.includes("暂无")), "note archive read");
  await run(() => {
    const form = document.getElementById("note-form");
    form.elements.text.value = "复核德语台接听点";
    form.querySelector("button").click();
  });
  await until(() => run(() => document.querySelector(".journal-entry")?.textContent.includes("复核德语台接听点")), "note saved");
  await run(() => document.querySelector(".journal-entry .soft").click());
  await until(() => run(() => document.querySelector(".journal-entry .status")?.textContent === "已复核"), "note closed");
  await run(() => document.querySelector(".journal-entry .time-link").click());
  await until(() => run(() => !document.getElementById("review-panel").hidden &&
    document.getElementById("moment").value === "1800"), "restored captured replay");
  await page.send("Page.reload");
  await until(() => run(() => document.querySelectorAll("#results article").length === 7), "archive persisted after reload");
  await run(() => document.querySelector('[data-panel="journal-panel"]').click());
  await until(() => run(() => document.querySelector(".journal-entry .status")?.textContent === "已复核"), "reopened saved note");
  await run(() => {
    document.getElementById("segment").value = "remarks";
    document.getElementById("latest").click();
  });
  await until(() => run(() => document.querySelector('[data-demand="remarks-es"] .status')?.textContent === "待确认"),
    "tentative delivery waits for confirmation");
  await run(() => {
    document.querySelector('[data-demand="remarks-es"] details').open = true;
    const rows = [...document.querySelectorAll('[data-demand="remarks-es"] .source')];
    const row = rows.find(item => item.querySelector("strong").textContent === "remarks-pivot-fr");
    row.querySelector("button").click();
  });
  await until(() => run(() => document.querySelector('[data-demand="remarks-es"] .status')?.textContent === "按时" &&
    document.querySelector('[data-demand="remarks-es"] .source .status')?.textContent === "已确认"),
    "confirmed source counts as delivered");
  console.log("LanguageRelay browser PASS: preflight, publication, native cutoffs, synced exports, timeline, comparison, follow-up reopen and source confirmation.");
} catch (error) {
  if (page) console.error(await page.evaluate(() => document.body.innerText));
  throw error;
} finally {
  page?.close();
  await release(browser);
  await release(server);
  await rm(directory, {recursive: true, force: true, maxRetries: 10, retryDelay: 150});
}

