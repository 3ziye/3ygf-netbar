// Presets: kept in sync with the client's default layout in internal/ui/layout.go.
// The frontend shows these defaults until a config is delivered; only saving writes to IDC.

export const DEFAULT_THEME = {
  primary: '#4a90d9',
  accent: '#2fa84f',
  background: '#ffffff',
  surface: '#f5f9f6',
  header: '#d4f0dd',
  sidebar: '#eef7f1',
  text: '#1f2937',
  sub_text: '#6b7280',
  border: '#d1e7d8',
  hot: '#e53935',
}

// Theme presets for one-click preview/apply from the dashboard.
export const THEME_PRESETS = [
  {
    id: 'fresh-green', name: '清新绿', desc: '经典网吧浅绿，护眼清爽',
    theme: { ...DEFAULT_THEME },
  },
  {
    id: 'tech-blue', name: '科技蓝', desc: '深蓝科技感，电竞氛围',
    theme: {
      primary: '#2563eb', accent: '#06b6d4', background: '#f8fafc', surface: '#ffffff',
      header: '#1e3a8a', sidebar: '#e0e7ff', text: '#0f172a', sub_text: '#64748b',
      border: '#cbd5e1', hot: '#ef4444',
    },
  },
  {
    id: 'dark-night', name: '暗夜黑', desc: '深色沉浸，夜间上网',
    theme: {
      primary: '#7c3aed', accent: '#f59e0b', background: '#0f172a', surface: '#1e293b',
      header: '#0b1220', sidebar: '#111c31', text: '#e2e8f0', sub_text: '#94a3b8',
      border: '#334155', hot: '#ef4444',
    },
  },
  {
    id: 'warm-orange', name: '活力橙', desc: '暖色活力，促销氛围',
    theme: {
      primary: '#ea580c', accent: '#f59e0b', background: '#fffaf3', surface: '#ffffff',
      header: '#ffedd5', sidebar: '#fef3c7', text: '#431407', sub_text: '#9a3412',
      border: '#fed7aa', hot: '#dc2626',
    },
  },
  {
    id: 'pink-candy', name: '粉色甜心', desc: '年轻向，女性玩家友好',
    theme: {
      primary: '#db2777', accent: '#8b5cf6', background: '#fff5fb', surface: '#ffffff',
      header: '#fce7f3', sidebar: '#fdf2f8', text: '#500724', sub_text: '#9d174d',
      border: '#fbcfe8', hot: '#e11d48',
    },
  },
]

export const DEFAULT_LAYOUT = {
  theme: { ...DEFAULT_THEME },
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

// Top-level menu definitions. Each component implements its own module.
export const MODULES = [
  { id: 'dashboard', label: '总览', icon: 'home', desc: '各区域配置概览与界面预览' },
  { id: 'theme', label: '界面主题', icon: 'palette', desc: '主题库：保存多套主题、设置显示主题、配色与五大区域布局' },
  { id: 'oem', label: 'OEM配置', icon: 'badge', desc: '软件名/图标/默认语言皮肤' },
  { id: 'marketing', label: '网吧营销', icon: 'megaphone', desc: '广告位投放与轮播' },
  { id: 'games', label: '游戏资源', icon: 'game', desc: '游戏与软件增删改查' },
  { id: 'menu', label: '菜单列表', icon: 'list', desc: '一级菜单/游戏列表/详情/启动参数' },
  { id: 'patch', label: '补丁管理', icon: 'patch', desc: 'zip 补丁上传、预约生效时间、下发配置' },
  { id: 'servers', label: '3zy-server', icon: 'server', desc: '服务端编号/版本/在线状态/客户机列表' },
  { id: 'updates', label: 'layer3', icon: 'sync', desc: '服务端游戏资源更新情况/分块断点续传/P2P' },
  { id: 'license', label: '授权管理', icon: 'key', desc: '门店授权：能否开业/机位数/功能模块/有效期与宽限' },
  { id: 'reports', label: '运营报表', icon: 'report', desc: '跨门店流水/上座率/会员汇总与 CSV 导出' },
  { id: 'ops', label: '远程运维', icon: 'heart', desc: '门店服务端健康心跳/组件状态/告警中心' },
  { id: 'system', label: '系统与工具', icon: 'gear', desc: '语言包/清单/服务状态/配置资源编号' },
]

export const CATEGORIES = ['网吧游戏', '常用软件', '影视', '办公', '影音', '工具', '其他']
