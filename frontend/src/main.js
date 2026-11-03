import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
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
  createApp(App).use(ElementPlus, { locale: zhCn }).mount('#app')
})
