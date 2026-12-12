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
// 检查器表单原子（.pl-field / .pl-label / 帮助气泡…）是跨页复用的一份：
// 流水线检查器的三块分区共用它，避免各写一份 scoped 后视觉漂移
import './styles/inspector-form.css'
// 概览页排版（.ov-*）：拆成区块组件后多个卡片共用同一批原子，收口为一份
import './styles/overview.css'
// 审批页排版：表格行、徽标、详情块被多个组件共用，统一挂在 .approvals-page 下
import './styles/approvals.css'
// 流水线画布排版：阶段卡与任务节点共用，统一挂在 .pl-canvas 下
import './styles/pipeline-canvas.css'
// 设置类排版：外观设置页与内置 AI 设置面板共用「区块 + 行 + 说明」骨架
import './styles/settings-form.css'
// 服务器页与其多个 append-to-body 对话框共用排版（全局 srv- 前缀）
import './styles/server-form.css'
// MCP 接入页排版：客户端卡片 / 片段 / 令牌表 / 策略行，统一挂在 .mcp-page 下
import './styles/mcp-access.css'
// S3 页排版：配置表单与预签名对话框（全局 s3- 前缀）
import './styles/s3-form.css'
// 备份页排版：态势条 / 自动备份卡片 / 导出对话框（全局 bk- 前缀）
import './styles/backup-page.css'
// 审计页排版：工具条 / 统计面板 / 展开详情（挂在 .audit-page 下）
import './styles/audit-page.css'
// 内置 AI 页排版：两栏骨架 / 顶栏 / 抬头胶囊（挂 .ai-page 下）
import './styles/builtin-ai-page.css'
// Markdown 排版是全局单份：v-html 生成的节点拿不到 scoped 样式，
// 统一在 md-body 下收口，避免各页面各写一份 :deep() 后漂移
import './styles/markdown.css'
import App from './App.vue'
import { isMacPlatform } from './utils/platform'
import './utils/windowChrome'
import { installExternalLinkGuard } from './utils/externalLink'
import { installVaultSafeInvoke } from './utils/vaultSafeInvoke'

// Windows 用系统原生标题栏，不需要额外的无边框拖拽条
if (isMacPlatform()) {
  document.documentElement.classList.add('is-mac-hidden-titlebar')
}

// 外链一律交给系统浏览器：WebView 内导航会把整个应用顶掉
installExternalLinkGuard()

installVaultSafeInvoke().finally(() => {
  const app = createApp(App)
  // 全局 app.use(ElementPlus) 会注册全部组件，按需引入后只补指令
  app.directive('loading', ElLoading.directive)
  app.mount('#app')
})
