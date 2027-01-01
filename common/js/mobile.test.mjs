import test from 'node:test';
import assert from 'node:assert/strict';
import {
  parseQrPayload, buildScanUrl, buildAppDeepLink, sceneName,
  MOBILE_ACTIONS, MOBILE_ACTION_META, idcMobileEndpoints,
} from './mobile.mjs';

test('parseQrPayload 解析 H5 /m/scan 与 /qrlogin 链接', () => {
  const p = parseQrPayload('https://idc.example.com/m/scan?scene=seat_login&ticket=nbp_q_abc&store=portal-01');
  assert.equal(p.scheme, 'https');
  assert.equal(p.scene, 'seat_login');
  assert.equal(p.ticket, 'nbp_q_abc');
  assert.equal(p.store, 'portal-01');

  const p2 = parseQrPayload('http://192.168.1.10:22000/qrlogin?scene=staff_login&ticket=t2&store=s1');
  assert.equal(p2.scheme, 'https');
  assert.equal(p2.scene, 'staff_login');
  assert.equal(p2.store, 's1');
});

test('parseQrPayload 解析 netbar:// 深链与裸 query', () => {
  const p = parseQrPayload('netbar://auth?scene=mobile_entry&ticket=t3&store=s2');
  assert.equal(p.scheme, 'netbar');
  assert.equal(p.ticket, 't3');
  assert.equal(p.store, 's2');

  const bare = parseQrPayload('scene=seat_login&ticket=t4&store=s3');
  assert.equal(bare.ticket, 't4');
  assert.equal(bare.store, 's3');
  assert.equal(bare.scheme, '');
});

test('parseQrPayload 兼容 store_id 与 URL 编码/空值', () => {
  const p = parseQrPayload('https://x/m/scan?ticket=a%2Fb&store_id=s4');
  assert.equal(p.ticket, 'a/b');
  assert.equal(p.store, 's4');
  assert.deepEqual(parseQrPayload(''), { scene: '', ticket: '', store: '', href: '', scheme: '' });
  assert.deepEqual(parseQrPayload('not-a-url'), { scene: '', ticket: '', store: '', href: '', scheme: '' });
});

test('buildScanUrl / buildAppDeepLink 生成可解析的 URL', () => {
  const payload = { scene: 'seat_login', ticket: 'nbp_q_x', store: 'portal-01' };
  const url = buildScanUrl('https://idc.example.com/', payload);
  assert.equal(url, 'https://idc.example.com/m/scan?scene=seat_login&ticket=nbp_q_x&store=portal-01');
  const back = parseQrPayload(url);
  assert.equal(back.scene, 'seat_login');
  assert.equal(back.store, 'portal-01');

  const deep = buildAppDeepLink(payload);
  assert.equal(deep, 'netbar://auth?scene=seat_login&ticket=nbp_q_x&store=portal-01');
  assert.equal(parseQrPayload(deep).scheme, 'netbar');
});

test('sceneName 与动作清单保持一致', () => {
  assert.equal(sceneName('seat_login'), '扫码上机');
  assert.equal(sceneName('unknown'), '扫码确认');
  for (const a of MOBILE_ACTIONS.control) {
    assert.ok(MOBILE_ACTION_META[a], `缺少控制动作文案: ${a}`);
    assert.equal(MOBILE_ACTION_META[a].needMachine, true);
  }
});

test('idcMobileEndpoints 与 IDC 路由一致', () => {
  const e = idcMobileEndpoints();
  assert.equal(e.qrRedeem, '/api/mobile/qr/redeem');
  assert.equal(e.storeAction('portal-01', 'member.balance'), '/api/mobile/store/portal-01/member.balance');
  assert.equal(e.me, '/api/mobile/me');
});
