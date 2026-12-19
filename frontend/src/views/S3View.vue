<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">S3 存储</h2>
          <p class="page-desc">
            登记对象存储桶（阿里云 OSS / MinIO / AWS 等）；SecretKey 加密落盘，流水线按别名引用，永不回显明文
          </p>
        </div>
        <el-button type="primary" size="small" @click="openCreate">+ 新增 S3</el-button>
      </div>
    </header>
    <div class="page-scroll">
      <div v-if="!items.length" class="app-empty">
        <div class="app-empty-title">还没有登记对象存储</div>
        <div class="app-empty-desc">配置兼容 S3 协议的存储桶后，可用于流水线产物传输与配置自动备份。</div>
        <el-button type="primary" size="small" @click="openCreate">+ 新增第一个存储桶</el-button>
      </div>
      <S3Table v-else :items="items" :testing-alias="testingAlias" @edit="openEdit" @test="testRow" @link="openLink" @remove="remove" />
    </div>

    <S3FormDialog
      v-model:open="dialogOpen"
      :editing="editing"
      :form="form"
      :saving="saving"
      :testing-alias="testingAlias"
      :endpoint-placeholder="endpointPlaceholder"
      :region-placeholder="regionPlaceholder"
      :derived-region="derivedRegionText"
      :access-point="accessPoint"
      @reset="resetForm"
      @set="setField"
      @vendor="applyVendorPreset"
      @save="save"
      @test-form="testForm"
      @secret-focus="onSecretFocus(form, 'secretKey')"
      @secret-blur="onSecretBlur(form, 'secretKey', form.hasSecretKey)"
    />

    <S3LinkDialog
      v-model:open="linkOpen"
      :loading="linkLoading"
      :target="linkTarget"
      :form="linkForm"
      :result="linkResult"
      @set="(k, v) => (linkForm[k] = v)"
      @generate="generateLink"
      @copy="copyLink"
    />
  </div>
</template>

<script setup>
import { watch } from 'vue'
import { onSecretBlur, onSecretFocus } from '../utils/secretMask'
import { useS3Link, useS3Storages } from '../composables/useS3Storages'
import S3Table from '../components/s3/S3Table.vue'
import S3FormDialog from '../components/s3/S3FormDialog.vue'
import S3LinkDialog from '../components/s3/S3LinkDialog.vue'

// S3 页只做装配：列表与配置一个 composable，预签名链接一个 composable，
// 表格与两个对话框各一个组件。Region / 接入点推断都由纯函数给出。
const props = defineProps({ active: { type: Boolean, default: false } })

const {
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
} = useS3Storages()

const { linkOpen, linkLoading, linkTarget, linkResult, linkForm, openLink, generateLink, copyLink } = useS3Link()

/**
 * 表单字段回抛：对话框不持状态，改动回到这里的 reactive form
 * @param {string} key 字段名
 * @param {*} value 新值
 */
function setField(key, value) {
  form[key] = value
}

watch(
  () => props.active,
  (v) => {
    if (v) load()
  },
  { immediate: true },
)
</script>
