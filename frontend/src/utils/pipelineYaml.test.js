import { describe, expect, it } from 'vitest'
import { draftYamlFromPayload } from './pipelineYaml'

// 这份 YAML 是「新流水线导出」的唯一来源，后端要能原样读回，
// 所以断言到具体行，而不是只断言「包含 name」。

const payload = (over = {}) => ({
  name: '发布',
  description: '',
  enabled: true,
  allowAIRun: false,
  variables: {},
  variableNotes: {},
  stages: [],
  ...over,
})

describe('draftYamlFromPayload', () => {
  it('头部四项固定输出，空变量写成 {}', () => {
    expect(draftYamlFromPayload(payload())).toBe(
      ['name: 发布', 'description: ', 'enabled: true', 'allowAIRun: false', 'variables: {}', 'stages:'].join('\n'),
    )
  })

  it('变量与备注都带上', () => {
    const out = draftYamlFromPayload(
      payload({ variables: { VER: '1.2.3' }, variableNotes: { VER: '本次版本' } }),
    )
    expect(out).toContain('variables:\n  VER: 1.2.3')
    expect(out).toContain('variableNotes:\n  VER: 本次版本')
  })

  it('阶段开关只在为真时输出', () => {
    const out = draftYamlFromPayload(
      payload({
        stages: [
          { name: '构建', mode: 'serial', maxParallel: 0, ignoreFailure: false, tasks: [] },
          { name: '部署', mode: 'parallel', maxParallel: 3, ignoreFailure: true, tasks: [] },
        ],
      }),
    )
    expect(out).toContain('  - name: 构建\n    mode: serial\n    tasks:')
    expect(out).toContain('  - name: 部署\n    maxParallel: 3\n    ignoreFailure: true\n    tasks:')
  })

  it('任务字段按需输出，脚本走块标量', () => {
    const out = draftYamlFromPayload(
      payload({
        stages: [
          {
            name: '构建',
            tasks: [
              {
                name: 'build',
                type: 'shell',
                timeoutSecs: 300,
                retry: 0,
                env: { A: '1' },
                envNotes: { A: '说明' },
                script: 'echo 1\necho 2',
              },
            ],
          },
        ],
      }),
    )
    expect(out).toContain('      - name: build\n        type: shell\n')
    expect(out).toContain('        timeoutSecs: 300')
    expect(out).not.toContain('retry:')
    expect(out).toContain('        env:\n          A: 1')
    expect(out).toContain('        envNotes:\n          A: 说明')
    expect(out).toContain('        script: |\n          echo 1\n          echo 2')
  })

  it('等待 / 检查类任务的专属字段', () => {
    const out = draftYamlFromPayload(
      payload({
        stages: [
          {
            name: 's',
            tasks: [
              { name: 'w', type: 'wait', waitSecs: 10, timeoutSecs: 300 },
              {
                name: 'h',
                type: 'http',
                url: 'https://x/y',
                method: 'GET',
                expectStatus: 200,
                intervalSecs: 3,
                timeoutSecs: 300,
              },
            ],
          },
        ],
      }),
    )
    expect(out).toContain('        waitSecs: 10')
    expect(out).toContain('        url: https://x/y')
    expect(out).toContain('        method: GET')
    expect(out).toContain('        expectStatus: 200')
    expect(out).toContain('        intervalSecs: 3')
  })
})
