// Drive headless Chromium over the DevTools protocol (no deps) to screenshot interactive states.
// UPLOAD=/abs/file.png sets the page's photo input (Refuel's receipt flow).
// Usage: node scripts/cdp-shot.mjs <url> <out.png> <width> <height> "<js to run before shot>" [waitMs] ["<js after that>"]
// The second script runs in a fresh context, so the first may reload (e.g. to apply a layout).
import { spawn } from 'node:child_process';
import { writeFileSync } from 'node:fs';

const [url, out, w = '390', h = '844', js = '', wait = '1200', js2 = ''] = process.argv.slice(2);
const port = 9333 + Math.floor(Math.random() * 500);
const chrome = spawn('chromium', ['--headless=new', '--no-sandbox', '--disable-gpu', '--hide-scrollbars', `--remote-debugging-port=${port}`, `--window-size=${w},${h}`, 'about:blank'], { stdio: 'ignore' });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let ws;
for (let i = 0; i < 50; i++) {
  try {
    const list = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
    const page = list.find((t) => t.type === 'page');
    if (page) { ws = new WebSocket(page.webSocketDebuggerUrl); break; }
  } catch {}
  await sleep(200);
}
await new Promise((r) => ws.addEventListener('open', r));
let id = 0;
const pending = new Map();
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
});
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });

await send('Emulation.setDeviceMetricsOverride', { width: +w, height: +h, deviceScaleFactor: 1, mobile: +w < 600 });
await send('Page.enable');
await send('Page.navigate', { url });
await sleep(1500);
if (js) {
  const r = await send('Runtime.evaluate', { expression: `(async () => { ${js} })()`, awaitPromise: true });
  if (r.result?.exceptionDetails) console.error(JSON.stringify(r.result.exceptionDetails));
}
if (js2) {
  await sleep(1500);
  const r = await send('Runtime.evaluate', { expression: `(async () => { ${js2} })()`, awaitPromise: true });
  if (r.result?.exceptionDetails) console.error(JSON.stringify(r.result.exceptionDetails));
}
if (process.env.UPLOAD) {
  // Put a real file into the first non-camera <input type=file> and fire change.
  const doc = await send('DOM.getDocument', {});
  const q = await send('DOM.querySelector', { nodeId: doc.result.root.nodeId, selector: 'input[type=file]:not([capture])' });
  await send('DOM.setFileInputFiles', { nodeId: q.result.nodeId, files: [process.env.UPLOAD] });
}
await sleep(+wait);
const shot = await send('Page.captureScreenshot', { format: 'png' });
writeFileSync(out, Buffer.from(shot.result.data, 'base64'));
ws.close();
chrome.kill();
