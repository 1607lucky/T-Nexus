// 任务面板的「字段规格表」：同一组路径字段在四种文件任务里只有文案不同。
//
// 之前 upload / download / s3_upload / s3_download 各写一份大段模板，
// 标签、占位符、帮助段落散在四处，改一句说明要翻四个地方。
// 这里把「哪个模式有哪些字段、怎么称呼、怎么解释」收敛成数据，
// 组件只按表渲染 —— 新增一种传输方式 = 加一条规格，不动模板。
//
// 帮助文本用反引号包住代码片段（如 `releases/`），由 splitCodeSpans 拆成
// 普通文字与代码两段，这样不必为了几处 <code> 把整段文案塞进 v-html。

/** 所有走「本机/远端路径」的传输模式 */
export const PATH_MODES = ['upload', 'download', 's3_upload', 's3_download']

const UPLOAD_DIR_HELP = '本机是目录时会在远端建同名目录并递归上传，文件则直接传成目标文件。'
const DOWNLOAD_DIR_HELP = '远端是目录时会递归拉取整棵目录树，文件则下载成单个文件。'

/** 模式 → 有序字段列表；key 是任务对象上的字段名 */
const PATH_FIELD_SPECS = {
  upload: [
    {
      key: 'localPath',
      label: '本机路径（源）',
      placeholder: '例如 ~/build/dist 或 ~/build/app.jar',
      help: [UPLOAD_DIR_HELP],
    },
    {
      key: 'remotePath',
      label: '远端路径（目标）',
      placeholder: '例如 /opt/app/dist',
      help: ['远端目录不存在会自动创建。', '目标文件已存在时直接覆盖，不做内容比对。'],
    },
  ],
  download: [
    {
      key: 'remotePath',
      label: '远端路径（源）',
      placeholder: '例如 /var/log/app/app.log',
      help: [DOWNLOAD_DIR_HELP],
    },
    {
      key: 'localPath',
      label: '本机路径（目标）',
      placeholder: '例如 ~/downloads',
      help: ['本机目录不存在会自动创建。', '同名文件已存在时直接覆盖，不做内容比对。'],
    },
  ],
  s3_upload: [
    {
      key: 'localPath',
      label: '本机路径（源）',
      placeholder: '例如 ~/dist/T-Nexus.dmg',
      help: ['本机是目录时按「前缀/相对路径」逐个上传。', '单次上限 2000 个文件 / 512 MiB，超出需先打包。'],
      helpWidth: 300,
    },
    {
      key: 'remotePath',
      label: '对象键（目标）',
      placeholder: '例如 releases/macos/v0.1.0/（空表示桶根）',
      help: [
        '本机是目录时，对象键为「该前缀/相对路径」。',
        '本机是单个文件时：留空或以 `/` 结尾会保留文件名（如 `releases/` → `releases/app.dmg`）；否则该值就是最终对象键，可用于改名。',
        '支持 `${VAR}`；S3 凭据保存在「S3 存储」，不会写进流水线定义。',
      ],
      helpWidth: 320,
    },
  ],
  s3_download: [
    {
      key: 'remotePath',
      label: '对象键（源）',
      placeholder: '例如 releases/macos/v0.1.0/，以 / 结尾按前缀批量下载',
      help: [
        '以 `/` 结尾时按前缀批量下载该目录下所有对象。',
        '否则下载单个对象。',
        '支持 `${VAR}`；S3 凭据保存在「S3 存储」，不会写进流水线定义。',
      ],
      helpWidth: 300,
    },
    {
      key: 'localPath',
      label: '本机路径（目标）',
      placeholder: '例如 ~/downloads',
      help: ['本机目录不存在会自动创建。', '下载单个对象且本机路径是目录时，用对象名作为文件名。'],
      helpWidth: 300,
    },
  ],
}

/**
 * 取某个传输模式的路径字段规格。
 * 未知模式返回空数组（调用方不渲染任何路径输入框），不猜默认值。
 * @param {string} mode 任务类型：upload / download / s3_upload / s3_download
 * @returns {Array<{key: string, label: string, placeholder: string, help: string[], helpWidth?: number}>} 有序字段
 */
export function pathFieldsFor(mode) {
  const spec = PATH_FIELD_SPECS[mode]
  return spec ? spec.map((f) => ({ helpWidth: 280, ...f })) : []
}

/**
 * 把带反引号的文案拆成文字段与代码段，供模板逐段渲染。
 * 未配对的反引号当作普通字符，避免把用户可见文案吞掉。
 * @param {string} text 原始文案
 * @returns {Array<{text: string, code: boolean}>} 依次排列的片段
 */
export function splitCodeSpans(text) {
  const src = String(text ?? '')
  if (!src) return []
  const parts = src.split('`')
  const out = []
  const hasUnclosed = parts.length % 2 === 0
  parts.forEach((part, i) => {
    // 最后一个奇数下标在未闭合时是普通文字（含那个落单的反引号），
    // 否则反引号不成对、不该把后半句变成代码样式
    const isCode = i % 2 === 1 && (!hasUnclosed || i < parts.length - 1)
    const value = isCode || !hasUnclosed || i !== parts.length - 1 ? part : `\`${part}`
    if (value) out.push({ text: value, code: isCode })
  })
  return out
}
