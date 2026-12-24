// portal-ui 内置 GIF 编码器：把 capturePage 输出的 PNG 帧序列编码为循环 GIF。
// 纯 Node 实现（zlib 内置），无第三方依赖：
//   PNG 解码（非隔行、8-bit）→ 盒式下采样 → 全局中位切分调色板（256 色）→ LZW/GIF89a。
// 被 main.js 的拓扑导出模式（--export-gif）调用。
'use strict';

const zlib = require('zlib');

// ---------- PNG 解码 ----------
function decodePNG(buf) {
  if (buf.readUInt32BE(0) !== 0x89504e47) throw new Error('非 PNG 数据');
  let off = 8;
  let width = 0, height = 0, bitDepth = 0, colorType = 0;
  const idat = [];
  while (off + 8 <= buf.length) {
    const len = buf.readUInt32BE(off);
    const type = buf.toString('ascii', off + 4, off + 8);
    const data = buf.subarray(off + 8, off + 8 + len);
    if (type === 'IHDR') {
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
      bitDepth = data[8];
      colorType = data[9];
      if (data[12] !== 0) throw new Error('不支持隔行 PNG');
    } else if (type === 'IDAT') {
      idat.push(data);
    } else if (type === 'IEND') {
      break;
    }
    off += 12 + len;
  }
  if (bitDepth !== 8) throw new Error('仅支持 8-bit PNG（实际 ' + bitDepth + '）');
  const channels = { 0: 1, 2: 3, 4: 2, 6: 4 }[colorType];
  if (!channels) throw new Error('不支持的 PNG 颜色类型 ' + colorType);
  const raw = zlib.inflateSync(Buffer.concat(idat));
  const stride = width * channels;
  const out = Buffer.alloc(width * height * 4, 255);
  let prev = Buffer.alloc(stride);
  let p = 0;
  for (let y = 0; y < height; y++) {
    const ft = raw[p++];
    const cur = Buffer.from(raw.subarray(p, p + stride));
    p += stride;
    for (let x = 0; x < stride; x++) {
      const a = x >= channels ? cur[x - channels] : 0;
      const b = prev[x];
      const c = x >= channels ? prev[x - channels] : 0;
      if (ft === 1) cur[x] = (cur[x] + a) & 255;
      else if (ft === 2) cur[x] = (cur[x] + b) & 255;
      else if (ft === 3) cur[x] = (cur[x] + ((a + b) >> 1)) & 255;
      else if (ft === 4) {
        const pa = Math.abs(b - c), pb = Math.abs(a - c), pc = Math.abs(a + b - 2 * c);
        const pr = (pa <= pb && pa <= pc) ? a : (pb <= pc ? b : c);
        cur[x] = (cur[x] + pr) & 255;
      }
    }
    prev = cur;
    for (let x = 0; x < width; x++) {
      const di = (y * width + x) * 4;
      if (channels === 4) {
        out[di] = cur[x * 4]; out[di + 1] = cur[x * 4 + 1]; out[di + 2] = cur[x * 4 + 2]; out[di + 3] = cur[x * 4 + 3];
      } else if (channels === 3) {
        out[di] = cur[x * 3]; out[di + 1] = cur[x * 3 + 1]; out[di + 2] = cur[x * 3 + 2];
      } else if (channels === 1) {
        out[di] = out[di + 1] = out[di + 2] = cur[x];
      } else {
        out[di] = out[di + 1] = out[di + 2] = cur[x * 2]; out[di + 3] = cur[x * 2 + 1];
      }
    }
  }
  return { width, height, data: out };
}

