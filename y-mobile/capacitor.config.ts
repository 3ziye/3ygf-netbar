import type { CapacitorConfig } from '@capacitor/cli'

// Capacitor Android/iOS 壳配置：webDir 使用 H5 构建产物 dist/h5。
// 开发调试：npm run build:h5 && npx cap sync android，再用 Android Studio 打开 android/ 运行。
// 上线：把 server.url 留空并改为 https 域名（或直接打包静态 H5，见 README）。
const config: CapacitorConfig = {
  appId: 'com.sanye.netbar.mobile',
  appName: '网吧服务',
  webDir: 'dist/h5',
  android: {
    // 允许开发期 HTTP 调试（正式发布建议 HTTPS）。
    allowMixedContent: true,
  },
  server: {
    androidScheme: 'https',
  },
  plugins: {
    SplashScreen: {
      launchShowDuration: 800,
      backgroundColor: '#f5f6f8',
      showSpinner: false,
    },
  },
}

export default config
