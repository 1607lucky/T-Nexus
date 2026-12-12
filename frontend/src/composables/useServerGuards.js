import { reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { allowlistToText, batchErrorText, isDuplicatePattern, mergePatterns, splitLines, textToAllowlist } from '../utils/serverForm'
import * as App from '@/api/app'

/**
 * 服务器「AI 策略」单项编辑对话框。
 * 只改策略三件套（策略 / 白名单 / sudo），其余字段原样回传，避免覆盖凭据。
 * @returns {object} 对话框状态与动作
 */
export function useServerPolicyEditor({ onSaved } = {}) {
  const policyOpen = ref(false)
  const policySaving = ref(false)
  const policyForm = reactive({
    alias: '',
    host: '',
    port: 22,
    user: '',
    keyFile: '',
    os: '',
    aiPolicy: 'approval',
    aiAllowSudo: false,
    aiAllowlistText: '',
  })

  /**
   * 打开某台服务器的策略编辑
   * @param {object} row 服务器行
   */
  function openPolicy(row) {
    Object.assign(policyForm, {
      alias: row.alias || '',
      host: row.host || '',
      port: row.port || 22,
      user: row.user || '',
      keyFile: row.keyFile || '',
      os: row.os || '',
      aiPolicy: row.aiPolicy || 'approval',
      aiAllowSudo: !!row.aiAllowSudo,
      aiAllowlistText: allowlistToText(row.aiAllowlist),
    })
    policyOpen.value = true
  }

  /** 保存策略 */
  async function savePolicy() {
    policySaving.value = true
    try {
      const policy = policyForm.aiPolicy || 'approval'
      // 不带 password/keyPassphrase：留空即「沿用已存凭据」
      await App.SaveServer({
        alias: policyForm.alias,
        host: policyForm.host,
        port: policyForm.port,
        user: policyForm.user,
        keyFile: policyForm.keyFile,
        os: policyForm.os,
        aiPolicy: policy,
        aiAllowSudo: !!policyForm.aiAllowSudo,
        aiAllowlist: policy === 'allowlist' ? textToAllowlist(policyForm.aiAllowlistText) : [],
      })
      policyOpen.value = false
      ElMessage.success('策略已更新')
      if (onSaved) await onSaved()
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    } finally {
      policySaving.value = false
    }
  }

  return { policyOpen, policySaving, policyForm, openPolicy, savePolicy }
}

/**
 * 出站白名单对话框（MCP 全局设置，不属于某台服务器）。
 * 保存时先读当前设置再整体写回，避免把其它字段清空。
 * @returns {object} 对话框状态与动作
 */
export function useOutboundSettings() {
  const outboundOpen = ref(false)
  const outboundLoading = ref(false)
  const outboundSaving = ref(false)
  const outboundDisabled = ref(false)
  const outboundHostsText = ref('')

  /** 打开并读取当前设置 */
  async function openOutbound() {
    outboundOpen.value = true
    outboundLoading.value = true
    try {
      const s = await App.GetMCPSettings()
      outboundDisabled.value = !!s?.outboundAllowlistDisabled
      outboundHostsText.value = (s?.outboundHosts || []).join('\n')
    } catch (e) {
      ElMessage.error(friendlyError(e))
    } finally {
      outboundLoading.value = false
    }
  }

  /** 保存 */
  async function saveOutbound() {
    outboundSaving.value = true
    try {
      const cur = await App.GetMCPSettings()
      await App.SaveMCPSettings({
        ...cur,
        outboundAllowlistDisabled: outboundDisabled.value,
        outboundHosts: splitLines(outboundHostsText.value),
      })
      outboundOpen.value = false
      ElMessage.success('出站白名单已保存')
    } catch (e) {
      ElMessage.error(friendlyError(e))
    } finally {
      outboundSaving.value = false
    }
  }

  return { outboundOpen, outboundLoading, outboundSaving, outboundDisabled, outboundHostsText, openOutbound, saveOutbound }
}

/**
 * 危险黑名单对话框：内置规则只读展示 + 自定义正则增删改。
 *
 * 自定义规则先在本地列表里编辑，点保存才落盘；每加一条都即时用后端校验，
 * 批量添加则整批校验（任一条无效整批不加），避免存进半坏数据。
 *
 * @returns {object} 对话框状态与动作
 */
export function useDangerPatterns() {
  const dangerOpen = ref(false)
  const dangerLoading = ref(false)
  const dangerSaving = ref(false)
  const dangerValidating = ref(false)
  const builtinDanger = ref([])
  const customDangerList = ref([])
  const dangerSingleInput = ref('')
  const batchDangerOpen = ref(false)
  const batchDangerText = ref('')

  /**
   * 校验单条正则
   * @param {string} pattern 正则
   * @returns {Promise<string>} 空串表示通过
   */
  async function validatePattern(pattern) {
    const p = String(pattern || '').trim()
    if (!p) return '正则不能为空'
    try {
      await App.ValidateMCPRegex(p)
      return ''
    } catch (e) {
      return String(e?.message || e || '无效正则')
    }
  }

  /** 打开并读取内置 + 自定义规则 */
  async function openDanger() {
    dangerOpen.value = true
    dangerLoading.value = true
    dangerSingleInput.value = ''
    try {
      const [builtin, custom] = await Promise.all([
        App.ListMCPBuiltinDangerPatterns(),
        App.ListMCPCustomDangerPatterns(),
      ])
      builtinDanger.value = builtin || []
      customDangerList.value = custom || []
    } catch (e) {
      ElMessage.error(friendlyError(e))
    } finally {
      dangerLoading.value = false
    }
  }

  /** 添加单条自定义正则 */
  async function addCustomDangerOne() {
    const pat = String(dangerSingleInput.value || '').trim()
    if (!pat) {
      ElMessage.warning('请输入正则')
      return
    }
    if (customDangerList.value.includes(pat)) {
      ElMessage.warning('该规则已存在')
      return
    }
    dangerValidating.value = true
    try {
      const err = await validatePattern(pat)
      if (err) {
        ElMessage.error(friendlyError(err))
        return
      }
      customDangerList.value = [...customDangerList.value, pat]
      dangerSingleInput.value = ''
      ElMessage.success('已加入列表（保存后生效）')
    } finally {
      dangerValidating.value = false
    }
  }

  /** 打开批量添加 */
  function openBatchDanger() {
    batchDangerText.value = ''
    batchDangerOpen.value = true
  }

  /** 批量添加：整批校验通过才合并 */
  async function addCustomDangerBatch() {
    const lines = splitLines(batchDangerText.value)
    if (!lines.length) {
      ElMessage.warning('请至少填写一条正则')
      return
    }
    dangerValidating.value = true
    try {
      const results = (await App.ValidateMCPRegexBatch(lines)) || []
      const errText = batchErrorText(results)
      if (errText) {
        ElMessage.error({ message: errText, duration: 8000, showClose: true })
        return
      }
      const { next, added } = mergePatterns(customDangerList.value, lines)
      customDangerList.value = next
      batchDangerOpen.value = false
      ElMessage.success(added ? `已加入 ${added} 条（保存后生效）` : '规则均已存在，未新增')
    } catch (e) {
      ElMessage.error(friendlyError(e, '校验失败'))
    } finally {
      dangerValidating.value = false
    }
  }

  /**
   * 编辑某条自定义正则（弹框输入，校验通过才替换）
   * @param {number} index 列表下标
   */
  async function editCustomDanger(index) {
    const cur = customDangerList.value[index]
    if (cur == null) return
    let pat = ''
    try {
      const { value } = await ElMessageBox.prompt('修改自定义危险正则（Go regexp）', '编辑规则', {
        confirmButtonText: '确定',
        cancelButtonText: '取消',
        inputValue: cur,
        inputPlaceholder: '(?i)\\brm\\s+-rf\\s+/data/',
      })
      pat = String(value || '').trim()
    } catch {
      return
    }
    if (!pat) return
    const err = await validatePattern(pat)
    if (err) {
      ElMessage.error(friendlyError(err))
      return
    }
    if (isDuplicatePattern(customDangerList.value, pat, index)) {
      ElMessage.warning('该规则已存在')
      return
    }
    const next = [...customDangerList.value]
    next[index] = pat
    customDangerList.value = next
  }

  /**
   * 从本地列表移除（未保存前不落盘）
   * @param {number} index 下标
   */
  function removeCustomDanger(index) {
    customDangerList.value = customDangerList.value.filter((_, i) => i !== index)
  }

  /** 保存自定义规则（保存前整体再校验一遍） */
  async function saveDanger() {
    dangerSaving.value = true
    try {
      const results = (await App.ValidateMCPRegexBatch(customDangerList.value)) || []
      const bad = results.filter((r) => !r.ok)
      if (bad.length) {
        ElMessage.error(`仍有 ${bad.length} 条无效正则，请先修正再保存`)
        return
      }
      await App.SaveMCPCustomDangerPatterns(customDangerList.value)
      dangerOpen.value = false
      ElMessage.success('自定义黑名单已保存')
    } catch (e) {
      ElMessage.error(friendlyError(e))
    } finally {
      dangerSaving.value = false
    }
  }

  return {
    dangerOpen,
    dangerLoading,
    dangerSaving,
    dangerValidating,
    builtinDanger,
    customDangerList,
    dangerSingleInput,
    batchDangerOpen,
    batchDangerText,
    openDanger,
    addCustomDangerOne,
    openBatchDanger,
    addCustomDangerBatch,
    editCustomDanger,
    removeCustomDanger,
    saveDanger,
  }
}
