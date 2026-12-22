// Real, isolated tmux lifecycle smoke. Never uses the user's tmux server.
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

const exec = promisify(execFile);
const quote = value => "'" + value.replaceAll("'", "'\\''") + "'";
async function waitForFile(path, accept) {
  const deadline = Date.now() + 12000;
  while (Date.now() < deadline) {
    const text = await readFile(path, "utf8").catch(error => {
      if (error.code !== "ENOENT") throw error;
      return "";
    });
    const value = accept(text);
    if (value !== undefined) return value;
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  throw new Error("tmux attach did not reach the expected state");
}

export async function testTmuxAttach({ temp, cli, relay, viewer, context, watch, rows }) {
  for (const scenario of ["stop", "idle"]) {
    // A private socket with no inherited tmux/Wave configuration or sessions.
    const socket = join(temp, "tmux-" + scenario + ".sock");
    const env = { ...process.env };
    delete env.TMUX;
    delete env.TMUX_PANE;
    delete env.WAVETERM_JWT;
    const tmux = async (...args) => (await exec("tmux", ["-S", socket, "-f", "/dev/null", ...args], { env, timeout: 8000 })).stdout.trim();
    const base = join(temp, "attach-" + scenario);
    const helper = base + ".sh";
    await writeFile(helper, "#!/bin/sh\n" +
      "unset WAVETERM_JWT\n" +
      "TTYBEAM_RELAY=" + quote(relay) + " TTYBEAM_VIEWER=" + quote(viewer) + " " +
      quote(cli) + " attach --json --no-qr --ttl 5m >" + quote(base + ".json") +
      " 2>" + quote(base + ".log") + "\n" +
      "printf '%s' \"$?\" >" + quote(base + ".status") + "\n", { mode: 0o700 });
    let page;
    let stale;
    try {
      const pane = await tmux("new-session", "-d", "-s", "fixture", "-x", "120", "-y", "40",
        "-P", "-F", "#{pane_id}", quote(join(temp, "fixture.py")));
      const helperPane = await tmux("split-window", "-d", "-t", pane, "-P", "-F", "#{pane_id}", quote(helper));
      const data = await waitForFile(base + ".json", text => {
        if (!text.includes("\n")) return undefined;
        const value = JSON.parse(text.trim());
        assert.equal(value.status, "ready");
        return value;
      });
      page = await context.newPage();
      await page.goto(data.url);
      await watch(rows, "TTYBEAM-FIXTURE-READY", page);
      await page.keyboard.type("ping-1234");
      await page.keyboard.press("Enter");
      await watch(rows, "TTYBEAM-PONG-1234", page);
      if (scenario === "stop") {
        await tmux("send-keys", "-t", helperPane, "-H", "1e");
        await waitForFile(base + ".log", text => text.includes(data.url) ? true : undefined);
        await tmux("send-keys", "-t", helperPane, "-H", "1d");
      } else {
        await tmux("kill-pane", "-t", pane);
      }
      assert.equal(await waitForFile(base + ".status", text => text.trim() || undefined), "0");
      if (scenario === "stop") {
        // Stopping the share must not terminate a pre-existing user pane.
        const panes = await tmux("list-panes", "-t", "fixture", "-F", "#{pane_id}");
        assert.ok(panes.split("\n").includes(pane));
        await tmux("send-keys", "-t", pane, "-l", "ping-5678");
        await tmux("send-keys", "-t", pane, "Enter");
        const stopDeadline = Date.now() + 5000;
        while (true) {
          if ((await tmux("capture-pane", "-p", "-t", pane)).includes("TTYBEAM-PONG-5678")) break;
          assert.ok(Date.now() < stopDeadline, "original tmux pane unusable after stopping share");
          await new Promise(resolve => setTimeout(resolve, 100));
        }
      }
      stale = await context.newPage();
      await stale.goto(data.readonly_url);
      await watch("#overlayTitle", "This share is no longer available", stale);
    } finally {
      await stale?.close();
      await page?.close();
      await tmux("kill-server").catch(() => {});
    }
  }
}
