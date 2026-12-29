import test from 'node:test';
import assert from 'node:assert/strict';
import * as common from './index.mjs';

test('esc 转义 HTML 特殊字符', () => {
  assert.equal(common.esc('<a href="x">&\'传</a>'), '&lt;a href=&quot;x&quot;&gt;&amp;&#39;传&lt;/a&gt;');
  assert.equal(common.esc(null), '');
});

test('fmtTime 支持时间/日期与空值占位', () => {
  const s = '2026-12-29T10:05:00Z';
  assert.match(common.fmtTime(s, 'time'), /^\d{2}:\d{2}:\d{2}$/);
  assert.match(common.fmtTime(s), /2026\/12\/29/);
  assert.equal(common.fmtTime(''), '—');
  assert.equal(common.fmtTime('', { mode: 'time', empty: '-' }), '-');
  assert.equal(common.fmtTime('not-a-date'), 'not-a-date');
});

test('fmtBytes / fmtSize 格式化字节数', () => {
  assert.equal(common.fmtBytes(0), '0 B');
  assert.equal(common.fmtBytes(null, '—'), '—');
  assert.equal(common.fmtBytes(512), '512 B');
  assert.equal(common.fmtBytes(2048), '2.0 KB');
  assert.equal(common.fmtBytes(3 * 1024 * 1024), '3.0 MB');
  assert.equal(common.fmtSize(2 * 1024 ** 3), '2.0 GB');
});

test('fmtDuration / fmtMoney 展示时长与金额', () => {
  assert.equal(common.fmtDuration(3661), '01:01:01');
  assert.equal(common.fmtDuration(-5), '00:00:00');
  assert.equal(common.fmtMoney(12.5), '¥12.50');
  assert.equal(common.fmtMoney(8, '$'), '$8.00');
});

test('statusText / statusInfo 支持字符串与带色元组', () => {
  assert.equal(common.statusText('online', { online: '在线' }), '在线');
  assert.equal(common.statusText('unknown', { online: '在线' }), 'unknown');
  assert.equal(common.statusText('missing', {}, '未知'), '未知');
  assert.deepEqual(common.statusInfo('done', { done: ['已完成', '#22c55e'] }), { label: '已完成', color: '#22c55e' });
});

test('t / createI18n 支持词条与占位符插值', () => {
  assert.equal(common.t('status.online'), '在线');
  const i18n = common.createI18n({
    'zh-CN': { 'greet': '你好，{name}' },
    'en-US': { 'greet': 'Hello, {name}', 'status.online': 'Online' },
  });
  assert.equal(i18n.t('greet', { name: '三叶芽' }), '你好，三叶芽');
  assert.equal(i18n.setLocale('en-US'), 'en-US');
  assert.equal(i18n.t('greet', { name: 'Sanye' }), 'Hello, Sanye');
  assert.equal(i18n.t('status.online'), 'Online');
});
