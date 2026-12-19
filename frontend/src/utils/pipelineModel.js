/** 流水线编辑模型：空节点、规范化、状态展示 */

export const TASK_TYPE_SHELL = 'shell'
export const TASK_TYPE_SSH = 'ssh'
export const TASK_TYPE_UPLOAD = 'upload'
export const TASK_TYPE_DOWNLOAD = 'download'
export const TASK_TYPE_WAIT = 'wait'
export const TASK_TYPE_HTTP = 'http'
export const TASK_TYPE_S3_UPLOAD = 's3_upload'
export const TASK_TYPE_S3_DOWNLOAD = 's3_download'
export const TASK_TYPE_APPROVE = 'approve'
export const TASK_TYPE_DB = 'db'

/** 任务类型元数据：节点配色、默认名称、字段提示都从这里取 */
export const TASK_TYPES = [
  {
    value: TASK_TYPE_SHELL,
    label: '本机脚本',
    short: '本机',
    icon: 'Monitor',
    defaultName: '本机任务',
    hint: '在本机执行默认终端脚本，适合构建、打包、清理本地目录。',
  },
  {
    value: TASK_TYPE_SSH,
    label: '远程脚本',
    short: '远程',
    icon: 'Link',
    defaultName: '远程任务',
    hint: '通过 SSH 在目标服务器执行脚本，适合重启服务、清理日志、迁移数据。',
  },
  {
    value: TASK_TYPE_UPLOAD,
    label: '上传文件',
    short: '上传',
    icon: 'Upload',
    defaultName: '上传文件',
    hint: '把本机文件或目录通过 SFTP 上传到服务器，目录会递归上传（单次限 2000 个文件 / 512 MiB）。',
  },
  {
    value: TASK_TYPE_DOWNLOAD,
    label: '下载文件',
    short: '下载',
    icon: 'Download',
    defaultName: '下载文件',
    hint: '把服务器上的文件或目录通过 SFTP 拉回本机，适合取日志、备份、构建产物。',
  },
  {
    value: TASK_TYPE_WAIT,
    label: '等待',
    short: '等待',
    icon: 'Timer',
    defaultName: '等待',
    hint: '等待指定秒数，常用于发布后给服务留启动时间。等待可被取消。',
  },
  {
    value: TASK_TYPE_HTTP,
    label: 'HTTP 检查',
    short: '检查',
    icon: 'CircleCheck',
    defaultName: '健康检查',
    hint: '请求指定 URL 并校验状态码，配合重试可做发布后探活。',
  },
  {
    value: TASK_TYPE_S3_UPLOAD,
    label: 'S3 上传',
    short: 'S3↑',
    icon: 'Upload',
    defaultName: '上传到 S3',
    hint: '把本机文件或目录上传到已配置的 S3（阿里云 OSS / MinIO / AWS 均可），目录按对象前缀递归上传。',
  },
  {
    value: TASK_TYPE_S3_DOWNLOAD,
    label: 'S3 下载',
    short: 'S3↓',
    icon: 'Download',
    defaultName: '从 S3 下载',
    hint: '从已配置的 S3 下载对象；对象键以 / 结尾时按前缀批量下载到本机目录。',
  },
  {
    value: TASK_TYPE_APPROVE,
    label: '人工卡点',
    short: '卡点',
    icon: 'CircleCheck',
    defaultName: '人工确认',
    hint: '运行到此暂停，等人在界面点「继续」才进入后续阶段。建议单独放在一个顺序阶段。',
  },
  {
    value: TASK_TYPE_DB,
    label: '数据库脚本',
    short: 'DB',
    icon: 'Coin',
    defaultName: '数据库任务',
    hint: '在已登记的数据库上执行 SQL 或 Redis 命令（同样经过致命语句黑名单校验）。',
  },
]

/** 合法任务类型；未知值回落到本机脚本 */
export function normalizeTaskType(type) {
  return TASK_TYPES.some((t) => t.value === type) ? type : TASK_TYPE_SHELL
}

export function taskTypeMeta(type) {
  return TASK_TYPES.find((t) => t.value === type) || TASK_TYPES[0]
}

