import { createApp } from 'vue'
import { ElLoading } from 'element-plus'
// 深色变量：切换主题时靠这套 CSS 变量染色，与组件是否按需引入无关
import 'element-plus/theme-chalk/dark/css-vars.css'
// 模板里的 el-* 由 unplugin-vue-components 按需注册并带样式；
// 下面这些是「不走模板」的入口，样式必须显式引入，否则会掉成裸元素：
// - ElMessage / ElMessageBox / ElNotification 是函数式调用
// - v-loading 是指令
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/message-box/style/css'
import 'element-plus/es/components/notification/style/css'
import 'element-plus/es/components/loading/style/css'
import './styles/design-system.css'
import './styles/theme.css'
import './styles/design-bridge.css'
import './styles/scrollbar-hover.css'
import App from './App.vue'
import { isMacPlatform } from './utils/platform'
import './utils/windowChrome'
import { installVaultSafeInvoke } from './utils/vaultSafeInvoke'

// Windows 用系统原生标题栏，不需要额外的无边框拖拽条
if (isMacPlatform()) {
  document.documentElement.classList.add('is-mac-hidden-titlebar')
}

installVaultSafeInvoke().finally(() => {
  const app = createApp(App)
  // 全局 app.use(ElementPlus) 会注册全部组件，按需引入后只补指令
  app.directive('loading', ElLoading.directive)
  app.mount('#app')
})