// ---------- 盒式下采样 ----------
function resizeBox(img, targetWidth) {
  const { width, height, data } = img;
  if (!targetWidth || targetWidth >= width) return img;
  const nw = targetWidth;
  const nh = Math.max(1, Math.round(height * targetWidth / width));
  const out = Buffer.alloc(nw * nh * 4);
  const sx = width / nw, sy = height / nh;
  for (let y = 0; y < nh; y++) {
    const y0 = Math.floor(y * sy), y1 = Math.max(y0 + 1, Math.floor((y + 1) * sy));
    for (let x = 0; x < nw; x++) {
      const x0 = Math.floor(x * sx), x1 = Math.max(x0 + 1, Math.floor((x + 1) * sx));
      let r = 0, g = 0, b = 0, n = 0;
      for (let yy = y0; yy < y1; yy++) {
        for (let xx = x0; xx < x1; xx++) {
          const si = (yy * width + xx) * 4;
          r += data[si]; g += data[si + 1]; b += data[si + 2]; n++;
        }
      }
      const di = (y * nw + x) * 4;
      out[di] = r / n; out[di + 1] = g / n; out[di + 2] = b / n; out[di + 3] = 255;
    }
  }
  return { width: nw, height: nh, data: out };
}

// ---------- 全局调色板：中位切分 ----------
function medianCut(frames, maxColors) {
  const samples = [];
  const total = frames.reduce((s, f) => s + f.width * f.height, 0);
  const step = Math.max(1, Math.floor(total / 60000));
  let seen = 0;
  for (const f of frames) {
    for (let i = 0; i < f.width * f.height; i++) {
      if ((seen++ + i) % step !== 0) continue;
      const si = i * 4;
      samples.push([f.data[si], f.data[si + 1], f.data[si + 2]]);
    }
  }
  let boxes = [samples];
  while (boxes.length < maxColors) {
    let bi = -1, bestScore = -1;
    for (let i = 0; i < boxes.length; i++) {
      const box = boxes[i];
      if (box.length < 2) continue;
      let mn = [255, 255, 255], mx = [0, 0, 0];
      for (const p of box) for (let c = 0; c < 3; c++) { if (p[c] < mn[c]) mn[c] = p[c]; if (p[c] > mx[c]) mx[c] = p[c]; }
      const score = (mx[0] - mn[0]) * (mx[1] - mn[1]) * (mx[2] - mn[2]);
      if (score > bestScore) { bestScore = score; bi = i; }
    }
    if (bi < 0 || bestScore <= 0) break;
    const box = boxes[bi];
    let mn = [255, 255, 255], mx = [0, 0, 0];
    for (const p of box) for (let c = 0; c < 3; c++) { if (p[c] < mn[c]) mn[c] = p[c]; if (p[c] > mx[c]) mx[c] = p[c]; }
    let ch = 0;
    for (let c = 1; c < 3; c++) if (mx[c] - mn[c] > mx[ch] - mn[ch]) ch = c;
    box.sort((a, b) => a[ch] - b[ch]);
    const mid = box.length >> 1;
    boxes.splice(bi, 1, box.slice(0, mid), box.slice(mid));
  }
  const palette = boxes.filter((b) => b.length).map((b) => {
    let r = 0, g = 0, bl = 0;
    for (const p of b) { r += p[0]; g += p[1]; bl += p[2]; }
    const n = b.length;
    return [Math.round(r / n), Math.round(g / n), Math.round(bl / n)];
  });
  while (palette.length < 2) palette.push([0, 0, 0]);
  return palette;
}

// 像素→调色板下标（5-bit/通道的惰性缓存最近邻查找）
function buildIndexer(palette) {
  const cache = new Int16Array(32768).fill(-1);
  return (r, g, b) => {
    const key = ((r >> 3) << 10) | ((g >> 3) << 5) | (b >> 3);
    let idx = cache[key];
    if (idx < 0) {
      let best = 0, bd = Infinity;
      for (let i = 0; i < palette.length; i++) {
        const p = palette[i];
        const dr = p[0] - r, dg = p[1] - g, db = p[2] - b;
        const d = dr * dr + dg * dg + db * db;
        if (d < bd) { bd = d; best = i; }
      }
      cache[key] = best;
      idx = best;
    }
    return idx;
  };
}

