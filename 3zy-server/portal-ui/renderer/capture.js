async function captureTopologyCanvas() {
  const target = document.querySelector('.topo-wrap');
  const source = target && target.querySelector('svg');
  if (!target || !source) throw new Error('连接拓扑尚未渲染');

  const rect = target.getBoundingClientRect();
  const scale = Math.max(1, window.devicePixelRatio || 1);
  const styles = await fetch('/styles.css').then((response) => {
    if (!response.ok) throw new Error('读取看板样式失败');
    return response.text();
  });
  const svgNS = 'http://www.w3.org/2000/svg';
  const htmlNS = 'http://www.w3.org/1999/xhtml';
  const root = document.createElementNS(svgNS, 'svg');
  root.setAttribute('xmlns', svgNS);
  root.setAttribute('width', String(rect.width));
  root.setAttribute('height', String(rect.height));
  const theme = document.documentElement.getAttribute('data-theme');
  if (theme) root.setAttribute('data-theme', theme);

  const foreign = document.createElementNS(svgNS, 'foreignObject');
  foreign.setAttribute('width', '100%');
  foreign.setAttribute('height', '100%');
  const wrapper = document.createElementNS(htmlNS, 'div');
  wrapper.setAttribute('class', 'topo-wrap');
  wrapper.setAttribute('xmlns', htmlNS);
  wrapper.setAttribute('style', [
    'width:' + rect.width + 'px',
    'height:' + rect.height + 'px',
    'overflow:hidden',
    'background-color:' + getComputedStyle(target).backgroundColor,
    'background-image:' + getComputedStyle(target).backgroundImage,
    'background-size:' + getComputedStyle(target).backgroundSize,
  ].join(';'));
  const style = document.createElementNS(htmlNS, 'style');
  style.textContent = styles;
  wrapper.appendChild(style);

  const clone = source.cloneNode(true);
  clone.setAttribute('width', String(rect.width));
  clone.setAttribute('height', String(rect.height));
  wrapper.appendChild(clone);
  foreign.appendChild(wrapper);
  root.appendChild(foreign);

  const image = new Image();
  const blob = new Blob([new XMLSerializer().serializeToString(root)], { type: 'image/svg+xml;charset=utf-8' });
  const objectURL = URL.createObjectURL(blob);
  try {
    await new Promise((resolve, reject) => {
      image.onload = resolve;
      image.onerror = () => reject(new Error('渲染连接拓扑截图失败'));
      image.src = objectURL;
    });
    const canvas = document.createElement('canvas');
    canvas.width = Math.max(1, Math.round(rect.width * scale));
    canvas.height = Math.max(1, Math.round(rect.height * scale));
    const context = canvas.getContext('2d');
    context.scale(scale, scale);
    context.drawImage(image, 0, 0, rect.width, rect.height);
    return { canvas, image: context.getImageData(0, 0, canvas.width, canvas.height) };
  } finally {
    URL.revokeObjectURL(objectURL);
  }
}

async function postTopologyCapture(id, blob) {
  const response = await fetch('/_bridge/capture-result?id=' + encodeURIComponent(id), {
    method: 'POST',
    body: blob,
  });
  if (!response.ok) throw new Error('保存拓扑数据失败：HTTP ' + response.status);
}

window.__captureTopology = async (kind, id, options) => {
  try {
    const opts = options || {};
    let output;
    if (kind === 'png') {
      const { canvas } = await captureTopologyCanvas();
      output = await new Promise((resolve, reject) => {
        canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error('生成 PNG 失败')), 'image/png');
      });
    } else if (kind === 'gif') {
      const timeoutAt = Date.now() + 90000;
      while (!document.querySelector('.topo-wrap svg .topo-node.center')) {
        if (Date.now() > timeoutAt) throw new Error('等待拓扑渲染超时');
        await new Promise((resolve) => setTimeout(resolve, 500));
      }
      const frameCount = Math.max(8, Number(opts.frames) || 36);
      const interval = Math.max(40, Number(opts.interval) || 70);
      const loop = ((frameCount * interval) / 1000).toFixed(4);
      const frames = [];
      for (let i = 0; i < frameCount; i++) {
        const phase = ((i * interval) / 1000).toFixed(4);
        if (window.__gifPhase) window.__gifPhase.remove();
        const phaseStyle = document.createElement('style');
        phaseStyle.textContent = '.topo-wrap, .topo-wrap * { animation-duration: ' + loop + 's !important; animation-delay: -' + phase + 's !important; animation-play-state: paused !important; }';
        document.head.appendChild(phaseStyle);
        window.__gifPhase = phaseStyle;
        await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        frames.push((await captureTopologyCanvas()).image);
      }
      if (window.__gifPhase) {
        window.__gifPhase.remove();
        window.__gifPhase = null;
      }
      const bytes = window.NetbarGifEncoder.encodeGifFrames(frames, {
        delayMs: interval,
        targetWidth: Number(opts.width) || 800,
        maxColors: Number(opts.colors) || 256,
      });
      output = new Blob([bytes], { type: 'image/gif' });
    } else {
      throw new Error('不支持的拓扑导出格式');
    }
    await postTopologyCapture(id, output);
  } catch (error) {
    if (window.__gifPhase) {
      window.__gifPhase.remove();
      window.__gifPhase = null;
    }
    await fetch('/_bridge/capture-result?id=' + encodeURIComponent(id) + '&error=' + encodeURIComponent(error.message), { method: 'POST' });
  }
};
