export default {
  pages: [
    'pages/index/index',
    'pages/login-select/login-select',
    'pages/login/login',
    'pages/scan/scan',
    'pages/member/member',
    'pages/stores/stores',
    'pages/store/store',
    'pages/guest/guest',
  ],
  window: {
    navigationBarBackgroundColor: '#119b7a',
    navigationBarTextStyle: 'white',
    navigationBarTitleText: '三芽叶',
    backgroundColor: '#f2f7f5',
    backgroundTextStyle: 'light',
  },
  tabBar: {
    color: '#8a9994',
    selectedColor: '#119b7a',
    backgroundColor: '#ffffff',
    borderStyle: 'white',
    list: [
      {
        pagePath: 'pages/index/index',
        text: '首页',
        iconPath: 'icons/tab-home.png',
        selectedIconPath: 'icons/tab-home-active.png',
      },
      {
        pagePath: 'pages/member/member',
        text: '会员',
        iconPath: 'icons/tab-member.png',
        selectedIconPath: 'icons/tab-member-active.png',
      },
    ],
  },
  style: 'v2',
  sitemapLocation: 'sitemap.json',
}
