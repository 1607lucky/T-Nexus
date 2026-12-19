import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave } from '../utils/secretMask'
import {
  allowlistToText,
  blankServerForm,
  proxyPayload,
  serverPayload,
  validateProxyForm,
  validateServerForm,
} from '../utils/serverForm'
import { useCrudDialog } from './useCrudDialog'
import * as App from '@/api/app'

/**
 * 服务器列表与新增/编辑对话框。
 *
 * 表单 ↔ 载荷的映射全部交给 utils/serverForm（纯函数、有单测），
 * 这里只负责「发请求 + 提示 + 刷新」。
 *
 * @param {{onSaved?: Function}} opts 保存成功后的回调（用于刷新其它派生数据）
 * @returns {object} 列表、对话框状态与动作
 */
export function useServerList({ onSaved } = {}) {
  const servers = ref([])
  const loading = ref(false)
  const saving = ref(false)
  const proxyTesting = ref(false)
  const testingAlias = ref('')

  const { dialogOpen, editing, originalAlias, form, resetForm, openCreate, openEdit } = useCrudDialog({
    blankForm: blankServerForm,
    fromRow: (row) => {
      const p = row.proxy || {}
      const hasPassword = !!row.hasPassword
      const hasKeyPassphrase = !!row.hasKeyPassphrase
      const proxyHasPassword = !!p.hasPassword
      return {
        alias: row.alias || '',
        host: row.host || '',
        port: row.port || 22,
        user: row.user || '',
        keyFile: row.keyFile || '',
        aiPolicy: row.aiPolicy || 'approval',
        aiAllowSudo: !!row.aiAllowSudo,
        aiAllowlistText: allowlistToText(row.aiAllowlist),
        jumpHost: row.jumpHost || '',
        hasPassword,
        hasKeyPassphrase,
        password: displaySecret(hasPassword),
        keyPassphrase: displaySecret(hasKeyPassphrase),
        proxyMode: p.mode === 'manual' ? 'manual' : 'none',
        proxyType: p.type === 'socks' ? 'socks' : 'http',
        proxyHost: p.host || '',
        proxyPort: p.port || 7890,
        proxyUser: p.user || '',
        proxyPassword: displaySecret(proxyHasPassword),
        proxyHasPassword,
      }
    },
  })

  /** 拉取服务器列表 */
  async function load() {
    loading.value = true
    try {
      servers.value = (await App.ListServers()) || []
    } catch (e) {
      ElMessage.error(friendlyError(e, '读取服务器失败'))
    } finally {
      loading.value = false
    }
  }

  /** 选择私钥文件（用户取消不算错误） */
  async function pickKeyFile() {
    try {
      const path = await App.SelectKeyFile()
      if (path) form.keyFile = path
    } catch (e) {
      const msg = String(e?.message || e || '')
      if (msg && msg !== '已取消') ElMessage.error(friendlyError(msg))
    }
  }

  /** 保存新增/编辑 */
  async function save() {
    const err = validateServerForm(form)
    if (err) {
      ElMessage.warning(err)
      return
    }
    saving.value = true
    try {
      await App.SaveServer(serverPayload(form, {
        editing: editing.value,
        originalAlias: originalAlias.value,
        secretForSave,
      }))
      dialogOpen.value = false
      await load()
      ElMessage.success('已保存')
      if (onSaved) await onSaved()
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    } finally {
      saving.value = false
    }
  }

  /** 测代理连通性 */
  async function testProxy() {
    const err = validateProxyForm(form)
    if (err) {
      ElMessage.warning(err)
      return
    }
    proxyTesting.value = true
    try {
      await App.TestMCPProxy(proxyPayload(form), 'https://www.baidu.com')
      ElMessage.success('代理连通正常')
    } catch (e) {
      ElMessage.error(friendlyError(e, '测代理失败'))
    } finally {
      proxyTesting.value = false
    }
  }

  /** 在编辑框里测连：先落盘再连，否则后端拿不到最新凭据 */
  async function testConn() {
    const alias = String(form.alias || '').trim()
    if (!alias) return
    const err = validateServerForm(form)
    if (err) {
      ElMessage.warning(err)
      return
    }
    saving.value = true
    try {
      await App.SaveServer(serverPayload(form, {
        editing: editing.value,
        originalAlias: originalAlias.value,
        secretForSave,
      }))
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
      saving.value = false
      return
    } finally {
      saving.value = false
    }
    await testRow(alias)
    await load()
  }

  /**
   * 测某一台服务器
   * @param {string} alias 服务器别名
   */
  async function testRow(alias) {
    testingAlias.value = alias
    try {
      let res = await App.TestServerConnection(alias)
      // 测连路径自动永久信任未知主机密钥，不再弹确认框
      if (res?.needsTrust) {
        await App.TrustHostKey(res.host, res.port || 22, res.fingerprint, true)
        ElMessage.info('已信任主机密钥，正在重试')
        res = await App.TestServerConnection(alias)
        if (res?.needsTrust) {
          ElMessage.error('信任后仍未通过主机密钥校验')
          return
        }
      }
      if (res?.ok === false) {
        ElMessage.error(friendlyError(res?.error, '测连失败'))
        return
      }
      ElMessage.success(`测连成功${res?.os ? ' · OS=' + res.os : ''}`)
    } catch (e) {
      ElMessage.error(friendlyError(e, '测连失败'))
    } finally {
      testingAlias.value = ''
    }
  }

  /**
   * 删除服务器（二次确认）
   * @param {string} alias 服务器别名
   */
  async function remove(alias) {
    try {
      await ElMessageBox.confirm(`删除服务器「${alias}」？`, '确认删除', { type: 'warning' })
    } catch {
      return
    }
    try {
      await App.DeleteServer(alias)
      await load()
      ElMessage.success('已删除')
      if (onSaved) await onSaved()
    } catch (e) {
      ElMessage.error(friendlyError(e, '删除失败'))
    }
  }

  return {
    servers,
    loading,
    saving,
    proxyTesting,
    testingAlias,
    dialogOpen,
    editing,
    form,
    resetForm,
    openCreate,
    openEdit,
    load,
    pickKeyFile,
    save,
    testProxy,
    testConn,
    testRow,
    remove,
  }
}
