'use strict';

const $ = (id) => document.getElementById(id);

const el = {
  board: $('board'),
  mineCount: $('mineCount'),
  timer: $('timer'),
  status: $('statusText'),
  version: $('versionText'),
  title: $('gameTitle'),
  newBtn: $('newBtn'),
  overlay: $('overlay'),
  overlayIcon: $('overlayIcon'),
  overlayText: $('overlayText'),
  overlayBtn: $('overlayBtn'),
};

let state = null;
let timerHandle = null;
let startedAt = 0;
let frozenElapsed = 0;

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const resp = await fetch(path, opts);
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok || !data.ok) {
    throw new Error(data.error || ('HTTP ' + resp.status));
  }
  return data.state;
}

function fmtTime(sec) {
  const m = String(Math.floor(sec / 60)).padStart(2, '0');
  const s = String(sec % 60).padStart(2, '0');
  return m + ':' + s;
}

function startTimer() {
  if (timerHandle) return;
  startedAt = Date.now();
  timerHandle = setInterval(() => {
    const elapsed = Math.floor((Date.now() - startedAt) / 1000);
    el.timer.textContent = fmtTime(elapsed);
  }, 250);
}

function stopTimer() {
  if (!timerHandle) return;
  clearInterval(timerHandle);
  timerHandle = null;
  frozenElapsed = Math.floor((Date.now() - startedAt) / 1000);
}

function resetTimer() {
  stopTimer();
  frozenElapsed = 0;
  el.timer.textContent = '00:00';
}

function cellSizeFor(cols, rows) {
  const wrap = el.board.parentElement.getBoundingClientRect();
  const availW = Math.max(220, wrap.width - 56);
  const availH = Math.max(220, wrap.height - 76);
  const byW = Math.floor((availW - (cols - 1) * 4) / cols);
  const byH = Math.floor((availH - (rows - 1) * 4) / rows);
  return Math.max(20, Math.min(44, Math.min(byW, byH)));
}

function render() {
  if (!state) return;
  el.mineCount.textContent = String(state.remaining);
  el.status.textContent = state.status === 'won'
    ? '全部安全格已翻开，胜利！'
    : state.status === 'lost'
      ? '踩到地雷了，再来一局吧'
      : (state.started ? '继续排雷中…' : '点击任意格子开始');

  const size = cellSizeFor(state.cols, state.rows);
  el.board.style.setProperty('--cols', String(state.cols));
  el.board.style.setProperty('--cell-size', size + 'px');

  const frag = document.createDocumentFragment();
  for (let r = 0; r < state.rows; r++) {
    for (let c = 0; c < state.cols; c++) {
      const cell = state.board[r][c];
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'cell';
      btn.dataset.row = String(r);
      btn.dataset.col = String(c);
      btn.setAttribute('role', 'gridcell');
      if (cell.revealed) {
        btn.classList.add('revealed');
        if (cell.mine) {
          btn.classList.add('mine');
          btn.textContent = '💣';
        } else if (cell.adjacent > 0) {
          btn.classList.add('n' + cell.adjacent);
          btn.textContent = String(cell.adjacent);
        }
      } else if (cell.flagged) {
        btn.classList.add('flagged');
        btn.textContent = '🚩';
        if (state.status === 'lost' && !cell.mine) {
          btn.classList.add('wrong');
        }
      }
      frag.appendChild(btn);
    }
  }
  el.board.replaceChildren(frag);

  el.overlay.hidden = state.status === 'playing';
  if (state.status === 'won') {
    el.overlayIcon.textContent = '🎉';
    el.overlayText.textContent = '恭喜通关！用时 ' + fmtTime(frozenElapsed || 0);
  } else if (state.status === 'lost') {
    el.overlayIcon.textContent = '💥';
    el.overlayText.textContent = '踩雷了！';
  }
}

async function reveal(r, c) {
  if (!state || state.status !== 'playing') return;
  try {
    const hadStarted = state.started;
    state = await api('POST', '/api/reveal', { row: r, col: c });
    if (!hadStarted && state.started) startTimer();
    if (state.status !== 'playing') stopTimer();
    render();
  } catch (err) {
    el.status.textContent = '操作失败：' + err.message;
  }
}

async function flag(r, c) {
  if (!state || state.status !== 'playing') return;
  try {
    state = await api('POST', '/api/flag', { row: r, col: c });
    render();
  } catch (err) {
    el.status.textContent = '操作失败：' + err.message;
  }
}

async function newGame(opts) {
  try {
    state = await api('POST', '/api/new', opts || {});
    resetTimer();
    render();
  } catch (err) {
    el.status.textContent = '新游戏失败：' + err.message;
  }
}

el.board.addEventListener('click', (ev) => {
  const btn = ev.target.closest('.cell');
  if (!btn) return;
  reveal(Number(btn.dataset.row), Number(btn.dataset.col));
});

el.board.addEventListener('contextmenu', (ev) => {
  const btn = ev.target.closest('.cell');
  if (!btn) return;
  ev.preventDefault();
  flag(Number(btn.dataset.row), Number(btn.dataset.col));
});

el.newBtn.addEventListener('click', () => newGame({}));
el.overlayBtn.addEventListener('click', () => newGame({}));

document.querySelectorAll('.preset').forEach((btn) => {
  btn.addEventListener('click', () => {
    document.querySelectorAll('.preset').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
    newGame({
      rows: Number(btn.dataset.rows),
      cols: Number(btn.dataset.cols),
      mines: Number(btn.dataset.mines),
    });
  });
});

window.addEventListener('resize', () => render());

async function init() {
  try {
    const meta = await fetch('/api/version').then((r) => r.json());
    if (meta.title) {
      el.title.textContent = meta.title;
      document.title = meta.title;
    }
    if (meta.version) el.version.textContent = 'v' + meta.version;
    state = await api('GET', '/api/state');
    render();
  } catch (err) {
    el.status.textContent = '加载失败：' + err.message;
  }
}

init();
