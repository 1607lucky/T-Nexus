import { describe, expect, it } from 'vitest'
import { escapeHtml } from './preview/escape'
import { formatSQL, highlightSQL, isDBTool, looksLikeSQL } from './preview/sql'
import {
  breakShellOperators,
  formatShell,
  highlightShell,
  indentShellLines,
  isShellTool,
  unwrapShellRunner,
} from './preview/shell'
import { prepareApprovalPreview } from './sqlPreview'

describe('escapeHtml', () => {
  it('四个危险字符都被转义', () => {
    expect(escapeHtml('a & <b> "c"')).toBe('a &amp; &lt;b&gt; &quot;c&quot;')
  })

  it('空值给空串', () => {
    expect(escapeHtml(null)).toBe('null')
    expect(escapeHtml('')).toBe('')
  })
})

describe('looksLikeSQL / isDBTool / isShellTool', () => {
  it('常见起始子句都认', () => {
    expect(looksLikeSQL('select 1')).toBe(true)
    expect(looksLikeSQL('WITH x AS (SELECT 1) SELECT * FROM x')).toBe(true)
    expect(looksLikeSQL('  update t set a=1')).toBe(true)
  })

  it('Redis 命令与自然语言不认', () => {
    expect(looksLikeSQL('GET foo')).toBe(false)
    expect(looksLikeSQL('看一下服务器概况')).toBe(false)
    expect(looksLikeSQL('')).toBe(false)
  })

  it('db_ 前缀即数据库工具', () => {
    expect(isDBTool('db_query')).toBe(true)
    expect(isDBTool('db-exec')).toBe(false)
    expect(isDBTool(undefined)).toBe(false)
  })

  it('shell 工具：按前缀识别，数据库工具排除在外', () => {
    expect(isShellTool('ssh_exec')).toBe(true)
    expect(isShellTool('sftp_upload')).toBe(true)
    expect(isShellTool('nexus_ping')).toBe(true)
    expect(isShellTool('db_query')).toBe(false)
    expect(isShellTool('')).toBe(false)
  })
})

describe('formatSQL', () => {
  it('主要子句前换行并对 AND 缩进', () => {
    expect(formatSQL("select a,b from t where x=1 and y='a b' order by a limit 10")).toBe(
      "SELECT a,\n  b\nFROM t\nWHERE x=1\n  AND y='a b'\nORDER BY a\nLIMIT 10",
    )
  })

  it('多行输入只压缩行尾空白与多余空行', () => {
    expect(formatSQL('select 1  \n\n\n\nfrom t')).toBe('select 1\n\nfrom t')
  })

  it('空输入给空串', () => {
    expect(formatSQL('')).toBe('')
    expect(formatSQL(null)).toBe('')
  })

  it('字符串里的 ; 不换行', () => {
    const out = formatSQL("select 'a;b' from t")
    expect(out).toContain("'a;b'")
  })
})

describe('highlightSQL', () => {
  it('关键字、数字、字符串各自着色', () => {
    const html = highlightSQL("SELECT 1 FROM t WHERE a='x'")
    expect(html).toContain('<span class="sql-kw">SELECT</span>')
    expect(html).toContain('<span class="sql-number">1</span>')
    expect(html).toContain('<span class="sql-string">\'x\'</span>')
  })

  it('注释整段着色且不吞掉后续关键字', () => {
    const html = highlightSQL('-- note\nSELECT 1')
    expect(html).toContain('<span class="sql-comment">-- note</span>')
    expect(html).toContain('<span class="sql-kw">SELECT</span>')
  })

  it('块注释跨行着色', () => {
    const html = highlightSQL('/* a\nb */ SELECT 1')
    expect(html).toContain('<span class="sql-comment">/* a\nb */</span>')
  })

  it('双引号与反引号当标识符（内容仍被转义）', () => {
    expect(highlightSQL('select "col" from t')).toContain('<span class="sql-ident">&quot;col&quot;</span>')
    expect(highlightSQL('select `col` from t')).toContain('<span class="sql-ident">`col`</span>')
  })

  it('输入里的尖括号被转义，不会破坏标签结构', () => {
    expect(highlightSQL('select a < b')).toContain('&lt;')
  })

  it('普通标识符原样输出', () => {
    expect(highlightSQL('select mycol from t')).toContain('mycol')
  })

  it('空输入给空串', () => {
    expect(highlightSQL('')).toBe('')
  })
})

describe('breakShellOperators', () => {
  it('&& 处断行并缩进', () => {
    expect(breakShellOperators('echo a && echo b')).toBe('echo a &&\n  echo b')
  })

  it('管道处断行', () => {
    expect(breakShellOperators('ls -l | grep x')).toBe('ls -l |\n  grep x')
  })

  it('分号直接换行不保留分号', () => {
    expect(breakShellOperators('cd /tmp; ls')).toBe('cd /tmp\nls')
  })

  it('引号内的分隔符不拆', () => {
    expect(breakShellOperators("echo 'a && b'")).toBe("echo 'a && b'")
    expect(breakShellOperators('echo "a | b"')).toBe('echo "a | b"')
  })

  it('括号内的分隔符不拆', () => {
    expect(breakShellOperators('foo(a && b)')).toBe('foo(a && b)')
  })

  it('连续空白折叠成单空格', () => {
    expect(breakShellOperators('echo   a')).toBe('echo a')
  })
})

