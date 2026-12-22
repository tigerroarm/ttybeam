// Opt-in local check with a real Go PTY, bundled Worker and built browser viewer.
// Requires site/ and relay/ npm ci, a built CLI, and a Playwright installation.
// TTYBEAM_PLAYWRIGHT points to the installed playwright module.
// CHROMIUM_EXECUTABLE may point to an existing Chromium executable.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { readFile, writeFile, mkdtemp, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, extname } from "node:path";
import { createInterface } from "node:readline";
import { performance } from "node:perf_hooks";
import { fileURLToPath } from "node:url";
import { sampleEcho } from "./echo-probe.mjs";
import { testTmuxAttach } from "./test-tmux-attach.mjs";
import { startLinkProfile } from "./test-link-profile.mjs";

const root = new URL("../", import.meta.url);
const requireRelay = createRequire(new URL("relay/package.json", root));
const { Miniflare, convertV4MiniflareOptions } = requireRelay("miniflare");
const playwright = await import(process.env.TTYBEAM_PLAYWRIGHT || "playwright");
const browserName = process.env.TTYBEAM_BROWSER || "chromium";
assert(["chromium", "firefox", "webkit"].includes(browserName), "unsupported browser engine");
const browserType = playwright[browserName];
const linkProfile = process.env.TTYBEAM_LINK_PROFILE || "normal";
const temp = await mkdtemp(join(tmpdir(), "ttybeam-journey-"));
const siteDist = new URL("site/dist/", root);
const cli = process.env.TTYBEAM_BIN || fileURLToPath(new URL("bin/ttybeam", root));
const script = `
import sys, termios
attrs = termios.tcgetattr(sys.stdin)
attrs[3] &= ~termios.ECHO
termios.tcsetattr(sys.stdin, termios.TCSANOW, attrs)
print("TTYBEAM-FIXTURE-READY", flush=True)
for raw in sys.stdin:
    command = raw.strip()
    if command == "burst":
        sys.stdout.write(("abcdefghij" * 7 + "\\n") * 9000)
        print("TTYBEAM-BURST-DONE", flush=True)
    elif command == "short-burst":
        sys.stdout.write(("abcdefghij" * 7 + "\\n") * 96)
        print("TTYBEAM-SHORT-DONE", flush=True)
    elif command == "fullscreen-probe":
        import pathlib, time
        # Header and frame are intentionally sent only once. The counter then
        # changes while the viewer is offline without resetting the screen.
        print("\\x1b[?1049h\\x1b[2J\\x1b[HHEADER-QA-SENT-ONCE\\x1b[2;1H[QA FRAME]", end="", flush=True)
        for i in range(1, 101):
            print(f"\\x1b[3;1H\\x1b[2KCOUNTER-{i:03}", end="", flush=True)
            time.sleep(0.05)
        print("\\x1b[5;1HFINAL-QA", end="", flush=True)
        pathlib.Path(__file__).with_name("fullscreen.done").write_text("done")
        sys.stdin.readline()
        print("\\x1b[?1049l", end="", flush=True)
    elif command.startswith("ping-") and command[5:].isdigit():
        print("TTYBEAM-PONG-" + command[5:], flush=True)
`;
const types = {".html":"text/html; charset=utf-8", ".js":"text/javascript; charset=utf-8",
  ".css":"text/css; charset=utf-8", ".svg":"image/svg+xml", ".png":"image/png",
  ".woff2":"font/woff2"};
