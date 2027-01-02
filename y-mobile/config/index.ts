import { defineConfig, type UserConfigExport } from '@tarojs/cli'
import path from 'path'
import devConfig from './dev'
import prodConfig from './prod'

export default defineConfig<'webpack5'>(async (merge) => {
  const outputRoot = `dist/${process.env.TARO_ENV || 'weapp'}`
  const baseConfig: UserConfigExport<'webpack5'> = {
    projectName: 'y-mobile',
    date: '2027-1-1',
    designWidth: 750,
    deviceRatio: {
      640: 2.34 / 2,
      750: 1,
      375: 2,
      828: 1.81 / 2,
    },
    sourceRoot: 'src',
    outputRoot,
    plugins: [],
    alias: {
      '@common': path.resolve(__dirname, '..', '..', 'common', 'js'),
    },
    defineConstants: {},
    copy: {
      patterns:
        process.env.TARO_ENV === 'h5'
          ? [
              // 品牌图标（tools/icongen -sync 统一生成，与小程序头像/Android 启动图标同源）
              { from: 'src/icons/favicon.ico', to: `${outputRoot}/favicon.ico` },
              { from: 'src/icons/favicon-32x32.png', to: `${outputRoot}/favicon-32x32.png` },
              { from: 'src/icons/favicon-96x96.png', to: `${outputRoot}/favicon-96x96.png` },
              { from: 'src/icons/android-chrome-192x192.png', to: `${outputRoot}/android-chrome-192x192.png` },
              { from: 'src/icons/android-chrome-512x512.png', to: `${outputRoot}/android-chrome-512x512.png` },
              { from: 'src/icons/apple-touch-icon.png', to: `${outputRoot}/apple-touch-icon.png` },
            ]
          : [{ from: 'sitemap.json', to: `${outputRoot}/sitemap.json` }],
      options: {},
    },
    framework: 'react',
    compiler: 'webpack5',
    cache: {
      enable: false,
    },
    mini: {
      postcss: {
        pxtransform: { enable: true, config: {} },
        url: { enable: true, config: { limit: 1024 } },
        cssModules: {
          enable: false,
          config: {
            namingPattern: 'module',
            generateScopedName: '[name]__[local]___[hash:base64:5]',
          },
        },
      },
    },
    h5: {
      publicPath: '/m/',
      staticDirectory: 'static',
      router: {
        mode: 'browser',
        basename: '/m',
        customRoutes: {
          '/pages/index/index': '/',
          '/pages/login-select/login-select': '/login-select',
          '/pages/login/login': '/login',
          '/pages/scan/scan': '/scan',
          '/pages/member/member': '/member',
          '/pages/stores/stores': '/stores',
          '/pages/store/store': '/store',
          '/pages/guest/guest': '/guest',
        },
      },
      miniCssExtractPluginOption: {
        ignoreOrder: true,
        filename: 'css/[name].[hash].css',
        chunkFilename: 'css/[name].[chunkhash].css',
      },
      postcss: {
        autoprefixer: { enable: true, config: {} },
        cssModules: {
          enable: false,
          config: {
            namingPattern: 'module',
            generateScopedName: '[name]__[local]___[hash:base64:5]',
          },
        },
      },
    },
  }

  if (process.env.NODE_ENV === 'development') {
    return merge({}, baseConfig, devConfig)
  }
  return merge({}, baseConfig, prodConfig)
})