/** 是否执行脚本（影响脚本编辑器、变量引用检查） */
export function isCommandTask(type) {
  return type === TASK_TYPE_SHELL || type === TASK_TYPE_SSH
}

/** 是否需要选择服务器 */
export function isServerTask(type) {
  return type === TASK_TYPE_SSH || type === TASK_TYPE_UPLOAD || type === TASK_TYPE_DOWNLOAD
}

/** 是否需要选择 S3 配置 */
export function isS3Task(type) {
  return type === TASK_TYPE_S3_UPLOAD || type === TASK_TYPE_S3_DOWNLOAD
}

/** 是否数据库任务 */
export function isDBTask(type) {
  return type === TASK_TYPE_DB
}

/** 变量名规则：与后端 pipelineVarKeyRe 一致 */
export const VAR_KEY_RE = /^[A-Za-z_][A-Za-z0-9_]*$/

/** Shell 内置/系统变量：脚本引用它们时不提示“未定义” */
const SHELL_BUILTIN_VARS = new Set([
  'PATH', 'HOME', 'USER', 'LOGNAME', 'SHELL', 'PWD', 'OLDPWD', 'LANG', 'LANGUAGE',
  'LC_ALL', 'TERM', 'TZ', 'TMPDIR', 'HOSTNAME', 'HOST', 'UID', 'EUID', 'GID', 'PPID',
  'RANDOM', 'SECONDS', 'LINENO', 'IFS', 'PS1', 'PS2', 'PS4', 'BASH_VERSION',
  'BASH_SOURCE', 'FUNCNAME', 'OSTYPE', 'SHLVL', 'SSH_AUTH_SOCK', 'SSH_CONNECTION',
])

export function uid(prefix = 'n') {
  return `${prefix}-${Math.random().toString(36).slice(2, 10)}`
}

export function emptyTask(type = TASK_TYPE_SHELL) {
  const meta = taskTypeMeta(normalizeTaskType(type))
  const isApprove = meta.value === TASK_TYPE_APPROVE
  return {
    key: uid('t'),
    name: meta.defaultName,
    type: meta.value,
    server: '',
    database: '',
    s3: '',
    script: '',
    workdir: '',
    timeoutSecs: isApprove ? 1800 : 300,
    retry: 0,
    continueOnFail: false,
    envRows: [],
    // 文件任务
    localPath: '',
    remotePath: '',
    // 等待任务
    waitSecs: meta.value === TASK_TYPE_WAIT ? 10 : 0,
    // 人工卡点说明
    message: isApprove ? '请人工确认后继续' : '',
    // 卡点可编辑的流水线变量名（从流水线环境变量多选）
    promptVars: [],
    // shell/ssh 成功后把 stdout 最后一行写入的运行变量（从流水线环境变量单选）
    outputVar: '',
    // HTTP 检查
    url: '',
    method: 'GET',
    expectStatus: 200,
    intervalSecs: 3,
  }
}

export function emptyStage(index = 0) {
  return {
    key: uid('s'),
    name: `阶段 ${index + 1}`,
    tasks: [emptyTask()],
    // parallel 与历史默认一致；serial 按任务顺序执行
    mode: 'parallel',
    maxParallel: 0,
    ignoreFailure: false,
  }
}

export function emptyPipeline() {
  return {
    id: '',
    name: '新流水线',
    description: '',
    enabled: true,
    allowAIRun: false,
    tampered: false,
    // 定时调度只能由界面设置，不随保存提交，单独调 SetPipelineSchedule
    schedule: null,
    variables: [],
    stages: [emptyStage(0)],
  }
}

