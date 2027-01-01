// IDC React 等 ESM 前端入口：复用唯一的经典脚本实现，不复制逻辑。
import './format.js';

export const {
  zhCN, esc, fmtTime, fmtBytes, fmtSize, fmtDuration,
  fmtMoney, statusInfo, statusText, t, createI18n,
} = globalThis.NetbarCommon;

export { API_VERSION, createApiClient } from './api-client.mjs';
export * from './mobile.mjs';