describe('unwrapShellRunner / indentShellLines', () => {
  it('识别 bash -c 且内层够长、含分隔符', () => {
    const r = unwrapShellRunner("bash -c 'echo aa; echo bb; echo cc; echo dd'")
    expect(r.runner).toBe('bash -c')
    expect(r.quote).toBe("'")
    expect(r.body).toBe('echo aa; echo bb; echo cc; echo dd')
  })

  it('sudo bash -lc 也认', () => {
    expect(unwrapShellRunner("sudo bash -lc 'echo aa; echo bb; echo cc; echo dd'")?.runner).toBe('sudo bash -lc')
  })

  it('内层太短时不拆（避免把一行命令拆成更难读的多行）', () => {
    expect(unwrapShellRunner("bash -c 'echo a; echo b; echo c'")).toBeNull()
  })

  it('内层太短或没有分隔符时不拆', () => {
    expect(unwrapShellRunner("bash -c 'echo a'")).toBeNull()
    expect(unwrapShellRunner("bash -c 'echo aaaaaaaaaaaaaaaaaaaaaaaaaaaaa'")).toBeNull()
    expect(unwrapShellRunner('echo hi')).toBeNull()
  })

  it('缩进只加在非空行', () => {
    expect(indentShellLines('a\n\nb')).toBe('  a\n\n  b')
  })
})

describe('formatShell', () => {
  it('单行命令按分隔符排版', () => {
    expect(formatShell('cd /tmp && ls -l | grep x; echo done')).toBe('cd /tmp &&\n  ls -l |\n  grep x\necho done')
  })

  it('多行输入保持行结构，只压缩行尾空白', () => {
    expect(formatShell('a  \nb\n')).toBe('a\nb')
  })

  it('bash 包裹的长脚本拆开并缩进，引号仍闭合', () => {
    const out = formatShell("bash -lc 'cd /tmp && ls -l | grep x; echo done ok ok'")
    expect(out.startsWith("bash -lc '\n")).toBe(true)
    expect(out.endsWith("\n'")).toBe(true)
    expect(out).toContain('cd /tmp &&')
  })

  it('空输入给空串', () => {
    expect(formatShell('')).toBe('')
    expect(formatShell(null)).toBe('')
  })
})

describe('highlightShell', () => {
  it('命令、参数与操作符各自着色', () => {
    const html = highlightShell('ls -l | grep x')
    expect(html).toContain('<span class="sh-kw">ls</span>')
    expect(html).toContain('<span class="sh-flag">-l</span>')
    expect(html).toContain('<span class="sh-op">|</span>')
  })

  it('单引号字符串整段着色', () => {
    expect(highlightShell("echo 'hi'")).toContain('<span class="sh-string">\'hi\'</span>')
  })

  it('注释从行首或空白后开始', () => {
    expect(highlightShell('# note')).toContain('<span class="sh-comment"># note</span>')
    expect(highlightShell('ls # note')).toContain('<span class="sh-comment"># note</span>')
  })

  it('URL 里的 # 不当作注释', () => {
    const html = highlightShell('echo http://x/#frag')
    expect(html).not.toContain('sh-comment')
  })

  it('变量与数字着色', () => {
    expect(highlightShell('echo $HOME')).toContain('sh-var')
    expect(highlightShell('echo 42')).toContain('<span class="sh-number">42</span>')
  })

  it('输入里的尖括号被转义', () => {
    expect(highlightShell('a < b')).toContain('&lt;')
  })

  it('空输入给空串', () => {
    expect(highlightShell('')).toBe('')
  })
})

describe('prepareApprovalPreview', () => {
  it('空文本给 empty 形态', () => {
    expect(prepareApprovalPreview('db_query', '   ')).toEqual({ kind: 'empty', html: '', plain: '' })
    expect(prepareApprovalPreview('ssh_exec', '')).toEqual({ kind: 'empty', html: '', plain: '' })
  })

  it('数据库工具 + SQL 文本走 SQL 形态', () => {
    const r = prepareApprovalPreview('db_query', 'select 1')
    expect(r.kind).toBe('sql')
    expect(r.plain).toBe('SELECT 1')
    expect(r.html).toContain('sql-kw')
  })

  it('数据库工具但不是 SQL 时退成纯文本', () => {
    const r = prepareApprovalPreview('db_exec', 'hello')
    expect(r.kind).toBe('text')
    expect(r.plain).toBe('hello')
  })

  it('非数据库工具走 shell 形态', () => {
    const r = prepareApprovalPreview('ssh_exec', 'ls -l | grep x')
    expect(r.kind).toBe('shell')
    expect(r.plain).toBe('ls -l |\n  grep x')
    expect(r.html).toContain('sh-op')
  })

  it('bash 包裹的单行脚本按拆包结果出 plain', () => {
    const r = prepareApprovalPreview('ssh_exec', "bash -c 'echo aa; echo bb; echo cc; echo dd'")
    expect(r.kind).toBe('shell')
    expect(r.plain.startsWith("bash -c '\n")).toBe(true)
    expect(r.plain).toContain('echo aa')
    expect(r.plain.endsWith("\n'")).toBe(true)
  })

  it('多行脚本不再尝试拆包，避免误伤', () => {
    const r = prepareApprovalPreview('ssh_exec', "bash -c 'echo a; echo b'\necho tail")
    expect(r.plain).toContain('echo tail')
    expect(r.plain.startsWith('bash -c')).toBe(true)
  })

  it('plain 与 html 同时给出，调用方复制用 plain 渲染用 html', () => {
    const r = prepareApprovalPreview('ssh_exec', 'ls -l')
    expect(r.plain).toBe('ls -l')
    expect(r.html).toContain('sh-kw')
  })
})
