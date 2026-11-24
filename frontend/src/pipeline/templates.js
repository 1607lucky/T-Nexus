/** 内置流水线模板（前端落盘，经 SavePipeline 创建） */

export const PIPELINE_TEMPLATES = [
  {
    id: 'readonly-fleet',
    name: '多机只读巡检',
    desc: '对本机先做占位探测；把任务目标改成真实服务器别名后即可巡检。',
    stages: [
      {
        name: '本机探测',
        mode: 'parallel',
        tasks: [
          {
            name: '本机信息',
            type: 'shell',
            script: 'uname -a 2>/dev/null || ver',
            timeoutSecs: 30,
          },
          {
            name: '磁盘概览',
            type: 'shell',
            script: 'df -h 2>/dev/null | head -20 || echo skip',
            timeoutSecs: 30,
          },
        ],
      },
      {
        name: '说明',
        mode: 'serial',
        tasks: [
          {
            name: '下一步',
            type: 'shell',
            script:
              'echo "请把阶段任务改为 ssh 类型，并填写服务器别名；也可用 MCP 只读工具做巡检。"',
            timeoutSecs: 15,
          },
        ],
      },
    ],
  },
  {
    id: 'release-preflight',
    name: '发布前预检',
    desc: '本地检查清单提醒；正式发布前请替换为真实预检脚本或 MCP 预检。',
    stages: [
      {
        name: '预检清单',
        mode: 'serial',
        tasks: [
          {
            name: '打印检查项',
            type: 'shell',
            script: [
              'echo "1. 流水线变量与目标别名是否齐全"',
              'echo "2. 最近失败运行是否已消除"',
              'echo "3. 人工卡点值班是否在场"',
              'echo "4. 回滚产物 / 配置快照是否就绪"',
              'echo "预检通过后再人工开启「允许 AI 运行」并触发正式流水线"',
            ].join('\n'),
            timeoutSecs: 30,
          },
        ],
      },
    ],
  },
  {
    id: 'gated-change',
    name: '带人工卡点的变更',
    desc: '执行前强制人工确认，适合改动型操作。',
    stages: [
      {
        name: '人工确认',
        mode: 'serial',
        tasks: [
          {
            name: '放行卡点',
            type: 'approve',
            message: '确认目标环境与回滚方案后继续',
            timeoutSecs: 600,
          },
        ],
      },
      {
        name: '执行变更',
        mode: 'serial',
        tasks: [
          {
            name: '占位脚本',
            type: 'shell',
            script: 'echo "将此处替换为真实变更命令或远程任务"',
            timeoutSecs: 60,
          },
        ],
      },
    ],
  },
]

export function templateToPipeline(tpl) {
  return {
    id: '',
    name: tpl.name,
    description: tpl.desc,
    enabled: true,
    allowAIRun: false,
    variables: {},
    variableNotes: {},
    stages: JSON.parse(JSON.stringify(tpl.stages)),
  }
}