const cleanup = [];
async function run(bin, args, cwd) {
  const status = await new Promise((done, fail) => {
    const child = spawn(bin, args, {cwd, stdio:"inherit", env:{...process.env,
      XDG_CONFIG_HOME:temp, WRANGLER_SEND_METRICS:"false"}});
    child.once("error", fail);
    child.once("exit", done);
  });
  assert.equal(status, 0, bin + " failed");
}
function watch(selector, expected, page) {
  return page.waitForFunction(({selector, expected}) => {
    return Array.from(document.querySelectorAll(selector))
      .some((item) => item.textContent.includes(expected));
  }, {selector, expected}, {timeout:15000});
}
function mm(values) {
  const sorted = [...values].sort((a,b)=>a-b);
  return { samples: values.length, median_ms: Math.round(sorted[Math.floor((sorted.length - 1) * .5)]),
    max_ms: Math.round(sorted.at(-1)) };
}
try {
  await writeFile(join(temp, "fixture.py"), "#!/usr/bin/env python3\n" + script, {mode:0o700});
  await run(process.execPath, ["node_modules/wrangler/bin/wrangler.js", "deploy", "--dry-run",
    "--outdir", temp], new URL("relay/", root));
  const entry = (await readFile(join(temp,"index.js"),"utf8")).replace(/^\/\/# sourceMappingURL=.+$/m,"");
  const relay = new Miniflare(convertV4MiniflareOptions({host:"127.0.0.1",port:0,
    workers:[{name:"ttybeam-journey",modules:[{type:"ESModule",path:"index.js",contents:entry}],
      compatibilityDate:"2026-12-05",compatibilityFlags:["nodejs_compat"],
      durableObjects:{ROOMS:{className:"Room",useSQLite:true}}}]}));
  cleanup.push(()=>relay.dispose());
  const relayURL = new URL("/ws", await relay.ready);
  relayURL.protocol = "ws:";
  const shapedLink = await startLinkProfile(requireRelay("ws"), relayURL, linkProfile);
  cleanup.push(shapedLink.close);
  const site = createServer(async (req,res) => {
    try {
      const route = new URL(req.url,"http://127.0.0.1").pathname;
      if(route === "/config.js") {
        res.setHeader("content-type", types[".js"]);
        res.end("window.TTYBEAM_RELAY = " + JSON.stringify(shapedLink.url.href) + ";");
        return;
      }
      const relative = /^\/t\/[\w-]+\/?$/.test(route) ? "t/index.html" : (route === "/" ? "index.html" : route.slice(1));
      const file = new URL(relative, siteDist);
      if (!file.href.startsWith(siteDist.href)) {res.writeHead(404).end();return;}
      const body = await readFile(file);
      res.setHeader("content-type",types[extname(file.pathname)] || "application/octet-stream");
      res.end(body);
    } catch {res.writeHead(404).end();}
  });
  await new Promise((done,fail)=>{site.once("error",fail);site.listen(0,"127.0.0.1",done);});
  cleanup.push(()=>new Promise((done)=>site.close(done)));
  const viewerBase = "http://127.0.0.1:" + site.address().port;
  const host = spawn(cli, ["--json","--no-qr","--ttl","10m","--shell",join(temp,"fixture.py")], {env:{...process.env,
    TTYBEAM_RELAY:relayURL.href,TTYBEAM_VIEWER:viewerBase},stdio:["pipe","pipe","ignore"]});
  cleanup.push(()=>{host.stdin.destroy();host.kill();});
  const lines=createInterface({input:host.stdout});
  cleanup.push(()=>lines.close());
  const {url,readonly_url:readOnly} = await new Promise((done,fail)=>{
    const timeout=setTimeout(()=>fail(Error("CLI did not report a ready share")),8000);
    const finish=(action,value)=>{clearTimeout(timeout);action(value);};
    lines.once("line",(line)=>{try {finish(done,JSON.parse(line));} catch {finish(fail,Error("Invalid CLI ready record"));}});
    host.once("error",(e)=>finish(fail,e));
    host.once("exit",()=>finish(fail,Error("CLI exited before ready")));
  });
  const browser = await browserType.launch({executablePath:process.env.CHROMIUM_EXECUTABLE || undefined});
  cleanup.push(()=>browser.close());
  const context=await browser.newContext({viewport:{width:1280,height:780},locale:"en-US"});
  const page=await context.newPage();
  const measureEcho = process.env.TTYBEAM_ECHO_PROBE === "1";
  const measureReplay = process.env.TTYBEAM_REPLAY_PROBE === "1";
  await page.addInitScript(({probeEnabled,replayEnabled,fullscreenEnabled}) => {
    let current;
    const Native = window.WebSocket;
    window.WebSocket = class extends Native {
      constructor(...args) {
        super(...args);
        current=this;
        if (replayEnabled) {
          const wire = {frames:0, bytes:0, last:performance.now()};
          window.ttybeamReplayWire = wire;
          this.addEventListener("message",event=>{
            if (event.data instanceof ArrayBuffer) {
              wire.frames += 1;
              wire.bytes += event.data.byteLength;
              wire.last = performance.now();
            }
          });
        }
        if (probeEnabled) this.addEventListener("message",event=>{
          if (typeof event.data !== "string") window.ttybeamEchoProbe?.markReceive();
        });
      }
    };
    if (probeEnabled || fullscreenEnabled) window.ttybeamTestSocket = () => current;
    window.ttybeamTestDisconnect = () => current.close(4000,"fixture reconnect");
  }, {probeEnabled:measureEcho,replayEnabled:measureReplay,fullscreenEnabled:process.env.TTYBEAM_FULLSCREEN_PROBE === "1"});
  const rows = ".terminal-mount:not([hidden]) .xterm-rows";
  const start=performance.now();
  await page.goto(url);
  await watch(rows,"TTYBEAM-FIXTURE-READY",page);
  const startup=performance.now()-start;
  if (measureEcho) {
    const timings=await sampleEcho(page, 24);
    console.log(JSON.stringify({browser_engine:browserName,link_profile:linkProfile,...timings}));
  }
  assert.equal(new URL(page.url()).hash,"","share key left the address bar");

  // Keep the viewer genuinely offline until the host has finished changing
  // its alternate screen. Unlike the old burst marker, this final marker
  // cannot already be in the viewer before disconnect.
  let fullscreenProbe;
  if (process.env.TTYBEAM_FULLSCREEN_PROBE === "1") {
    const doneFile = join(temp, "fullscreen.done");
    fullscreenProbe = {
      fixture_started: false, offline_held: false, socket_reconnected: false,
      screen_correct: false, fresh_nonce: false, revoked: false,
    };
    const logProbeError = error => console.log(
      "fullscreen probe: " + String(error?.message ?? error).replace(/#[^\s"'<>]+/g, "#[redacted]"));
    try {
      await page.keyboard.type("fullscreen-probe");
      await page.keyboard.press("Enter");
      await watch(rows, "HEADER-QA-SENT-ONCE", page);
      fullscreenProbe.fixture_started = true;
      try {
        await context.setOffline(true);
        await page.evaluate(() => window.ttybeamTestDisconnect());
        await page.locator("#connectionBadge.is-offline").waitFor({timeout: 10000});
        // Ensure the final counter value was generated *after* disconnect.
        await assert.rejects(readFile(doneFile, "utf8"), {code: "ENOENT"});
        const until = Date.now() + 12000;
        for (;;) {
          const done = await readFile(doneFile, "utf8").catch(error => {
            if (error.code !== "ENOENT") throw error;
            return "";
          });
          if (done === "done") break;
          assert.ok(Date.now() < until, "host counter did not finish");
          await new Promise(resolve => setTimeout(resolve, 100));
        }
        assert.equal(await page.locator("#connectionBadge.is-online").isVisible(), false);
        assert.equal(await page.evaluate(() => window.ttybeamTestSocket().readyState === WebSocket.OPEN), false);
        assert.equal((await page.locator(rows).textContent()).includes("FINAL-QA"), false);
        fullscreenProbe.offline_held = true;
      } finally {
        await context.setOffline(false);
      }
      await page.locator("#connectionBadge.is-online").waitFor({timeout: 15000});
      assert.equal(await page.evaluate(() => window.ttybeamTestSocket().readyState === WebSocket.OPEN), true);
      fullscreenProbe.socket_reconnected = true;
      await watch(rows, "FINAL-QA", page);
      const visible = (await page.locator(rows + " > div").allTextContents()).map(line => line.trim());
      fullscreenProbe.screen_correct =
        visible[0] === "HEADER-QA-SENT-ONCE" &&
        visible[1] === "[QA FRAME]" &&
        visible[2] === "COUNTER-100" &&
        visible[4] === "FINAL-QA";
      console.log(JSON.stringify({fullscreen_visible_rows: visible.slice(0, 6)}));
    } catch (error) {
      logProbeError(error);
    }
    // Exit the alternate screen, then send a previously unused nonce.
    // Record input independently even if screen reconstruction failed.
    try {
      await page.keyboard.press("Enter");
      await page.keyboard.type("ping-987654");
      await page.keyboard.press("Enter");
      await watch(rows, "TTYBEAM-PONG-987654", page);
      fullscreenProbe.fresh_nonce = true;
    } catch (error) {
      logProbeError(error);
    }
    console.log(JSON.stringify({fullscreen_probe_before_revoke: fullscreenProbe}));
  }
  const latency=[];
  for(let i=0;i<5;i++){
    const started=performance.now();
    await page.keyboard.type("ping-"+i);
    await page.keyboard.press("Enter");
    await watch(rows,"TTYBEAM-PONG-"+i,page);
    latency.push(performance.now()-started);
  }
  async function measureVisibleReplay(marker) {
    const start=performance.now();
    await page.evaluate(()=>window.ttybeamTestDisconnect());
    await page.locator("#connectionBadge.is-offline").waitFor();
    await page.locator("#connectionBadge.is-online").waitFor();
    await watch(rows,marker,page);
    const visibleMs=Math.round(performance.now()-start);
    const visibleBytes=await page.evaluate(()=>window.ttybeamReplayWire.bytes);
    // The shaped link delivers the largest V1 replay frames well inside
    // this quiet window; there is no live traffic from the fixture here.
    await page.waitForFunction(()=>performance.now()-window.ttybeamReplayWire.last >= 300);
    const {frames,bytes}=await page.evaluate(()=>window.ttybeamReplayWire);
    return {visible_ms:visibleMs,bytes_at_marker:visibleBytes,total_binary_bytes:bytes,binary_frames:frames};
  }
  const replayCases={};
  if (measureReplay) {
    await page.keyboard.type("short-burst");
    await page.keyboard.press("Enter");
    await watch(rows,"TTYBEAM-SHORT-DONE",page);
    replayCases.one_short=await measureVisibleReplay("TTYBEAM-SHORT-DONE");
  }
  const burstStart=performance.now();
  await page.keyboard.type("burst");
  await page.keyboard.press("Enter");
  await watch(rows,"TTYBEAM-BURST-DONE",page);
  const burst=performance.now()-burstStart;
  if (measureReplay) replayCases.one_large=await measureVisibleReplay("TTYBEAM-BURST-DONE");
  const reconnect=[];
  for(let i=0;i<5;i++){
    const started=performance.now();
    await page.evaluate(()=>window.ttybeamTestDisconnect());
    await page.locator("#connectionBadge.is-offline").waitFor();
    await page.locator("#connectionBadge.is-online").waitFor();
    await watch(rows,"TTYBEAM-BURST-DONE",page);
    reconnect.push(performance.now()-started);
  }
  const mobileOptions = browserName === "firefox"
    ? {viewport:{width:390,height:664},hasTouch:true,deviceScaleFactor:3}
    : playwright.devices["iPhone 13"];
  const mobile=await browser.newContext({...mobileOptions,locale:"zh-CN"});
  const mobilePage=await mobile.newPage();
  await mobilePage.goto(readOnly);
  await watch(rows,"TTYBEAM-BURST-DONE",mobilePage);
  assert.equal(await mobilePage.locator("#viewerApp").getAttribute("data-mode"),"read");
  assert.equal(await mobilePage.locator("#newSession").isVisible(),false);
  assert.equal(new URL(mobilePage.url()).hash,"");
  let pasteRecovery = false;
  if (process.env.TTYBEAM_REQUIRE_PASTE === "1") {
    await mobilePage.reload();
    await mobilePage.locator("#pasteShareInput").fill(readOnly);
    await mobilePage.locator("#pasteShareOpen").click();
    await watch(rows,"TTYBEAM-BURST-DONE",mobilePage);
    assert.equal(await mobilePage.locator("#pasteShareInput").inputValue(),"");
    assert.equal(await mobilePage.locator("#viewerApp").getAttribute("data-mode"),"read");
    assert.equal(new URL(mobilePage.url()).hash,"");
    pasteRecovery = true;
  }
  let workspaceNavigation = false;
  if (process.env.TTYBEAM_REQUIRE_PASTE === "1") {
    const original = await page.locator(".terminal-mount:not([hidden])").getAttribute("data-session-id");
    await page.locator("#newSession").click();
    await page.waitForFunction(() => document.querySelectorAll(".terminal-mount").length === 2);
    await page.locator("#sessionTabs [role=tab]").last().click();
    const selected = await page.locator(".terminal-mount:not([hidden])").getAttribute("data-session-id");
    assert.notEqual(selected,original);
    await page.evaluate(()=>window.ttybeamTestDisconnect());
    await page.locator("#connectionBadge.is-offline").waitFor();
    await page.locator("#connectionBadge.is-online").waitFor();
    assert.equal(await page.locator(".terminal-mount:not([hidden])").getAttribute("data-session-id"),selected);
    await mobilePage.waitForFunction(() => document.querySelectorAll(".terminal-mount").length === 2);
    assert.equal(await mobilePage.locator(".session-tab-close").count(),0);
    workspaceNavigation = true;
    if (measureReplay) {
      await page.keyboard.type("short-burst");
      await page.keyboard.press("Enter");
      await watch(rows,"TTYBEAM-SHORT-DONE",page);
      replayCases.two_short_selected=await measureVisibleReplay("TTYBEAM-SHORT-DONE");
      await page.locator("#sessionTabs [role=tab]").first().click();
      replayCases.two_large_selected=await measureVisibleReplay("TTYBEAM-BURST-DONE");
    }
  }
  if (measureReplay) console.log(JSON.stringify({browser_engine:browserName,link_profile:linkProfile,replay_cases:replayCases}));
  const report={browser_engine:browserName, browser:browser.version(), link_profile:linkProfile, startup_ms:Math.round(startup),input_roundtrip:mm(latency),
    burst_payload_bytes:71 * 9000,burst_ms:Math.round(burst),reconnect_and_replay:mm(reconnect),
    mobile_read_only:true, paste_recovery:pasteRecovery, workspace_navigation:workspaceNavigation};
  if (process.env.TTYBEAM_REQUIRE_PASTE === "1") {
    const mobileWritable=await mobile.newPage();
    await mobileWritable.addInitScript(() => {
      const encrypt = crypto.subtle.encrypt.bind(crypto.subtle);
      const Native = window.WebSocket;
      let current;
      window.WebSocket = class extends Native {
        constructor(...args) { super(...args); current = this; }
      };
      window.ttybeamPauseNextInput = false;
      window.ttybeamResumeInput = undefined;
      crypto.subtle.encrypt = async (...args) => {
        if (window.ttybeamPauseNextInput) {
          window.ttybeamPauseNextInput = false;
          await new Promise((done) => { window.ttybeamResumeInput = done; });
        }
        return encrypt(...args);
      };
      window.ttybeamDropInputConnection = () => {
        current.close(4000, "fixture reconnect during mobile input");
        window.ttybeamResumeInput();
      };
    });
    await mobileWritable.goto(url);
    await mobileWritable.locator("#imeTrigger").click();
    await mobileWritable.locator("#imeInput").fill("ping-900");
    await mobileWritable.locator("#imeSendEnter").click();
    await watch(rows,"TTYBEAM-PONG-900",mobileWritable);
    report.mobile_writable_ime = true;
    await mobileWritable.locator("#imeInput").fill("ping-901");
    await mobileWritable.evaluate(() => { window.ttybeamPauseNextInput = true; });
    await mobileWritable.locator("#imeSendEnter").click();
    await mobileWritable.waitForFunction(() => Boolean(window.ttybeamResumeInput));
    await mobileWritable.evaluate(() => window.ttybeamDropInputConnection());
    assert.equal(await mobileWritable.locator("#imeInput").inputValue(), "ping-901", "unsent draft was lost");
    await watch("#viewerToast", "草稿已保留", mobileWritable);
    await mobileWritable.locator("#connectionBadge.is-online").waitFor();
    await mobileWritable.locator("#imeSendEnter").click();
    await watch(rows,"TTYBEAM-PONG-901",mobileWritable);
    assert.equal(await mobileWritable.locator("#imeInput").inputValue(), "");
    report.mobile_draft_retained_on_disconnect = true;
    await mobileWritable.locator("#imeClose").click();
    await mobileWritable.setViewportSize({width:844,height:390});
    await mobileWritable.locator("#mobileInputUi").waitFor({state:"visible"});
    assert.equal(await mobileWritable.locator("#quickKeys").isVisible(), true);
    report.mobile_landscape_keys = true;
    await new Promise((done,fail)=>{
      const timeout=setTimeout(()=>fail(Error("host did not stop after SIGTERM")),8000);
      host.once("exit",()=>{clearTimeout(timeout);done();});
      host.kill("SIGTERM");
    });
    const stalePage=await context.newPage();
    await stalePage.goto(readOnly);
    await watch("#overlayTitle","This share is no longer available",stalePage);
    assert.equal(await stalePage.locator("#newSession").isVisible(),false);
    report.stopped_share_rejected = true;
  }
  if (process.env.TTYBEAM_ATTACH_TMUX === "1") {
    await testTmuxAttach({temp, cli, relay:relayURL.href, viewer:viewerBase, context, watch, rows});
    report.tmux_lifecycle = true;
  }
  if (fullscreenProbe) {
    fullscreenProbe.revoked = report.stopped_share_rejected === true;
    report.fullscreen_probe = fullscreenProbe;
  }
  console.log(JSON.stringify(report));
  if (fullscreenProbe) {
    assert.ok(Object.values(fullscreenProbe).every(Boolean),
      "fullscreen reconnect probe did not satisfy every criterion");
  }
} catch (error) {
  // URLs in browser errors can include synthetic share keys. Even test keys
  // should not leave the test process.
  console.error(String(error?.stack ?? error).replace(/#[^\s"'<>]+/g,"#[redacted]"));
  process.exitCode = 1;
} finally {
  for (const dispose of cleanup.reverse()) await dispose();
  await rm(temp,{recursive:true,force:true});
}