// ---------- LZW（按 omggif 的成熟实现规则） ----------
function lzwEncode(indices, minCodeSize) {
  const clearCode = 1 << minCodeSize;
  const eoiCode = clearCode + 1;
  let nextCode = eoiCode + 1;
  let codeSize = minCodeSize + 1;
  let table = Object.create(null);
  const bytes = [];
  let cur = 0, shift = 0;
  const emit = (code) => {
    cur |= code << shift;
    shift += codeSize;
    while (shift >= 8) { bytes.push(cur & 255); cur >>= 8; shift -= 8; }
  };
  emit(clearCode);
  let prefix = indices[0];
  for (let i = 1; i < indices.length; i++) {
    const k = indices[i];
    const key = prefix * 256 + k;
    const code = table[key];
    if (code !== undefined) {
      prefix = code;
    } else {
      emit(prefix);
      if (nextCode === 4096) {
        emit(clearCode);
        nextCode = eoiCode + 1;
        codeSize = minCodeSize + 1;
        table = Object.create(null);
      } else {
        if (nextCode >= (1 << codeSize) && codeSize < 12) codeSize++;
        table[key] = nextCode++;
      }
      prefix = k;
    }
  }
  emit(prefix);
  emit(eoiCode);
  if (shift > 0) bytes.push(cur & 255);
  return bytes;
}

function u16(buf, v) { buf.push(v & 255, (v >> 8) & 255); }

// ---------- GIF89a 组装 ----------
function encodeGif(pngs, opts) {
  const o = Object.assign({ delayMs: 100, targetWidth: 0, maxColors: 256, loop: 0 }, opts);
  if (pngs.length < 2) throw new Error('GIF 至少需要 2 帧');
  let frames = pngs.map((p) => resizeBox(decodePNG(p), o.targetWidth));
  const w = frames[0].width, h = frames[0].height;
  for (const f of frames) {
    if (f.width !== w || f.height !== h) throw new Error('帧尺寸不一致');
  }
  const palette = medianCut(frames, o.maxColors);
  const gctLen = 1 << Math.ceil(Math.log2(Math.max(2, palette.length)));
  const gctBits = Math.log2(gctLen);
  while (palette.length < gctLen) palette.push([0, 0, 0]);
  const index = buildIndexer(palette);

  const delayCs = Math.max(2, Math.round(o.delayMs / 10));
  const out = [];
  out.push(...Buffer.from('GIF89a', 'ascii'));
  u16(out, w); u16(out, h);
  out.push(0x80 | (gctBits - 1), 0, 0);
  for (const p of palette) out.push(p[0], p[1], p[2]);
  // NETSCAPE2.0 循环扩展：应用扩展头 + 子块（长度 0x03、子块 ID 0x01、循环次数 u16、块终止 0x00）
  out.push(0x21, 0xFF, 0x0B, ...Buffer.from('NETSCAPE2.0', 'ascii'));
  out.push(0x03, 0x01);
  u16(out, o.loop);
  out.push(0x00);

  const minCodeSize = Math.max(2, gctBits);
  for (const f of frames) {
    // 图形控制扩展：不处理透明，延迟 + 不处置模式
    out.push(0x21, 0xF9, 0x04, 0x04);
    u16(out, delayCs); out.push(0x00, 0x00);
    out.push(0x2C);
    u16(out, 0); u16(out, 0); u16(out, w); u16(out, h);
    out.push(0x00);
    out.push(minCodeSize);
    const indices = new Uint8Array(w * h);
    for (let i = 0; i < w * h; i++) {
      indices[i] = index(f.data[i * 4], f.data[i * 4 + 1], f.data[i * 4 + 2]);
    }
    const data = lzwEncode(indices, minCodeSize);
    for (let i = 0; i < data.length; i += 255) {
      const chunk = data.slice(i, i + 255);
      out.push(chunk.length, ...chunk);
    }
    out.push(0x00);
  }
  out.push(0x3B);
  return Buffer.from(out);
}

module.exports = { encodeGif, decodePNG };
