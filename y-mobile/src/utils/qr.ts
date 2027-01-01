// 共享逻辑在仓库根 common/js/mobile.mjs（类型声明见 types/common-js.d.ts，webpack alias @common）
import {
  parseQrPayload as parseShared,
  buildScanUrl as buildScanShared,
  buildAppDeepLink as buildDeepShared,
  sceneName as sceneNameShared,
  QR_SCENES,
  MOBILE_ACTIONS,
  MOBILE_ACTION_META,
} from '@common/mobile.mjs'

export interface QrPayload {
  scene: string
  ticket: string
  store: string
  href?: string
  scheme?: string
}

export const parseQrPayload = parseShared as (raw: string) => QrPayload
export const buildScanUrl = buildScanShared as (base: string, payload: QrPayload) => string
export const buildAppDeepLink = buildDeepShared as (payload: QrPayload) => string
export const sceneName = sceneNameShared as (scene: string) => string
export const SCENE_NAMES: Record<string, string> = QR_SCENES as Record<string, string>
export const ACTIONS = MOBILE_ACTIONS as { member: string[]; read: string[]; control: string[] }
export const ACTION_META = MOBILE_ACTION_META as Record<
  string,
  { label: string; confirm: string; needMachine: boolean; needMessage?: boolean }
>
