import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave } from '../utils/secretMask'
import {
  DEFAULT_ENDPOINT_PLACEHOLDER,
  DEFAULT_REGION_PLACEHOLDER,
  accessPointAlias,
  blankS3Form,
  derivedRegion,
  formFromRow,
  isAccessPointEndpoint,
  s3Payload,
  testFailureMeta,
  validateS3Form,
  vendorPreset,
} from '../utils/s3Storage'
import * as App from '@/api/app'

/**
 * S3 存储列表与新增/编辑对话框。
 *
 * 表单 → 载荷、Region 推断、必填校验都在 utils/s3Storage（纯函数、有单测），
 * 这里只做「读列表 / 保存 / 测连 / 删除」以及接入点寻址的自动纠偏。
 *
 * @returns {object} 列表、对话框状态与动作
 */
export function useS3Storages() {
  const items = ref([])
  const dialogOpen = ref(false)
  const editing = ref(false)
  const saving = ref(false)
  const testingAlias = ref('')
  const originalAlias = ref('')

  const form = reactive(blankS3Form())
  // 输入提示随厂商变化；单独存 ref，避免混进要落盘的载荷
  const endpointPlaceholder = ref(DEFAULT_ENDPOINT_PLACEHOLDER)
  const regionPlaceholder = ref(DEFAULT_REGION_PLACEHOLDER)

  const derivedRegionText = computed(() => derivedRegion(form.endpoint))
  const accessPoint = computed(() => accessPointAlias(form.endpoint))

  /** 拉列表 */
  async function load() {
    try {
      items.value = (await App.ListS3Storages()) || []
    } catch (e) {
      ElMessage.error(friendlyError(e, '读取 S3 配置失败'))
    }
  }

  /**
   * 应用厂商预设。编辑已有配置时只换提示，不改用户已选的寻址方式。
   * @param {string} vendor 厂商
   * @param {boolean} applyDefaults 是否顺带改默认寻址风格
   */
  function applyVendorPreset(vendor, applyDefaults = true) {
    const preset = vendorPreset(vendor)
    if (applyDefaults && preset.pathStyle !== undefined) form.pathStyle = preset.pathStyle
    endpointPlaceholder.value = preset.endpointPlaceholder
    regionPlaceholder.value = preset.regionPlaceholder
  }

  /** 重置表单到初值 */
  function resetForm() {
    Object.assign(form, blankS3Form())
    editing.value = false
    originalAlias.value = ''
    endpointPlaceholder.value = DEFAULT_ENDPOINT_PLACEHOLDER
    regionPlaceholder.value = DEFAULT_REGION_PLACEHOLDER
  }

  /** 打开新增 */
  function openCreate() {
    resetForm()
    applyVendorPreset(form.vendor)
    dialogOpen.value = true
  }

  /**
   * 打开编辑
   * @param {object} row 列表行
   */
  function openEdit(row) {
    Object.assign(form, formFromRow(row, { displaySecret }))
    applyVendorPreset(form.vendor, false)
    editing.value = true
    originalAlias.value = row.alias || ''
    dialogOpen.value = true
  }

  // 接入点域名自动切到「已绑定 Bucket」寻址，避免桶名被当成对象键
  watch(
    () => form.endpoint,
    (v) => {
      if (isAccessPointEndpoint(v)) form.bucketInEndpoint = true
    },
  )

  /** 保存 */
  async function save() {
    const issue = validateS3Form(form, { secretForSave })
    if (issue) {
      ElMessage.warning(issue)
      return
    }
    saving.value = true
    try {
      await App.SaveS3Storage(s3Payload(form, { editing: editing.value, originalAlias: originalAlias.value, secretForSave }))
      dialogOpen.value = false
      await load()
      ElMessage.success('已保存')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    } finally {
      saving.value = false
    }
  }

  /** 弹窗内测连：先保存再探测，避免测到旧配置 */
  async function testForm() {
    const issue = validateS3Form(form, { secretForSave })
    if (issue) {
      ElMessage.warning(issue)
      return
    }
    const alias = String(form.alias || '').trim()
    try {
      await App.SaveS3Storage(s3Payload(form, { editing: editing.value, originalAlias: originalAlias.value, secretForSave }))
      editing.value = true
      originalAlias.value = alias
      form.hasSecretKey = true
      form.secretKey = displaySecret(true)
      await load()
    } catch (e) {
      ElMessage.error(friendlyError(e, '测连失败'))
      return
    }
    await testRow(alias)
  }

  /**
   * 后端发现 Endpoint 已绑定桶时，把配置改成接入点寻址并落盘
   * @param {string} alias 别名
   * @returns {Promise<boolean>} 是否切换成功
   */
  async function applyBucketInEndpoint(alias) {
    const row = items.value.find((x) => x.alias === alias)
    if (!row) return false
    try {
      await App.SaveS3Storage({
        alias: row.alias,
        previousAlias: row.alias,
        vendor: row.vendor,
        endpoint: row.endpoint,
        region: row.region,
        bucket: row.bucket,
        accessKeyId: row.accessKeyId,
        secretKey: '',
        pathStyle: !!row.pathStyle,
        bucketInEndpoint: true,
        useSSL: row.useSSL !== false,
        name: row.name || '',
      })
      form.bucketInEndpoint = true
      await load()
      return true
    } catch (e) {
      ElMessage.error(friendlyError(e, '自动切换接入点寻址失败'))
      return false
    }
  }

  /**
   * 测连某个配置
   * @param {string} alias 别名
   */
  async function testRow(alias) {
    testingAlias.value = alias
    try {
      const res = await App.TestS3Storage(alias)
      if (res?.ok === false) {
        const meta = testFailureMeta(res)
        ElMessage.error({
          message: `${friendlyError(res?.error, '测连失败')}${meta ? `\n${meta}` : ''}`,
          duration: 12000,
          showClose: true,
        })
        return
      }
      if (res?.switched) {
        await applyBucketInEndpoint(alias)
        ElMessage.success({ message: res?.hint || '已自动切换为接入点寻址并保存', duration: 6000 })
        return
      }
      if (res?.hint) ElMessage.warning({ message: res.hint, duration: 8000, showClose: true })
      ElMessage.success(`连接成功 · ${res?.bucket || ''}（${res?.costMs || 0} ms）`)
    } catch (e) {
      ElMessage.error(friendlyError(e, '测连失败'))
    } finally {
      testingAlias.value = ''
    }
  }

  /**
   * 删除配置（二次确认，说明会影响引用它的流水线）
   * @param {string} alias 别名
   */
  async function remove(alias) {
    try {
      await ElMessageBox.confirm(`删除 S3 配置「${alias}」？引用它的流水线任务将无法运行。`, '确认删除', { type: 'warning' })
    } catch {
      return
    }
    try {
      await App.DeleteS3Storage(alias)
      await load()
      ElMessage.success('已删除')
    } catch (e) {
      ElMessage.error(friendlyError(e, '删除失败'))
    }
  }

  return {
    items,
    dialogOpen,
    editing,
    saving,
    testingAlias,
    form,
    endpointPlaceholder,
    regionPlaceholder,
    derivedRegionText,
    accessPoint,
    load,
    applyVendorPreset,
    resetForm,
    openCreate,
    openEdit,
    save,
    testForm,
    testRow,
    remove,
  }
}

