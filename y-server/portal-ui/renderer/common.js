// 三叶芽前端公共库：格式化、状态展示与多语言。
// 同时支持 Wails renderer 的经典 <script> 与 IDC React 的 ESM 包装（index.mjs）。
(function (root) {
  'use strict';

  var zhCN = {
    'status.up': '在线',
    'status.down': '离线',
    'status.online': '在线',
    'status.offline': '离线',
    'status.active': '计费中',
    'status.locked': '已锁定',
    'status.pending': '待更新',
    'status.syncing': '同步中',
    'status.done': '已完成',
    'status.failed': '失败',
  };

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  // opts: 'time' | 'datetime' | { mode: 'time'|'datetime', empty: '-' }
  function fmtTime(s, opts) {
    var mode = typeof opts === 'string' ? opts : (opts && opts.mode) || 'datetime';
    var empty = (opts && opts.empty) || (mode === 'time' ? '-' : '—');
    if (!s) return empty;
    var d = new Date(s);
    if (isNaN(d.getTime())) return s;
    return mode === 'time'
      ? d.toLocaleTimeString('zh-CN', { hour12: false })
      : d.toLocaleString('zh-CN');
  }

  // 空值/0 返回 empty（默认 '0 B'，IDC 展示可传 '—'）。
  function fmtBytes(n, empty) {
    var v = Number(n || 0);
    if (!v) return empty == null ? '0 B' : empty;
    if (v >= 1 << 30) return (v / (1 << 30)).toFixed(1) + ' GB';
    if (v >= 1 << 20) return (v / (1 << 20)).toFixed(1) + ' MB';
    if (v >= 1 << 10) return (v / (1 << 10)).toFixed(1) + ' KB';
    return v + ' B';
  }

  function fmtDuration(seconds) {
    var n = Math.max(0, Math.floor(Number(seconds) || 0));
    return [Math.floor(n / 3600), Math.floor((n % 3600) / 60), n % 60]
      .map(function (v) { return String(v).padStart(2, '0'); })
      .join(':');
  }

  function fmtMoney(amount, symbol) {
    return (symbol == null ? '¥' : symbol) + Number(amount || 0).toFixed(2);
  }

  // dict: { key: '标签' } 或 { key: ['标签', '#颜色'] }；返回 { label, color }。
  function statusInfo(status, dict) {
    var entry = dict && dict[status];
    if (Array.isArray(entry)) return { label: entry[0], color: entry[1] || '' };
    return { label: entry || status || '', color: '' };
  }

  function statusText(status, dict, fallback) {
    var has = dict && Object.prototype.hasOwnProperty.call(dict, status);
    if (!has) return fallback == null ? (status || '') : fallback;
    var info = statusInfo(status, dict);
    return info.label || (fallback == null ? (status || '') : fallback);
  }

  // t(key, params) 使用内置中文词条；createI18n(localeMap, fallbackLocale) 构建多语言实例。
  function interpolate(text, params) {
    if (!params) return text;
    return String(text).replace(/\{(\w+)\}/g, function (_, k) {
      return params[k] == null ? '' : String(params[k]);
    });
  }

  function t(key, params) {
    return interpolate(zhCN[key] == null ? key : zhCN[key], params);
  }

  function createI18n(localeMap, fallbackLocale) {
    var fallback = fallbackLocale || 'zh-CN';
    return {
      locale: fallback,
      setLocale: function (locale) {
        if (localeMap && localeMap[locale]) this.locale = locale;
        return this.locale;
      },
      t: function (key, params) {
        var pack = localeMap && localeMap[this.locale];
        var value = pack && pack[key] != null ? pack[key] : (localeMap && localeMap[fallback] && localeMap[fallback][key]);
        if (value == null) value = zhCN[key] != null ? zhCN[key] : key;
        return interpolate(value, params);
      },
    };
  }

  var api = {
    zhCN: zhCN,
    esc: esc,
    fmtTime: fmtTime,
    fmtBytes: fmtBytes,
    fmtSize: fmtBytes,
    fmtDuration: fmtDuration,
    fmtMoney: fmtMoney,
    statusInfo: statusInfo,
    statusText: statusText,
    t: t,
    createI18n: createI18n,
  };

  root.NetbarCommon = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})(globalThis);
