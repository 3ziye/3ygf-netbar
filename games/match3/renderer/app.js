'use strict';

const $ = (id) => document.getElementById(id);

const TILES = [
  { icon: '🍃', name: '叶', cls: 't0' },
  { icon: '🌺', name: '花', cls: 't1' },
  { icon: '💧', name: '水', cls: 't2' },
  { icon: '☀️', name: '光', cls: 't3' },
  { icon: '⭐', name: '星', cls: 't4' },
  { icon: '🔮', name: '晶', cls: 't5' },
];

const el = {
  title: $('gameTitle'),
  levelNum: $('levelNum'),
  movesLeft: $('movesLeft'),
  score: $('score'),
  levelName: $('levelName'),
  best: $('bestText'),
  goals: $('goals'),
  tip: $('tipText'),
  board: $('board'),
  combo: $('comboToast'),
  overlay: $('overlay'),
  overlayIcon: $('overlayIcon'),
  overlayTitle: $('overlayTitle'),
  overlayText: $('overlayText'),
  overlayPrimary: $('overlayPrimary'),
  overlayRetry: $('overlayRetry'),
  status: $('statusText'),
  version: $('versionText'),
  levelGrid: $('levelGrid'),
};

let levels = [];
let state = null;
let selected = null;
let busy = false;
let comboHandle = null;

let unlocked = clamp(Number(localStorage.getItem('match3_unlocked') || 1), 1, 10);
let lastLevel = clamp(Number(localStorage.getItem('match3_level') || 1), 1, 10);
let best = {};
try {
  best = JSON.parse(localStorage.getItem('match3_best') || '{}') || {};
} catch (err) {
  best = {};
}

function clamp(v, min, max) {
  if (!Number.isFinite(v)) return min;
  return Math.max(min, Math.min(max, v));
}

async function fetchJSON(path, opts) {
  const resp = await fetch(path, opts);
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok || data.ok === false) {
    throw new Error(data.error || ('HTTP ' + resp.status));
  }
  return data;
}

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const data = await fetchJSON(path, opts);
  return data.state;
}

function tileOf(v) {
  return TILES[v] || { icon: '❔', name: '?', cls: 't0' };
}

function goalLabel(goal) {
  if (goal.kind === 'score') return { icon: '🎯', text: '分数' };
  const t = tileOf(goal.color);
  return { icon: t.icon, text: '收集' + t.name };
}

function recordWin() {
  const lv = state.level;
  if (!best[lv.id] || state.score > best[lv.id]) {
    best[lv.id] = state.score;
    localStorage.setItem('match3_best', JSON.stringify(best));
  }
  const next = Math.min(levels.length, lv.id + 1);
  if (lv.id >= unlocked && next > unlocked) {
    unlocked = next;
    localStorage.setItem('match3_unlocked', String(unlocked));
  }
}

function renderGoals() {
  const frag = document.createDocumentFragment();
  for (const g of state.goals) {
    const chip = document.createElement('div');
    chip.className = 'goal' + (g.done ? ' done' : '');
    const label = goalLabel(g);
    const icon = document.createElement('span');
    icon.className = 'g-icon';
    icon.textContent = label.icon;
    const text = document.createElement('span');
    text.textContent = label.text + ' ' + g.current + '/' + g.count;
    chip.append(icon, text);
    frag.appendChild(chip);
  }
  el.goals.replaceChildren(frag);
}

function renderBoard() {
  const cols = state.level.cols;
  el.board.style.setProperty('--cols', String(cols));
  const frag = document.createDocumentFragment();
  for (let r = 0; r < state.board.length; r++) {
    for (let c = 0; c < cols; c++) {
      const t = tileOf(state.board[r][c]);
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'tile ' + t.cls;
      if (selected && selected.r === r && selected.c === c) btn.classList.add('selected');
      btn.dataset.r = String(r);
      btn.dataset.c = String(c);
      btn.setAttribute('role', 'gridcell');
      btn.setAttribute('aria-label', t.name + ' 第' + (r + 1) + '行第' + (c + 1) + '列');
      const icon = document.createElement('span');
      icon.className = 'tile-icon';
      icon.textContent = t.icon;
      btn.appendChild(icon);
      frag.appendChild(btn);
    }
  }
  el.board.replaceChildren(frag);
}

function renderLevels() {
  if (!levels.length) return;
  const currentID = state && state.level ? state.level.id : 0;
  const frag = document.createDocumentFragment();
  for (const lv of levels) {
    const locked = lv.id > unlocked;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'level-btn' + (locked ? ' locked' : '') + (lv.id === currentID ? ' active' : '');
    btn.disabled = locked;

    const title = document.createElement('b');
    title.textContent = (locked ? '🔒 ' : '') + '第' + lv.id + '关';
    const name = document.createElement('small');
    name.textContent = lv.name;
    const meta = document.createElement('small');
    meta.textContent = locked ? '未解锁' : (best[lv.id] ? '最高分 ' + best[lv.id] : lv.moves + ' 步');
    btn.append(title, name, meta);
    if (!locked) btn.addEventListener('click', () => startLevel(lv.id));
    frag.appendChild(btn);
  }
  el.levelGrid.replaceChildren(frag);
}