/** 后端对象 → 编辑模型 */
export function toEditorModel(p) {
  const notes = p?.variableNotes || {}
  const vars = Object.entries(p?.variables || {}).map(([key, value]) => ({
    key,
    value,
    note: notes[key] || '',
  }))
  return {
    id: p?.id || '',
    name: p?.name || '',
    description: p?.description || '',
    enabled: p?.enabled !== false,
    allowAIRun: !!p?.allowAIRun,
    // 定义在平台外被改过：保存即视为人工确认，会把当前内容重新写成基线
    tampered: !!p?.tampered,
    schedule: p?.schedule ? { ...p.schedule } : null,
    variables: vars.length ? vars : [],
    stages: (p?.stages || []).map((st, si) => ({
      key: uid('s'),
      name: st.name || `阶段 ${si + 1}`,
      mode: st.mode === 'serial' ? 'serial' : 'parallel',
      maxParallel: Number(st.maxParallel) || 0,
      ignoreFailure: !!st.ignoreFailure,
      tasks: (st.tasks || []).map((t) => ({
        key: uid('t'),
        name: t.name || '',
        type: normalizeTaskType(t.type),
        server: t.server || '',
        database: t.database || '',
        s3: t.s3 || '',
        script: t.script || '',
        workdir: t.workdir || '',
        timeoutSecs: t.timeoutSecs || 300,
        retry: t.retry || 0,
        continueOnFail: !!t.continueOnFail,
        envRows: envRowsFrom(t.env, t.envNotes),
        localPath: t.localPath || '',
        remotePath: t.remotePath || '',
        waitSecs: t.waitSecs || 0,
        message: t.message || '',
        promptVars: Array.isArray(t.promptVars) ? t.promptVars.filter(Boolean) : [],
        outputVar: t.outputVar || '',
        url: t.url || '',
        method: t.method || 'GET',
        expectStatus: t.expectStatus || 200,
        intervalSecs: t.intervalSecs || 3,
      })),
    })),
  }
}

/** 环境变量 map + 备注 → 编辑行（与流水线变量结构一致：key / value / note） */
export function envRowsFrom(env, notes) {
  return Object.entries(env || {}).map(([key, value]) => ({
    key,
    value,
    note: String(notes?.[key] || ''),
  }))
}

/** 编辑行 → 合法配对（用于脚本缺省引用检查、变量展开预览） */
export function envPairsFromRows(rows) {
  return (rows || [])
    .map((r) => ({ key: String(r?.key || '').trim(), value: String(r?.value ?? '') }))
    .filter((r) => r.key)
}

/** 逐个环境变量行的问题（给输入框即时反馈）：返回 [{ index, msg }] */
export function envRowIssues(rows) {
  const issues = []
  ;(rows || []).forEach((r, index) => {
    const key = String(r?.key || '').trim()
    if (!key) {
      issues.push({ index, msg: `第 ${index + 1} 个变量还没有填写变量名，保存时会被忽略` })
      return
    }
    if (!VAR_KEY_RE.test(key)) {
      issues.push({ index, msg: `第 ${index + 1} 个变量名「${key}」不合法：只能用字母、数字、下划线，且不能以数字开头` })
      return
    }
    if (!String(r?.value ?? '').trim() && !String(r?.note || '').trim()) {
      issues.push({ index, msg: `第 ${index + 1} 个变量「${key}」没有填写值` })
    }
  })
  return issues
}

/**
 * 流水线变量 → 下拉选项（任务「写入变量」「卡点可编辑变量」共用）。
 * 只列名字合法的键并去重：手填出来的非法键不会出现在选项里，
 * 备注作为括号后缀，方便在长变量列表里认人。
 * @param {Array<{key?: string, note?: string}>} variables 流水线环境变量行
 * @returns {Array<{value: string, label: string}>} 去重后的选项
 */
export function varOptions(variables) {
  const seen = new Set()
  const out = []
  ;(variables || []).forEach((v) => {
    const key = String(v?.key || '').trim()
    if (!key || !VAR_KEY_RE.test(key) || seen.has(key)) return
    seen.add(key)
    const note = String(v?.note || '').trim()
    out.push({ value: key, label: note ? `${key}（${note}）` : key })
  })
  return out
}

/** 收集脚本里 ${KEY} 形式的变量引用（忽略 ${1}、${#arr} 之类的 Shell 写法） */
export function collectVarRefs(text) {
  const out = []
  const re = /\$\{([A-Za-z_][A-Za-z0-9_]*)\}/g
  const src = String(text || '')
  let m = re.exec(src)
  while (m) {
    if (!out.includes(m[1])) out.push(m[1])
    m = re.exec(src)
  }
  return out
}

