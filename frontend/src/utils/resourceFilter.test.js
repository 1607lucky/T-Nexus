import { describe, it, expect } from 'vitest'
import { filterServers, filterDatabases, filterVaultItems, vaultPlaceholder } from './resourceFilter'

describe('resourceFilter', () => {
  it('filterServers filters by keyword, jumpHost, and policy', () => {
    const list = [
      { alias: 'prod-web', host: '10.0.1.2', user: 'root', jumpHost: 'bastion', aiPolicy: 'approval' },
      { alias: 'dev-box', host: '192.168.1.9', user: 'ubuntu', aiPolicy: 'trusted' },
    ]
    expect(filterServers(list, { query: 'bastion' })).toHaveLength(1)
    expect(filterServers(list, { policy: 'trusted' }).map((x) => x.alias)).toEqual(['dev-box'])
    expect(filterServers(list, { query: 'prod', policy: 'trusted' })).toHaveLength(0)
  })

  it('filterDatabases filters by keyword, engine, sshTunnel, and policy', () => {
    const list = [
      { alias: 'orders', engine: 'mysql', host: '10.0.0.5', sshTunnel: 'bastion', aiPolicy: 'readonly' },
      { alias: 'cache', engine: 'redis', host: '10.0.0.8', aiPolicy: 'approval' },
    ]
    expect(filterDatabases(list, { engine: 'redis' }).map((x) => x.alias)).toEqual(['cache'])
    expect(filterDatabases(list, { query: 'bastion' }).map((x) => x.alias)).toEqual(['orders'])
    expect(filterDatabases(list, { policy: 'readonly' })).toHaveLength(1)
  })

  it('filterVaultItems filters by keyword and server/shared scope', () => {
    const list = [
      { id: 'vs_1', label: 'MySQL Root', kind: 'mysql_conn', serverAlias: 'prod', notes: '主库' },
      { id: 'vs_2', label: 'Stripe Key', kind: 'token', serverAlias: '', notes: '共用' },
    ]
    expect(filterVaultItems(list, { server: '__shared__' }).map((x) => x.id)).toEqual(['vs_2'])
    expect(filterVaultItems(list, { server: 'prod' }).map((x) => x.id)).toEqual(['vs_1'])
    expect(filterVaultItems(list, { query: 'stripe' }).map((x) => x.id)).toEqual(['vs_2'])
  })

  it('vaultPlaceholder builds expected template string', () => {
    expect(vaultPlaceholder({ id: 'vs_abc', secretFields: ['password'] })).toBe('{{vault:vs_abc}}')
    expect(vaultPlaceholder({ id: 'vs_abc', secretFields: ['token', 'secret'] })).toBe('{{vault:vs_abc.token}}')
    expect(vaultPlaceholder({})).toBe('')
  })
})
