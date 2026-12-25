(() => {
  'use strict';

  function resizeBox(image, targetWidth) {
    const { width, height, data } = image;
    if (!targetWidth || targetWidth >= width) return image;
    const nextWidth = targetWidth;
    const nextHeight = Math.max(1, Math.round(height * targetWidth / width));
    const output = new Uint8ClampedArray(nextWidth * nextHeight * 4);
    const scaleX = width / nextWidth;
    const scaleY = height / nextHeight;
    for (let y = 0; y < nextHeight; y++) {
      const y0 = Math.floor(y * scaleY);
      const y1 = Math.max(y0 + 1, Math.floor((y + 1) * scaleY));
      for (let x = 0; x < nextWidth; x++) {
        const x0 = Math.floor(x * scaleX);
        const x1 = Math.max(x0 + 1, Math.floor((x + 1) * scaleX));
        let red = 0, green = 0, blue = 0, count = 0;
        for (let yy = y0; yy < y1; yy++) {
          for (let xx = x0; xx < x1; xx++) {
            const source = (yy * width + xx) * 4;
            red += data[source];
            green += data[source + 1];
            blue += data[source + 2];
            count++;
          }
        }
        const target = (y * nextWidth + x) * 4;
        output[target] = red / count;
        output[target + 1] = green / count;
        output[target + 2] = blue / count;
        output[target + 3] = 255;
      }
    }
    return { width: nextWidth, height: nextHeight, data: output };
  }

  function medianCut(frames, maxColors) {
    const samples = [];
    const total = frames.reduce((sum, frame) => sum + frame.width * frame.height, 0);
    const step = Math.max(1, Math.floor(total / 60000));
    let seen = 0;
    for (const frame of frames) {
      for (let i = 0; i < frame.width * frame.height; i++) {
        if ((seen++ + i) % step !== 0) continue;
        const offset = i * 4;
        samples.push([frame.data[offset], frame.data[offset + 1], frame.data[offset + 2]]);
      }
    }
    let boxes = [samples];
    while (boxes.length < maxColors) {
      let index = -1, bestScore = -1;
      for (let i = 0; i < boxes.length; i++) {
        const box = boxes[i];
        if (box.length < 2) continue;
        const min = [255, 255, 255], max = [0, 0, 0];
        for (const pixel of box) {
          for (let channel = 0; channel < 3; channel++) {
            min[channel] = Math.min(min[channel], pixel[channel]);
            max[channel] = Math.max(max[channel], pixel[channel]);
          }
        }
        const score = (max[0] - min[0]) * (max[1] - min[1]) * (max[2] - min[2]);
        if (score > bestScore) { bestScore = score; index = i; }
      }
      if (index < 0 || bestScore <= 0) break;
      const box = boxes[index];
      const min = [255, 255, 255], max = [0, 0, 0];
      for (const pixel of box) {
        for (let channel = 0; channel < 3; channel++) {
          min[channel] = Math.min(min[channel], pixel[channel]);
          max[channel] = Math.max(max[channel], pixel[channel]);
        }
      }
      let channel = 0;
      for (let i = 1; i < 3; i++) if (max[i] - min[i] > max[channel] - min[channel]) channel = i;
      box.sort((a, b) => a[channel] - b[channel]);
      const middle = box.length >> 1;
      boxes.splice(index, 1, box.slice(0, middle), box.slice(middle));
    }
    const palette = boxes.filter((box) => box.length).map((box) => {
      let red = 0, green = 0, blue = 0;
      for (const pixel of box) { red += pixel[0]; green += pixel[1]; blue += pixel[2]; }
      return [Math.round(red / box.length), Math.round(green / box.length), Math.round(blue / box.length)];
    });
    while (palette.length < 2) palette.push([0, 0, 0]);
    return palette;
  }

  function buildIndexer(palette) {
    const cache = new Int16Array(32768).fill(-1);
    return (red, green, blue) => {
      const key = ((red >> 3) << 10) | ((green >> 3) << 5) | (blue >> 3);
      let index = cache[key];
      if (index < 0) {
        let best = 0, bestDistance = Infinity;
        for (let i = 0; i < palette.length; i++) {
          const pixel = palette[i];
          const dr = pixel[0] - red, dg = pixel[1] - green, db = pixel[2] - blue;
          const distance = dr * dr + dg * dg + db * db;
          if (distance < bestDistance) { bestDistance = distance; best = i; }
        }
        cache[key] = best;
        index = best;
      }
      return index;
    };
  }

  function lzwEncode(indices, minCodeSize) {
    const clearCode = 1 << minCodeSize;
    const endCode = clearCode + 1;
    let nextCode = endCode + 1;
    let codeSize = minCodeSize + 1;
    let table = Object.create(null);
    const bytes = [];
    let current = 0, shift = 0;
    const emit = (code) => {
      current |= code << shift;
      shift += codeSize;
      while (shift >= 8) { bytes.push(current & 255); current >>= 8; shift -= 8; }
    };
    emit(clearCode);
    let prefix = indices[0];
    for (let i = 1; i < indices.length; i++) {
      const value = indices[i];
      const key = prefix * 256 + value;
      const code = table[key];
      if (code !== undefined) {
        prefix = code;
      } else {
        emit(prefix);
        if (nextCode === 4096) {
          emit(clearCode);
          nextCode = endCode + 1;
          codeSize = minCodeSize + 1;
          table = Object.create(null);
        } else {
          if (nextCode >= (1 << codeSize) && codeSize < 12) codeSize++;
          table[key] = nextCode++;
        }
        prefix = value;
      }
    }
    emit(prefix);
    emit(endCode);
    if (shift > 0) bytes.push(current & 255);
    return bytes;
  }

  function pushU16(output, value) {
    output.push(value & 255, (value >> 8) & 255);
  }

  function encodeGifFrames(images, options) {
    const opts = Object.assign({ delayMs: 100, targetWidth: 0, maxColors: 256, loop: 0 }, options);
    if (!Array.isArray(images) || images.length < 2) throw new Error('GIF 至少需要 2 帧');
    opts.maxColors = Math.max(2, Math.min(256, Math.floor(opts.maxColors)));
    const frames = images.map((image) => resizeBox({
      width: image.width,
      height: image.height,
      data: image.data,
    }, opts.targetWidth));
    const width = frames[0].width, height = frames[0].height;
    if (frames.some((frame) => frame.width !== width || frame.height !== height)) throw new Error('帧尺寸不一致');

    const palette = medianCut(frames, opts.maxColors);
    const tableSize = 1 << Math.ceil(Math.log2(Math.max(2, palette.length)));
    const tableBits = Math.log2(tableSize);
    while (palette.length < tableSize) palette.push([0, 0, 0]);
    const indexColor = buildIndexer(palette);
    const output = [71, 73, 70, 56, 57, 97];
    pushU16(output, width);
    pushU16(output, height);
    output.push(0x80 | (tableBits - 1), 0, 0);
    for (const color of palette) output.push(color[0], color[1], color[2]);
    output.push(0x21, 0xff, 0x0b, 78, 69, 84, 83, 67, 65, 80, 69, 50, 46, 48, 0x03, 0x01);
    pushU16(output, opts.loop);
    output.push(0);

    const minCodeSize = Math.max(2, tableBits);
    const delay = Math.max(2, Math.round(opts.delayMs / 10));
    for (const frame of frames) {
      output.push(0x21, 0xf9, 0x04, 0x04);
      pushU16(output, delay);
      output.push(0, 0, 0x2c);
      pushU16(output, 0); pushU16(output, 0); pushU16(output, width); pushU16(output, height);
      output.push(0, minCodeSize);
      const indices = new Uint8Array(width * height);
      for (let i = 0; i < width * height; i++) {
        const pixel = i * 4;
        indices[i] = indexColor(frame.data[pixel], frame.data[pixel + 1], frame.data[pixel + 2]);
      }
      const compressed = lzwEncode(indices, minCodeSize);
      for (let i = 0; i < compressed.length; i += 255) {
        const chunk = compressed.slice(i, i + 255);
        output.push(chunk.length, ...chunk);
      }
      output.push(0);
    }
    output.push(0x3b);
    return Uint8Array.from(output);
  }

  window.NetbarGifEncoder = { encodeGifFrames };
})();