/** 判断引用是否已有定义来源；返回未定义的变量名。envRows 为任务环境变量的编辑行 */
export function missingVarRefs(script, variables, envRows) {
  const defined = new Set(Object.keys(variables || {}))
  envPairsFromRows(envRows).forEach((p) => defined.add(p.key))
  return collectVarRefs(script).filter((k) => !defined.has(k) && !SHELL_BUILTIN_VARS.has(k))
}

/** 编辑行 → 环境变量 map + 备注 map；无值的行（也是非法行）直接跳过，与保存校验一致 */
function envRowsToMaps(rows) {
  const env = {}
  const notes = {}
  ;(rows || []).forEach((r) => {
    const k = String(r?.key || '').trim()
    if (!k) return
    env[k] = String(r?.value ?? '').trim()
    const note = String(r?.note || '').trim()
    if (note) notes[k] = note
  })
  return { env, notes }
}

/** 编辑模型 → 保存到后端的对象 */
export function toSavePayload(model) {
  const variables = {}
  const variableNotes = {}
  ;(model.variables || []).forEach((v) => {
    const k = (v.key || '').trim()
    if (!k) return
    variables[k] = (v.value || '').trim()
    const note = String(v.note || '').trim()
    if (note) variableNotes[k] = note
  })
  const definedKeys = new Set(Object.keys(variables))
  return {
    id: model.id || '',
    name: (model.name || '').trim(),
    description: (model.description || '').trim(),
    enabled: !!model.enabled,
    allowAIRun: !!model.allowAIRun,
    variables,
    variableNotes,
    stages: (model.stages || []).map((st, si) => ({
      name: (st.name || '').trim() || `阶段 ${si + 1}`,
      mode: st.mode === 'serial' ? 'serial' : 'parallel',
      maxParallel: st.mode === 'serial' ? 0 : Math.max(0, Math.min(8, Number(st.maxParallel) || 0)),
      ignoreFailure: !!st.ignoreFailure,
      tasks: (st.tasks || []).map((t, ti) => {
        const { env, notes } = envRowsToMaps(t.envRows)
        const type = normalizeTaskType(t.type)
        const base = {
          name: (t.name || '').trim() || `任务 ${si + 1}-${ti + 1}`,
          type,
          timeoutSecs: Number(t.timeoutSecs) || 300,
          retry: Number(t.retry) || 0,
          continueOnFail: !!t.continueOnFail,
          env,
          envNotes: notes,
        }
        // 只提交当前类型用得到的字段；后端也会按类型清理，避免切换类型后残留
        if (type === TASK_TYPE_SSH || type === TASK_TYPE_UPLOAD || type === TASK_TYPE_DOWNLOAD) {
          base.server = (t.server || '').trim()
        }
        if (isS3Task(type)) {
          base.s3 = (t.s3 || '').trim()
          base.localPath = (t.localPath || '').trim()
          base.remotePath = (t.remotePath || '').trim()
        }
        if (isDBTask(type)) {
          base.database = (t.database || '').trim()
          base.script = t.script || ''
          const ov = (t.outputVar || '').trim()
          if (ov && definedKeys.has(ov)) base.outputVar = ov
        }
        if (isCommandTask(type)) {
          base.script = t.script || ''
          base.workdir = (t.workdir || '').trim()
          const ov = (t.outputVar || '').trim()
          // 只能写入已定义的流水线变量，避免保存出孤儿键
          if (ov && definedKeys.has(ov)) base.outputVar = ov
        }
        if (type === TASK_TYPE_UPLOAD || type === TASK_TYPE_DOWNLOAD) {
          base.localPath = (t.localPath || '').trim()
          base.remotePath = (t.remotePath || '').trim()
        }
        if (type === TASK_TYPE_WAIT) {
          base.waitSecs = Number(t.waitSecs) || 0
        }
        if (type === TASK_TYPE_APPROVE) {
          base.message = (t.message || '').trim() || '请人工确认后继续'
          base.timeoutSecs = Number(t.timeoutSecs) || 1800
          const keys = (Array.isArray(t.promptVars) ? t.promptVars : [])
            .map((s) => String(s || '').trim())
            .filter((k) => k && definedKeys.has(k))
          if (keys.length) base.promptVars = keys
        }
        if (type === TASK_TYPE_HTTP) {
          base.url = (t.url || '').trim()
          base.method = (t.method || 'GET').toUpperCase()
          base.expectStatus = Number(t.expectStatus) || 200
          base.intervalSecs = Number(t.intervalSecs) || 3
        }
        return base
      }),
    })),
  }
}

