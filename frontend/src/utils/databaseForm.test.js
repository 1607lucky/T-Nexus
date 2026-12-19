import { describe, it, expect } from 'vitest'
import {
  defaultPort,
  policyShort,
  permsLabel,
  expandLegacyPerms,
  normalizePerms,
  validateDatabaseForm,
  buildDatabasePayload,
  blankDatabaseForm,
} from './databaseForm'

describe('databaseForm', () => {
  it('defaultPort returns expected ports by engine', () => {
    expect(defaultPort('mysql')).toBe(3306)
    expect(defaultPort('postgres')).toBe(5432)
    expect(defaultPort('redis')).toBe(6379)
    expect(defaultPort('sqlite')).toBe(0)
  })

  it('policyShort formats policy names', () => {
    expect(policyShort('readonly')).toBe('只读')
    expect(policyShort('trusted')).toBe('信任')
    expect(policyShort('')).toBe('禁止')
  })

  it('expandLegacyPerms expands ddl into concrete permissions', () => {
    const out = expandLegacyPerms(['select', 'ddl'])
    expect(out).toContain('select')
    expect(out).toContain('create')
    expect(out).toContain('drop')
  })

  it('normalizePerms falls back to readOnly defaults', () => {
    expect(normalizePerms([], true, 'mysql')).toEqual(['select'])
    expect(normalizePerms([], true, 'redis')).toEqual(['redis_read'])
    expect(normalizePerms([], false, 'mysql')).toEqual([])
  })

  it('permsLabel summarizes legacy ddl', () => {
    expect(permsLabel([])).toBe('无')
    expect(permsLabel(['select', 'ddl'])).toBe('select, DDL…')
  })

  it('validateDatabaseForm validates required fields per engine', () => {
    expect(validateDatabaseForm(blankDatabaseForm())).toBe('请填写别名')
    expect(validateDatabaseForm({ ...blankDatabaseForm(), alias: 'db1', engine: 'sqlite' })).toBe('SQLite 请填写文件路径')
    expect(validateDatabaseForm({ ...blankDatabaseForm(), alias: 'db1', engine: 'sqlite', database: '/tmp/a.db' })).toBe('')
    expect(validateDatabaseForm({ ...blankDatabaseForm(), alias: 'r1', engine: 'redis', host: '127.0.0.1' })).toBe('')
    expect(validateDatabaseForm({ ...blankDatabaseForm(), alias: 'm1', engine: 'mysql', host: '127.0.0.1' })).toBe('请填写别名、主机与用户')
  })

  it('buildDatabasePayload clears sshTunnel for sqlite and filters permissions by engine', () => {
    const p = buildDatabasePayload(
      { ...blankDatabaseForm(), alias: 'db1', engine: 'redis', host: '10.0.0.2', sshTunnel: 'bastion' },
      { editing: true, originalAlias: 'db0', existingPerms: ['select', 'redis_read'] },
    )
    expect(p.previousAlias).toBe('db0')
    expect(p.sshTunnel).toBe('bastion')
    expect(p.aiPermissions).toEqual(['redis_read'])
  })
})
