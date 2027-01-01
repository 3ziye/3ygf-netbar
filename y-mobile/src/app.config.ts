export default {
  pages: [
    'pages/index/index',
    'pages/login/login',
    'pages/scan/scan',
    'pages/member/member',
    'pages/stores/stores',
    'pages/store/store',
    'pages/guest/guest',
  ],
  window: {
    navigationBarBackgroundColor: '#ffffff',
    navigationBarTextStyle: 'black',
    navigationBarTitleText: '网吧服务',
    backgroundColor: '#f5f6f8',
    backgroundTextStyle: 'light',
  },
  tabBar: {
    color: '#8a8f99',
    selectedColor: '#1a73e8',
    list: [
      { pagePath: 'pages/index/index', text: '首页' },
      { pagePath: 'pages/member/member', text: '会员' },
    ],
  },
  style: 'v2',
  sitemapLocation: 'sitemap.json',
}