export function stageTaskCount(p) {
  return (p?.stages || []).reduce((n, st) => n + (st.tasks?.length || 0), 0)
}

const STATUS_META = {
  pending: { label: '等待', type: 'info' },
  running: { label: '运行中', type: '' },
  waiting: { label: '待确认', type: 'warning' },
  success: { label: '成功', type: 'success' },
  failed: { label: '失败', type: 'danger' },
  cancelled: { label: '已取消', type: 'warning' },
  skipped: { label: '跳过', type: 'info' },
}

export function statusMeta(status) {
  return STATUS_META[status] || { label: status || '—', type: 'info' }
}

export function moveItem(arr, index, delta) {
  if (!Array.isArray(arr)) return false
  const to = index + delta
  if (to < 0 || to >= arr.length) return false
  const [item] = arr.splice(index, 1)
  arr.splice(to, 0, item)
  return true
}

export function formatDuration(ms) {
  if (!ms || ms < 0) return ''
  if (ms < 1000) return `${ms} ms`
  const s = ms / 1000
  if (s < 60) return `${s.toFixed(1)} s`
  const m = Math.floor(s / 60)
  return `${m}m ${Math.round(s % 60)}s`
}

/** 复制阶段：任务保留配置，节点 key 全部重新生成；envRows 需深拷贝，否则副本与原件共享数组 */
export function cloneStage(stage, _index = 0) {
  return {
    key: uid('s'),
    name: `${stage?.name || '阶段'} 副本`,
    mode: stage?.mode === 'serial' ? 'serial' : 'parallel',
    maxParallel: Number(stage?.maxParallel) || 0,
    ignoreFailure: !!stage?.ignoreFailure,
    tasks: (stage?.tasks || []).map((t) => ({
      ...t,
      key: uid('t'),
      envRows: (t.envRows || []).map((r) => ({ ...r })),
    })),
  }
}

/** 复制任务：用于阶段内快速铺开同类任务 */
export function cloneTask(task) {
  return {
    ...task,
    key: uid('t'),
    name: `${task?.name || '任务'} 副本`,
    envRows: (task?.envRows || []).map((r) => ({ ...r })),
  }
}

/** 拖拽任务：同阶段内移动会把目标下标按删除位置修正 */
export function moveTask(stages, fromSi, fromTi, toSi, toTi) {
  const from = stages?.[fromSi]?.tasks
  const to = stages?.[toSi]?.tasks
  if (!from || !to) return null
  if (fromTi < 0 || fromTi >= from.length) return null
  const [item] = from.splice(fromTi, 1)
  let at = toTi
  if (fromSi === toSi && fromTi < toTi) at -= 1
  at = Math.max(0, Math.min(at, to.length))
  to.splice(at, 0, item)
  return { si: toSi, ti: at }
}

/** 运行状态汇总：用于顶部状态条 */
export function runProgress(run) {
  if (!run?.stages?.length) return { done: 0, total: 0 }
  let done = 0
  let total = 0
  run.stages.forEach((st) => {
    ;(st.tasks || []).forEach((t) => {
      total += 1
      if (t.status && t.status !== 'pending' && t.status !== 'running') done += 1
    })
  })
  return { done, total }
}

/** 变更字段的中文名：环境变量按具体 key 展示，任务类型翻译成中文 */
export function changedFieldLabel(field) {
  const key = String(field?.key || '')
  if (key.startsWith('env:')) return `环境变量 ${key.slice(4)}`
  if (key === 'type') return `执行位置 ${taskTypeMeta(field.new || TASK_TYPE_SHELL).label}`
  return field?.label || key
}

/** 标记里的字段明细（缺失时返回空数组，模板里可直接遍历） */
export function markFields(mark) {
  return Array.isArray(mark?.fields) ? mark.fields : []
}
