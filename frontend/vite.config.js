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
