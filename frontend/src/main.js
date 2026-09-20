import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import './styles/design-system.css'
import './styles/theme.css'
import './styles/design-bridge.css'
import './styles/design-components.css'
import './styles/machine-list.css'
import './styles/scrollbar-hover.css'
import App from './App.vue'
import { isMacPlatform, isWindowsPlatform } from './utils/platform'
import './utils/windowChrome'
import { installVaultSafeInvoke } from './utils/vaultSafeInvoke'

if (isMacPlatform()) {
  document.documentElement.classList.add('is-mac-hidden-titlebar')
}
if (isWindowsPlatform()) {
  document.documentElement.classList.add('is-windows-frameless')
}

installVaultSafeInvoke().finally(() => {
  createApp(App).use(ElementPlus).mount('#app')
})
