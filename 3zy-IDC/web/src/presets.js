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

export const DEFAULT_OEM = {
  app_name: 'NetBar', icon_file: '', default_lang: 'zh-CN', default_skin: 'neon',
  splash_text: '欢迎光临', support_email: '',
}

export const DEFAULT_MARKETING = {
  ads: [
    { id: 'ad-1', title: '开业活动', text: '新会员充值 100 送 20，限时一周', target: '', image: '', position: 'footer', enabled: true, start_at: '', end_at: '', sort_order: 1 },
  ],
}

// Left sidebar, grouped by what the operator is doing. Each component implements its own module.
export const MODULES = [
  { id: 'dashboard', label: '总览', icon: 'home', group: '', desc: '各区域配置概览与运行状态' },

  { id: 'games', label: '游戏资源', icon: 'game', group: '资源中心', desc: '游戏与软件增删改查' },
  { id: 'menu', label: '菜单列表', icon: 'list', group: '资源中心', desc: '一级菜单/游戏列表/详情/启动参数' },
  { id: 'patch', label: '补丁管理', icon: 'patch', group: '资源中心', desc: 'zip 补丁上传、预约生效时间、下发配置' },
  { id: 'marketing', label: '网吧营销', icon: 'megaphone', group: '资源中心', desc: '广告位投放与轮播' },
  { id: 'oem', label: 'OEM配置', icon: 'badge', group: '资源中心', desc: '软件名/图标/默认语言皮肤' },

  { id: 'servers', label: '网吧服务端', icon: 'server', group: '门店与分发', desc: '服务端编号/版本/在线状态/客户机列表' },
  { id: 'updates', label: '游戏分发', icon: 'sync', group: '门店与分发', desc: '服务端游戏资源更新情况/分块断点续传/P2P' },

  { id: 'license', label: '授权管理', icon: 'key', group: '运营与授权', desc: '门店授权：能否开业/机位数/功能模块/有效期与宽限' },
  { id: 'reports', label: '运营报表', icon: 'report', group: '运营与授权', desc: '跨门店流水/上座率/会员汇总与 CSV 导出' },
  { id: 'ops', label: '远程运维', icon: 'heart', group: '运营与授权', desc: '门店服务端健康心跳/组件状态/告警中心' },

  { id: 'system', label: '系统与工具', icon: 'gear', group: '系统', desc: '语言包/清单/服务状态/配置资源编号' },
]

export const CATEGORIES = ['网吧游戏', '常用软件', '影视', '办公', '影音', '工具', '其他']
