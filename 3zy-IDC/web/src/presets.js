// Presets: kept in sync with the client's default layout in internal/ui/layout.go.
// The frontend shows these defaults until a config is delivered; only saving writes to IDC.

export const DEFAULT_LAYOUT = {
  header: {
    logo: '游戏菜单', welcome: '欢迎来到云海！请', login: '登录', register: '注册',
    user_label: '欢迎回来',
  },
  sidebar: [
    { label: '热门游戏', category: '网吧游戏', icon: 'fire' },
    { label: '游戏排行', category: '网吧游戏', icon: 'game' },
    { label: '网络游戏', category: '网吧游戏', icon: 'globe' },
    { label: '网页游戏', category: '网吧游戏', icon: 'globe' },
    { label: '实用软件', category: '常用软件', icon: 'tool' },
    { label: '办公软件', category: '办公', icon: 'tool' },
    { label: '影音娱乐', category: '影音', icon: 'game' },
  ],
  search: { placeholder: '搜索游戏 / 软件', button: '搜 索', keywords: ['英雄联盟', '穿越火线', '微信'] },
  categories: [
    { label: '精选新游', category: '网吧游戏' },
    { label: '热门网游', category: '网吧游戏' },
    { label: '常用软件', category: '常用软件' },
    { label: '办公工具', category: '办公' },
  ],
  sorts: ['精品', '热门', '最新', '好评'],
  footer: { enabled: true, text: '4399巨制，经典传奇页游《七杀》', target: 'https://www.4399.com' },
  ads: [],
}

// Left sidebar, grouped by what the operator is doing. Each component implements its own module.
export const MODULES = [
  { id: 'dashboard', label: '总览', icon: 'home', group: '', desc: '各区域配置概览与运行状态' },

  // v0.2.0 五大一级模块：资源中心、客户机、收银、无盘、营销
  { id: 'resource-center', label: '资源中心', icon: 'game', group: '', desc: '游戏菜单与游戏资源上传同步' },
  { id: 'clients', label: '客户机', icon: 'list', group: '', desc: '客户机列表、在线状态与心跳汇总' },
  { id: 'cashier', label: '收银', icon: 'report', group: '', desc: '门店收银汇总（y-server-cashier 日报）' },
  { id: 'diskless', label: '无盘', icon: 'server', group: '', desc: '无盘系统汇总（y-server-diskless 与分发进度）' },
  { id: 'marketing', label: '营销', icon: 'patch', group: '', desc: '补丁与网吧客户端广告位投放汇总（y-server-plugin）' },

  { id: 'games', label: '游戏与菜单', icon: 'game', group: '资源中心 · 明细', desc: '客户端左侧菜单设计 + 游戏资源配置（所见即所得）' },
  { id: 'special', label: '特殊资源', icon: 'patch', group: '资源中心 · 明细', desc: '更新包（客户端/服务端/收银端）、客户机补丁、网吧营销配置，每项资源都有唯一 ID' },

  { id: 'servers', label: '网吧服务端', icon: 'server', group: '门店与分发', desc: '服务端编号/版本/在线状态/客户机列表' },
  { id: 'updates', label: '游戏分发', icon: 'sync', group: '门店与分发', desc: '服务端游戏资源更新情况/分块断点续传/P2P' },

  { id: 'license', label: '授权管理', icon: 'key', group: '运营与授权', desc: '门店授权：能否开业/机位数/功能模块/有效期与宽限' },
  { id: 'reports', label: '运营报表', icon: 'report', group: '运营与授权', desc: '跨门店流水/上座率/会员汇总与 CSV 导出' },
  { id: 'ops', label: '远程运维', icon: 'heart', group: '运营与授权', desc: '门店服务端健康心跳/组件状态/告警中心' },

  { id: 'system', label: '系统与工具', icon: 'gear', group: '系统', desc: '语言包/清单/服务状态/配置资源编号' },
]

export const CATEGORIES = ['网吧游戏', '常用软件', '影视', '办公', '影音', '工具', '其他']
