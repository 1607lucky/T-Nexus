// 编辑器草稿 → YAML 文本。
//
// 用于「新建但还没保存」的流水线：这类流水线拿不到后端导出的 YAML，
// 只能由前端按同一份保存载荷自己拼一遍。
//
// 关键约束：拼出来的必须是**后端能原样读回**的形态——任务环境变量、备注、
// 脚本都带上，否则「导出 → 导入」会悄悄丢配置。
// 这里刻意保持与后端导出同构的裸值写法（不加引号），避免两处序列化风格漂移。

/**
 * 把保存载荷拼成 YAML 文本
 * @param {object} payload toSavePayload 的结果
 * @returns {string}
 */
export function draftYamlFromPayload(payload) {
  const lines = [
    `name: ${payload.name}`,
    `description: ${payload.description || ''}`,
    `enabled: ${payload.enabled}`,
    `allowAIRun: ${payload.allowAIRun}`,
  ]
  const vars = Object.entries(payload.variables || {})
  if (vars.length) {
    lines.push('variables:')
    vars.forEach(([k, v]) => lines.push(`  ${k}: ${v}`))
    const varNotes = Object.entries(payload.variableNotes || {})
    if (varNotes.length) {
      lines.push('variableNotes:')
      varNotes.forEach(([k, v]) => lines.push(`  ${k}: ${v}`))
    }
  } else {
    lines.push('variables: {}')
  }
  lines.push('stages:')
  ;(payload.stages || []).forEach((st) => {
    lines.push(`  - name: ${st.name}`)
    if (st.mode === 'serial') lines.push('    mode: serial')
    if (st.maxParallel) lines.push(`    maxParallel: ${st.maxParallel}`)
    if (st.ignoreFailure) lines.push('    ignoreFailure: true')
    lines.push('    tasks:')
    ;(st.tasks || []).forEach((t) => {
      lines.push(`      - name: ${t.name}`)
      lines.push(`        type: ${t.type}`)
      if (t.server) lines.push(`        server: ${t.server}`)
      if (t.workdir) lines.push(`        workdir: ${t.workdir}`)
      if (t.localPath) lines.push(`        localPath: ${t.localPath}`)
      if (t.remotePath) lines.push(`        remotePath: ${t.remotePath}`)
      if (t.waitSecs) lines.push(`        waitSecs: ${t.waitSecs}`)
      if (t.url) lines.push(`        url: ${t.url}`)
      if (t.method) lines.push(`        method: ${t.method}`)
      if (t.expectStatus) lines.push(`        expectStatus: ${t.expectStatus}`)
      if (t.intervalSecs) lines.push(`        intervalSecs: ${t.intervalSecs}`)
      if (t.retry) lines.push(`        retry: ${t.retry}`)
      if (t.continueOnFail) lines.push('        continueOnFail: true')
      lines.push(`        timeoutSecs: ${t.timeoutSecs}`)
      // 任务环境变量与备注要随 YAML 一起走，否则导出再导入会丢配置
      const envEntries = Object.entries(t.env || {})
      if (envEntries.length) {
        lines.push('        env:')
        envEntries.forEach(([k, v]) => lines.push(`          ${k}: ${v}`))
        const envNotes = Object.entries(t.envNotes || {})
        if (envNotes.length) {
          lines.push('        envNotes:')
          envNotes.forEach(([k, v]) => lines.push(`          ${k}: ${v}`))
        }
      }
      if (t.script) {
        lines.push('        script: |')
        String(t.script || '')
          .split('\n')
          .forEach((l) => lines.push(`          ${l}`))
      }
    })
  })
  return lines.join('\n')
}