/**
 * 预签名链接对话框：只签 URL，不读写对象内容。
 * @returns {object} 对话框状态与动作
 */
export function useS3Link() {
  const linkOpen = ref(false)
  const linkLoading = ref(false)
  const linkTarget = ref('')
  const linkResult = ref(null)
  const linkForm = reactive({ key: '', method: 'GET', expires: 900 })

  /**
   * 打开并按默认值重置
   * @param {object} row 列表行
   */
  function openLink(row) {
    linkTarget.value = row.alias
    linkForm.key = ''
    linkForm.method = 'GET'
    linkForm.expires = 900
    linkResult.value = null
    linkOpen.value = true
  }

  /** 生成链接 */
  async function generateLink() {
    const key = String(linkForm.key || '').trim()
    if (!key) return
    linkLoading.value = true
    try {
      linkResult.value = await App.PresignS3URL(linkTarget.value, key, linkForm.method, Number(linkForm.expires) || 900)
    } catch (e) {
      ElMessage.error(friendlyError(e, '生成链接失败'))
    } finally {
      linkLoading.value = false
    }
  }

  /** 复制链接 */
  async function copyLink() {
    const url = linkResult.value?.url || ''
    if (!url) return
    try {
      await navigator.clipboard.writeText(url)
      ElMessage.success('链接已复制')
    } catch {
      ElMessage.warning('复制失败，请手动选择')
    }
  }

  return { linkOpen, linkLoading, linkTarget, linkResult, linkForm, openLink, generateLink, copyLink }
}
