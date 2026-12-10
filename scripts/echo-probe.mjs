// Test-only visibility into the loopback fixture. It records timestamps, not
// WebCrypto arguments, WebSocket payloads, URLs, or terminal contents.
export function installEchoProbe() {
  let sample;
  const mark = (name) => {
    if (sample?.enter !== undefined && sample[name] === undefined) sample[name] = performance.now();
  };
  addEventListener("keydown", (event) => {
    if (event.key === "Enter" && sample && sample.enter === undefined) sample.enter = performance.now();
  }, true);
  const socket = window.ttybeamTestSocket();
  const send = socket.send.bind(socket);
  socket.send = (data) => {
    if (typeof data !== "string") mark("send");
    return send(data);
  };
  for (const operation of ["encrypt", "decrypt"]) {
    const native = crypto.subtle[operation].bind(crypto.subtle);
    Object.defineProperty(crypto.subtle, operation, {
      value: (...args) => {
        mark(operation + "Start");
        return native(...args).then((result) => {
          mark(operation + "End");
          return result;
        });
      },
    });
  }
  const selector = ".terminal-mount:not([hidden]) .xterm-rows";
  new MutationObserver(() => {
    if (sample?.enter === undefined || sample.visible !== undefined) return;
    if (document.querySelector(selector)?.textContent?.includes(sample.marker)) mark("visible");
  }).observe(document.getElementById("terminalStack"), {subtree:true, childList:true, characterData:true});
  window.ttybeamEchoProbe = {
    markReceive() { mark("receive"); },
    prepare(marker) { sample = {marker}; },
    read() {
      if (sample?.visible === undefined) return undefined;
      const { marker, ...timings } = sample;
      return timings;
    },
  };
}

export async function sampleEcho(page, count) {
  await page.evaluate(installEchoProbe);
  const samples=[];
  for (let i=0;i<count;i++) {
    const serial=String(10_000+i);
    await page.keyboard.insertText("ping-"+serial);
    // Only measure the final Enter, not Playwright's command preparation.
    await page.waitForTimeout(20);
    await page.evaluate((marker)=>window.ttybeamEchoProbe.prepare(marker),"TTYBEAM-PONG-"+serial);
    await page.keyboard.press("Enter");
    await page.waitForFunction(()=>window.ttybeamEchoProbe.read() !== undefined);
    const t=await page.evaluate(()=>window.ttybeamEchoProbe.read());
    if (!(t.enter <= t.encryptStart && t.encryptStart <= t.encryptEnd &&
      t.encryptEnd <= t.send && t.send <= t.receive && t.receive <= t.decryptStart &&
      t.decryptStart <= t.decryptEnd && t.decryptEnd <= t.visible)) {
      throw Error("Echo probe did not observe all stages in order");
    }
    samples.push({
      keyboard_to_encrypt: t.encryptStart-t.enter,
      encrypt: t.encryptEnd-t.encryptStart,
      send_to_receive: t.receive-t.send,
      receive_to_decrypt: t.decryptStart-t.receive,
      decrypt: t.decryptEnd-t.decryptStart,
      decrypt_to_visible: t.visible-t.decryptEnd,
      key_to_visible: t.visible-t.enter,
    });
  }
  const round=(value)=>Math.round(100*value)/100;
  const stages={};
  for (const name of Object.keys(samples[0])) {
    const values=samples.map(x=>x[name]).sort((a,b)=>a-b);
    stages[name]={p50:round(values[Math.floor((count-1)*.5)]),p95:round(values[Math.ceil(count*.95)-1])};
  }
  return { samples:count, units:"ms", phases:stages };
}
