// 把后端/系统错误翻成一句人话，同时保留原始错误供排查。
// 后端已经用 [denied]/[blocked]/[timeout] 等前缀返回中文原因，这里主要处理
// 网络、SSH、S3、本机命令这类英文技术错误，避免界面直接甩出原始异常。

const PREFIX = /^\[(denied|blocked|approval|cancelled|timeout|notfound)\]\s*/i

// Wails / RPC 会把后端错误再包一层，这层壳对使用者没有意义
const WRAPPERS = [
  /^error invoking remote method '[^']*':\s*/i,
  /^error:\s*/i,
  /^rpc error: code = \w+ desc = /i,
]

const TECHNICAL = [
  [/context deadline exceeded|i\/o timeout|timed out|timeout/i, '连接超时：网络不通、对端无响应，或被防火墙拦截'],
  [/connection refused/i, '目标拒绝连接：端口未开放或服务未启动'],
  [
    /no such host|nodename nor servname|name or service not known|temporary failure in name resolution/i,
    '域名解析失败：主机名写错或 DNS 不可用',
  ],
  [
    /connection reset by peer|broken pipe|unexpected EOF|network is unreachable|no route to host/i,
    '网络中断：连接被对端重置或路由不可达',
  ],
  [/host key verification failed/i, '主机指纹校验失败：目标可能换了机器，确认无误后重新信任'],
  [
    /unable to authenticate|all configured authentication methods failed|permission denied \(publickey/i,
    '认证失败：用户名、密码或私钥不匹配',
  ],
  [/permission denied/i, '权限不足：当前用户无权访问该文件或执行该命令'],
  [/no space left on device/i, '磁盘空间不足，请先清理后再试'],
  [/read-only file system/i, '文件系统只读，无法写入'],
  [/command not found|not recognized as an internal or external command/i, '命令不存在：检查拼写或 PATH 配置'],
  [/\boom\b|out of memory|signal: killed/i, '进程被系统终止：可能内存不足或超时'],
  [/certificate|x509|tls handshake/i, '证书校验失败：检查证书是否过期或域名是否匹配'],
  [/凭据库已锁定|vault is locked/i, '凭据库已锁定：请先解锁后再试'],
  [/NoSuchBucket/i, '存储桶不存在：检查桶名与区域'],
  [/AccessDenied/i, 'S3 拒绝访问：检查密钥权限或桶策略'],
  [/SignatureDoesNotMatch/i, '签名不匹配：密钥错误或系统时间偏差过大'],
  [/InvalidAccessKeyId/i, 'Access Key 不存在：检查密钥配置'],
  [/RequestTimeTooSkewed/i, '系统时间与服务器偏差过大，请校准时间'],
  [/SSH 连接失败|ssh: handshake failed/i, 'SSH 握手失败：目标可能不是 SSH 服务，或端口/协议不匹配'],
  [/exit status (\d+)/i, (m) => `命令执行失败（退出码 ${m[1]}）`],
]

// strip 去掉外包层，返回干净的原始信息
function strip(text) {
  let out = text
  for (let i = 0; i < 4; i++) {
    let changed = false
    for (const re of WRAPPERS) {
      if (re.test(out)) {
        out = out.replace(re, '').trim()
        changed = true
      }
    }
    if (!changed) break
  }
  return out
}

// parseError 返回 { text, raw }：text 用于界面提示，raw 保留原始错误供排查
// fallback 是这次操作的名称（如「保存失败」），只在拿不到有效原因时用于兜底
export function parseError(input, fallback = '') {
  const raw = typeof input === 'string' ? input : input?.message || String(input ?? '')
  const label = fallback || '操作失败'
  const text = strip(raw.trim())
  if (!text) return { text: `${label}，请重试`, raw: '' }

  // 后端错误前缀先剥掉：中括号前缀对使用者没有意义
  const prefixed = PREFIX.exec(text)
  if (prefixed) {
    const body = text.slice(prefixed[0].length).trim()
    return body ? { text: body, raw: text } : { text: `${label}，请重试`, raw: text }
  }
  for (const [re, msg] of TECHNICAL) {
    const hit = re.exec(text)
    if (hit) {
      return { text: typeof msg === 'function' ? msg(hit) : msg, raw: text }
    }
  }
  // 已经是中文（后端/系统给出的可读信息）就原样展示
  if (/[\u4e00-\u9fff]/.test(text)) return { text, raw: text }
  return { text: `${label}：${text}`, raw: text }
}

// friendlyError 只取一句给人看的话
export function friendlyError(input, fallback = '') {
  return parseError(input, fallback).text
}
