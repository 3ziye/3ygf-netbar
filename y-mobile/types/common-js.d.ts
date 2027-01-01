declare module '@common/mobile.mjs' {
  export const QR_SCENES: Record<string, string>
  export const MOBILE_ACTIONS: { member: string[]; read: string[]; control: string[] }
  export const MOBILE_ACTION_META: Record<string, { label: string; confirm: string; needMachine: boolean; needMessage?: boolean }>
  export function parseQrPayload(raw: string): { scene: string; ticket: string; store: string; href?: string; scheme?: string } | null
  export function buildScanUrl(base: string, payload: { scene: string; ticket: string; store: string }): string
  export function buildAppDeepLink(payload: { scene: string; ticket: string; store: string }): string
  export function sceneName(scene: string): string
  export function idcMobileEndpoints(idcBase: string): {
    servers: string
    storeAction: (server: string, action: string) => string
  }
}