function showCombo(combo) {
  el.combo.textContent = '连击 ×' + combo;
  el.combo.hidden = false;
  el.combo.classList.add('show');
  clearTimeout(comboHandle);
  comboHandle = setTimeout(() => {
    el.combo.classList.remove('show');
    el.combo.hidden = true;
  }, 1200);
}

function render() {
  if (!state) return;
  const lv = state.level;
  el.levelNum.textContent = lv.id + '/' + levels.length;
  el.movesLeft.textContent = String(state.moves_left);
  el.movesLeft.classList.toggle('low', state.status === 'playing' && state.moves_left <= 3);
  el.score.textContent = String(state.score);
  el.levelName.textContent = '第 ' + lv.id + ' 关 · ' + lv.name;
  el.best.textContent = best[lv.id] ? '最高分 ' + best[lv.id] : '';
  el.tip.textContent = lv.tip || '';
  el.version.textContent = state.version ? 'v' + state.version : '';
  renderGoals();
  renderBoard();
  renderLevels();

  if (state.status === 'playing') {
    el.overlay.hidden = true;
    if (selected) {
      el.status.textContent = '已选中 ' + tileOf(state.board[selected.r][selected.c]).name + '，再点相邻元素交换或点其他元素重选';
    } else {
      el.status.textContent = '点击选中一个元素，再点击相邻元素交换（无效交换不扣步数）';
    }
  } else if (state.status === 'won') {
    el.overlay.hidden = false;
    el.overlayIcon.textContent = '🎉';
    el.overlayTitle.textContent = lv.id === levels.length ? '全部通关！' : '过关！';
    el.overlayText.textContent = '得分 ' + state.score + ' · 剩余 ' + state.moves_left + ' 步';
    el.overlayPrimary.textContent = lv.id < levels.length ? '下一关' : '再玩本关';
    el.overlayRetry.hidden = lv.id >= levels.length;
  } else {
    el.overlay.hidden = false;
    el.overlayIcon.textContent = '🍂';
    el.overlayTitle.textContent = '步数用完';
    el.overlayText.textContent = '得分 ' + state.score + '，再试一次吧';
    el.overlayPrimary.textContent = '再试一次';
    el.overlayRetry.hidden = true;
  }
}

async function startLevel(id) {
  if (busy) return;
  busy = true;
  selected = null;
  el.overlay.hidden = true;
  try {
    state = await api('POST', '/api/start', { level: id });
    lastLevel = id;
    localStorage.setItem('match3_level', String(id));
    render();
  } catch (err) {
    el.status.textContent = '启动失败：' + (err && err.message ? err.message : err);
  } finally {
    busy = false;
  }
}

async function trySwap(a, b) {
  if (busy) return;
  busy = true;
  selected = null;
  try {
    state = await api('POST', '/api/swap', { r1: a.r, c1: a.c, r2: b.r, c2: b.c });
    if (state.status === 'won') recordWin();
    render();
    if (state.combo >= 2 && state.status !== 'lost') showCombo(state.combo);
  } catch (err) {
    el.status.textContent = '交换失败：' + (err && err.message ? err.message : err);
    render();
  } finally {
    busy = false;
  }
}

function onPrimary() {
  if (!state) return;
  if (state.status === 'won' && state.level.id < levels.length) startLevel(state.level.id + 1);
  else startLevel(state.level.id);
}

function onRetry() {
  if (state) startLevel(state.level.id);
}

el.board.addEventListener('click', (e) => {
  const btn = e.target.closest('.tile');
  if (!btn || !state || state.status !== 'playing' || busy) return;
  const r = Number(btn.dataset.r);
  const c = Number(btn.dataset.c);
  if (!selected) {
    selected = { r, c };
    render();
    return;
  }
  if (selected.r === r && selected.c === c) {
    selected = null;
    render();
    return;
  }
  const dist = Math.abs(selected.r - r) + Math.abs(selected.c - c);
  if (dist === 1) {
    const from = selected;
    trySwap(from, { r, c });
  } else {
    selected = { r, c };
    render();
  }
});

el.overlayPrimary.addEventListener('click', onPrimary);
el.overlayRetry.addEventListener('click', onRetry);

async function init() {
  try {
    const [ver, lv] = await Promise.all([
      fetchJSON('/api/version'),
      fetchJSON('/api/levels'),
    ]);
    levels = lv.levels || [];
    if (ver.title) {
      el.title.textContent = ver.title;
      document.title = ver.title;
    }
    renderLevels();
    const start = unlocked >= lastLevel ? lastLevel : unlocked;
    await startLevel(start);
  } catch (err) {
    el.status.textContent = '加载失败：' + (err && err.message ? err.message : err);
  }
}

init();
