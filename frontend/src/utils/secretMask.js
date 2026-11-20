/** 已保存密文在表单里的展示掩码（绝不回传真实值） */
export const SECRET_MASK = '********'

/** 打开编辑时：已存则显示掩码，未存保持空 */
export function displaySecret(hasSaved) {
  return hasSaved ? SECRET_MASK : ''
}

/** 提交保存：掩码或空 → 不改动已存密文；其它 → 新明文 */
export function secretForSave(value) {
  const v = String(value ?? '')
  if (!v || v === SECRET_MASK) return ''
  return v
}

/** 聚焦时清掉掩码，方便直接输入新值 */
export function onSecretFocus(model, key) {
  if (model?.[key] === SECRET_MASK) model[key] = ''
}

/** 失焦且未输入时，已存密文恢复掩码，避免看起来像「空」 */
export function onSecretBlur(model, key, hasSaved) {
  if (!hasSaved) return
  if (!String(model?.[key] ?? '').trim()) model[key] = SECRET_MASK
}
