import { defineConfig } from 'vite'
import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'

export default defineConfig({
  resolve: {
    // 让 api 层/组件用同一套绝对导入，避免 ../../ 层级散落后改目录改一片
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  plugins: [
    vue(),
    // Element Plus 按需引入：模板里用到的 el-* 才注册，并自动带上该组件的样式。
    // 全局 app.use(ElementPlus) 会把 30+ 组件和整套 CSS 打进首屏，桌面端没必要。
    Components({
      dts: false,
      resolvers: [ElementPlusResolver({ importStyle: 'css' })],
    }),
  ],
  build: {
    outDir: 'dist',
    assetsDir: 'assets',
    // 三个大件单独成 chunk：应用代码改动不会顶掉 vue/element-plus 的缓存，
    // 也让首屏能并行下载、按需解析
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined
          if (id.includes('element-plus') || id.includes('@element-plus')) return 'element-plus'
          if (id.includes('/vue/') || id.includes('@vue/')) return 'vue'
          if (id.includes('marked') || id.includes('dompurify')) return 'text-render'
          return 'vendor'
        },
      },
    },
  },
  // 按需组件的样式路径会在首次进入某页时才被发现；发现后 Vite 会改 deps 并整页 reload，
  // Wails WebView 经常卡在暗色空壳（黑屏）。把常见样式提前打进预构建，避免运行中重载。
  optimizeDeps: {
    include: [
      'vue',
      'element-plus/es',
      'element-plus/es/components/base/style/css',
      'element-plus/es/components/config-provider/style/css',
      'element-plus/es/components/button/style/css',
      'element-plus/es/components/icon/style/css',
      'element-plus/es/components/input/style/css',
      'element-plus/es/components/input-number/style/css',
      'element-plus/es/components/switch/style/css',
      'element-plus/es/components/checkbox/style/css',
      'element-plus/es/components/checkbox-group/style/css',
      'element-plus/es/components/checkbox-button/style/css',
      'element-plus/es/components/radio/style/css',
      'element-plus/es/components/radio-group/style/css',
      'element-plus/es/components/radio-button/style/css',
      'element-plus/es/components/radio/style/index',
      'element-plus/es/components/select/style/css',
      'element-plus/es/components/option/style/css',
      'element-plus/es/components/dialog/style/css',
      'element-plus/es/components/form/style/css',
      'element-plus/es/components/form-item/style/css',
      'element-plus/es/components/tooltip/style/css',
      'element-plus/es/components/message/style/css',
      'element-plus/es/components/message-box/style/css',
      'element-plus/es/components/notification/style/css',
      'element-plus/es/components/loading/style/css',
      'element-plus/es/components/alert/style/css',
      'element-plus/es/components/tag/style/css',
      'element-plus/es/components/tabs/style/css',
      'element-plus/es/components/tab-pane/style/css',
      'element-plus/es/components/table/style/css',
      'element-plus/es/components/table-column/style/css',
      'element-plus/es/components/pagination/style/css',
      'element-plus/es/components/collapse/style/css',
      'element-plus/es/components/collapse-item/style/css',
      'element-plus/es/components/progress/style/css',
      'element-plus/es/components/popover/style/css',
      'element-plus/es/components/dropdown/style/css',
      'element-plus/es/components/dropdown-menu/style/css',
      'element-plus/es/components/dropdown-item/style/css',
      'element-plus/es/components/time-picker/style/css',
    ],
  },
  server: {
    port: 3010,
    strictPort: true,
    // 发布流水线会在同仓库跑 wails build，写入 dist/；若被 Vite 监听到会整页 reload，
    // Vue 状态清零（看起来像「闪回首页」）。生产产物与 runtime 生成物不参与热更。
    watch: {
      ignored: ['**/dist/**', '**/wailsjs/runtime/**'],
    },
  },
})
