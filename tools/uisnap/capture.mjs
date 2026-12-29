#!/usr/bin/env node
// uisnap CDP 截图助手：连接 Chromium 调试端口（Wails WebView --remote-debugging-port 或
// chrome/edge --headless --remote-debugging-port），等待就绪后输出小体积 JPEG 截图
// 或 PNG 帧序列（供 tools/uisnap 的 Go 程序组装拓扑 GIF）。零第三方依赖，
// 使用 Node >= 22 内置的 fetch / WebSocket。
//
// 用法：
//   node tools/uisnap/capture.mjs --cdp 27501 --out out.jpg
//     [--goto URL] [--hash '#games'] [--click 'selector']... [--eval 'js' | --eval '@file']
//     [--clip-selector 'selector'] [--reload] [--wait ms] [--timeout ms]
//     [--width 960 --height 600] [--quality 72 | --png]
//     [--frames 16 --interval 1500 --frames-dir dir]
import { writeFileSync, mkdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';

function parseArgs(argv) {
  const a = { click: [], wait: 3000, timeout: 30000, width: 960, height: 600, quality: 72 };
  for (let i = 0; i < argv.length; i++) {
    const k = argv[i];
    const str = () => argv[++i];
    switch (k) {
      case '--cdp': a.cdp = Number(str()); break;
      case '--out': a.out = str(); break;
      case '--goto': a.goto = str(); break;
      case '--hash': a.hash = str(); break;
      case '--click': a.click.push(str()); break;
      case '--clip-selector': a.clipSelector = str(); break;
      case '--eval': a.eval = str(); break;
      case '--url-match': a.urlMatch = str(); break;
      case '--reload': a.reload = true; break;
      case '--wait': a.wait = Number(str()); break;
      case '--timeout': a.timeout = Number(str()); break;
      case '--width': a.width = Number(str()); break;
      case '--height': a.height = Number(str()); break;
      case '--quality': a.quality = Number(str()); break;
      case '--png': a.png = true; break;
      case '--frames': a.frames = Number(str()); break;
      case '--interval': a.interval = Number(str()); break;
      case '--frames-dir': a.framesDir = str(); break;
      default: throw new Error(`未知参数 ${k}`);
    }
  }
  if (!a.cdp || (!a.out && !a.framesDir)) throw new Error('需要 --cdp 与 --out 或 --frames-dir');
  return a;
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

class CDP {
  constructor(ws) { this.ws = ws; this.id = 0; this.pending = new Map(); }
  static async connect(url) {
    const ws = new WebSocket(url);
    await new Promise((res, rej) => { ws.onopen = res; ws.onerror = () => rej(new Error('WebSocket 连接失败')); });
    const c = new CDP(ws);
    ws.onmessage = (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.id && c.pending.has(msg.id)) {
        const { res, rej } = c.pending.get(msg.id);
        c.pending.delete(msg.id);
        msg.error ? rej(new Error(`${msg.error.message} (${msg.error.data || ''})`)) : res(msg.result);
      }
    };
    return c;
  }
  send(method, params = {}) {
    const id = ++this.id;
    this.ws.send(JSON.stringify({ id, method, params }));
    return new Promise((res, rej) => this.pending.set(id, { res, rej }));
  }
  async evaluate(expression) {
    const r = await this.send('Runtime.evaluate', {
      expression, awaitPromise: true, returnByValue: true, userGesture: true,
    });
    if (r.exceptionDetails) {
      throw new Error(`页面内脚本异常: ${r.exceptionDetails.exception?.description || r.exceptionDetails.text}`);
    }
    return r.result?.value;
  }
  async screenshot(format, quality, clip) {
    const params = format === 'jpeg' ? { format, quality } : { format: 'png' };
    if (clip) params.clip = { ...clip, scale: 1 };
    const r = await this.send('Page.captureScreenshot', params);
    return Buffer.from(r.data, 'base64');
  }
  async clipRect(selector) {
    const rect = await this.evaluate(
      `(() => { const el = document.querySelector(${JSON.stringify(selector)});
        if (!el) throw new Error('clip 元素不存在: ' + ${JSON.stringify(selector)});
        const r = el.getBoundingClientRect();
        return { x: r.x, y: r.y, width: r.width, height: r.height }; })()`
    );
    if (!rect || rect.width < 2 || rect.height < 2) throw new Error(`clip 元素矩形无效: ${JSON.stringify(rect)}`);
    return rect;
  }
  close() { try { this.ws.close(); } catch { /* ignore */ } }
}

async function pickTarget(port, urlMatch) {
  const list = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
  const pages = list.filter((t) => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!pages.length) throw new Error('调试端口下没有可用的 page 目标');
  const hit = urlMatch ? pages.find((t) => t.url.includes(urlMatch)) : pages[0];
  if (!hit) throw new Error(`没有匹配 --url-match=${urlMatch} 的页面目标`);
  return hit;
}

async function waitReady(cdp, timeout) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeout) {
    try {
      if (await cdp.evaluate("document.readyState === 'complete'")) return;
    } catch { /* 页面跳转中，继续等 */ }
    await sleep(300);
  }
  throw new Error('等待页面就绪超时');
}

async function main() {
  const a = parseArgs(process.argv.slice(2));
  const target = await pickTarget(a.cdp, a.urlMatch);
  const cdp = await CDP.connect(target.webSocketDebuggerUrl);
  try {
    await cdp.send('Page.enable');
    await cdp.send('Runtime.enable');
    await cdp.send('Emulation.setDeviceMetricsOverride', {
      width: a.width, height: a.height, deviceScaleFactor: 1, mobile: false,
    });

    if (a.goto) {
      await cdp.send('Page.navigate', { url: a.goto });
      await waitReady(cdp, a.timeout);
    }
    for (const sel of a.click) {
      await cdp.evaluate(`document.querySelector(${JSON.stringify(sel)})?.click()`);
    }
    if (a.eval) {
      const expr = a.eval.startsWith('@') ? readFileSync(a.eval.slice(1), 'utf8') : a.eval;
      const v = await cdp.evaluate(expr);
      if (v !== undefined && v !== null) console.log(`eval => ${JSON.stringify(v)}`);
    }
    if (a.hash) await cdp.evaluate(`location.hash = ${JSON.stringify(a.hash)}`);
    if (a.reload) {
      await cdp.evaluate('location.reload()');
      await waitReady(cdp, a.timeout);
    }
    await sleep(a.wait);
    const clip = a.clipSelector ? await cdp.clipRect(a.clipSelector) : undefined;

    if (a.framesDir) {
      const n = a.frames || 16, iv = a.interval || 1500;
      mkdirSync(a.framesDir, { recursive: true });
      for (let i = 0; i < n; i++) {
        const buf = await cdp.screenshot('png', undefined, clip);
        writeFileSync(join(a.framesDir, `frame-${String(i + 1).padStart(3, '0')}.png`), buf);
        console.log(`frame ${i + 1}/${n} ${buf.length}B`);
        if (i < n - 1) await sleep(iv);
      }
    }
    if (a.out) {
      const format = a.png ? 'png' : 'jpeg';
      const buf = await cdp.screenshot(format, a.quality, clip);
      mkdirSync(dirname(a.out), { recursive: true });
      writeFileSync(a.out, buf);
      console.log(`saved ${a.out} ${buf.length}B`);
    }
  } finally {
    cdp.close();
  }
}

main().catch((e) => { console.error(`capture: ${e.message}`); process.exit(1); });
