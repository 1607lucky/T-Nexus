<template>
  <aside class="pl-inspector">
    <header class="pl-inspector-head">
      <div class="pl-inspector-title">
        <el-icon :size="13">
          <Setting v-if="kind === 'pipeline'" />
          <Files v-else-if="kind === 'stage'" />
          <Monitor v-else-if="task && task.type === 'shell'" />
          <Cloudy v-else-if="isS3Task(task?.type)" />
          <Link v-else />
        </el-icon>
        <span>{{ headTitle }}</span>
      </div>
      <button type="button" class="pl-icon-btn" title="收起" @click="$emit('close')">
        <el-icon :size="13"><Close /></el-icon>
      </button>
    </header>

    <div class="pl-inspector-body">
      <template v-if="kind === 'pipeline'">
        <label class="pl-field">
          <span class="pl-label">流水线名称</span>
          <el-input v-model="model.name" size="small" :disabled="readonly" maxlength="80" show-word-limit />
        </label>
        <label class="pl-field">
          <span class="pl-label">说明</span>
          <el-input
            v-model="model.description"
            type="textarea"
            :rows="2"
            size="small"
            :disabled="readonly"
            placeholder="这条流水线做什么（可选）"
          />
        </label>
        <div class="pl-field pl-row-field">
          <span class="pl-label">启用</span>
          <el-switch v-model="model.enabled" size="small" :disabled="readonly" inline-prompt active-text="启用" inactive-text="停用" />
        </div>
        <div class="pl-field pl-row-field">
          <span class="pl-label pl-with-help">
            允许 AI 运行
            <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
              <template #reference>
                <button type="button" class="pl-help-btn" title="怎么用">?</button>
              </template>
              <div class="pl-help-body">
                <p>关闭时 AI 不能运行这条流水线，只能由人在界面点「运行」。</p>
                <p>开启后 AI 发起「运行」不再走人工审批，也不受服务器安全档位影响；保存 / 删除流水线仍须人工审批。</p>
                <p>AI 用 <code>save_pipeline</code> 改过这条流水线后，本开关会自动关闭，需要人重新确认开启。</p>
              </div>
            </el-popover>
          </span>
          <el-switch
            v-model="model.allowAIRun"
            size="small"
            :disabled="readonly"
            inline-prompt
            active-text="允许"
            inactive-text="禁止"
          />
        </div>

        <div class="pl-divider" />

        <div class="pl-section-head">
          <span class="pl-label pl-with-help">
            环境变量
            <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
              <template #reference>
                <button type="button" class="pl-help-btn" title="怎么用">?</button>
              </template>
              <div class="pl-help-body">
                <p><b>作用范围</b>：整条流水线的所有任务都能用，任务环境变量同名时以任务为准。</p>
                <p><b>怎么引用</b>：脚本里写 <code>${KEY}</code>，例如 <code>${APP_DIR}</code>。未定义时会回落到系统环境变量。</p>
                <p><b>凭据</b>：密码/密钥用 <code>&#123;&#123;vault:id&#125;&#125;</code> 引用凭据库，执行时本机解密、输出自动脱敏。</p>
                <p><b>备注</b>：只用于说明用途，不会传给脚本。</p>
              </div>
            </el-popover>
          </span>
          <el-button v-if="!readonly" link size="small" type="primary" @click="addVariable">+ 新增</el-button>
        </div>
        <div v-if="model.variables.length" class="pl-vars">
          <div v-for="(v, i) in model.variables" :key="i" class="pl-var-block">
            <div class="pl-var-row">
              <el-input
                v-model="v.key"
                size="small"
                placeholder="KEY"
                :class="{ 'pl-input-invalid': !VAR_KEY_RE.test(String(v.key || '').trim()) }"
                :disabled="readonly"
              />
              <el-input v-model="v.value" size="small" placeholder="值" :disabled="readonly" />
              <button v-if="!readonly" type="button" class="pl-icon-btn" title="删除变量" @click="model.variables.splice(i, 1)">
                <el-icon :size="12"><Delete /></el-icon>
              </button>
            </div>
            <el-input
              v-model="v.note"
              size="small"
              class="pl-var-note"
              maxlength="200"
              placeholder="备注（可选）：这个变量是干什么的"
              :disabled="readonly"
            />
          </div>
        </div>
        <p v-else class="pl-tip">
          还没有流水线变量。值几乎不变、多个任务共用的参数放这里（如 <code>APP_DIR</code>），
          脚本里用 <code>${APP_DIR}</code> 引用即可。
        </p>
        <p v-if="variableIssue" class="pl-inline-warn">
          <el-icon :size="12"><WarningFilled /></el-icon>
          <span>{{ variableIssue }}</span>
        </p>

        <div class="pl-divider" />
        <div class="pl-summary">
          <div><span>{{ model.stages.length }}</span> 个阶段</div>
          <div><span>{{ taskTotal }}</span> 个任务</div>
        </div>
      </template>

      <template v-else-if="kind === 'stage' && stage">
        <label class="pl-field">
          <span class="pl-label">阶段名称</span>
          <el-input v-model="stage.name" size="small" :disabled="readonly" maxlength="40" />
        </label>
        <div class="pl-field pl-row-field">
          <span class="pl-label">执行方式</span>
          <el-radio-group v-model="stage.mode" size="small" :disabled="readonly">
            <el-radio-button label="parallel">并行</el-radio-button>
            <el-radio-button label="serial">顺序</el-radio-button>
          </el-radio-group>
        </div>
        <div v-if="stage.mode !== 'serial' && stage.tasks.length > 1" class="pl-field pl-row-field">
          <span class="pl-label pl-with-help">
            并发上限
            <el-popover placement="left-start" trigger="click" :width="260" popper-class="pl-help-pop">
              <template #reference>
                <button type="button" class="pl-help-btn" title="怎么用">?</button>
              </template>
              <div class="pl-help-body">
                <p>限制本阶段同时在跑的任务数（最多 8）。</p>
                <p>填 0 表示不限制：所有任务一起启动。远端主机受不住大量并发时调小它。</p>
              </div>
            </el-popover>
          </span>
          <el-input-number v-model="stage.maxParallel" size="small" :min="0" :max="8" :disabled="readonly" controls-position="right" />
        </div>
        <div class="pl-field pl-row-field">
          <span class="pl-label pl-with-help">
            失败后继续
            <el-popover placement="left-start" trigger="click" :width="280" popper-class="pl-help-pop">
              <template #reference>
                <button type="button" class="pl-help-btn" title="怎么用">?</button>
              </template>
              <div class="pl-help-body">
                <p>默认关闭：本阶段任一任务失败（且未勾选任务级「失败继续」）就中断整次运行。</p>
                <p>开启后本阶段失败只记录，后续阶段照常执行；整次运行最终仍会标为失败。</p>
              </div>
            </el-popover>
          </span>
          <el-switch v-model="stage.ignoreFailure" size="small" :disabled="readonly" />
        </div>
        <p class="pl-hint">阶段之间按顺序执行；{{ stage.mode === 'serial' ? '阶段内任务按列表顺序逐个执行，失败后剩余任务跳过。' : `阶段内 ${stage.tasks.length} 个任务并行运行，任一失败（未勾选「失败继续」）会中断后续阶段。` }}</p>

        <div class="pl-divider" />
        <div class="pl-section-head">
          <span class="pl-label">阶段内任务</span>
        </div>
        <button
          v-for="(t, ti) in stage.tasks"
          :key="t.key"
          type="button"
          class="pl-task-link"
          @click="$emit('select', { kind: 'task', si: selected.si, ti })"
        >
          <span class="pl-task-dot" :class="`t-${t.type}`" />
          <span class="pl-task-link-name">{{ t.name || '未命名任务' }}</span>
          <span class="pl-task-link-type">{{ taskTypeMeta(t.type).short }}</span>
        </button>

        <div v-if="!readonly" class="pl-footer-actions">
          <el-button size="small" type="danger" plain :disabled="model.stages.length <= 1" @click="$emit('remove-stage', selected.si)">
            删除阶段
          </el-button>
        </div>
      </template>

      <template v-else-if="kind === 'task' && task">
        <div v-if="taskRun" class="pl-run-strip" :class="taskRun.status">
          <el-tag size="small" :type="statusMeta(taskRun.status).type" effect="light">
            {{ statusMeta(taskRun.status).label }}
          </el-tag>
          <span v-if="taskRun.durationMs" class="pl-run-strip-meta">{{ formatDuration(taskRun.durationMs) }}</span>
          <span v-if="taskRun.exitCode" class="pl-run-strip-meta">退出码 {{ taskRun.exitCode }}</span>
          <span class="pl-run-strip-spacer" />
          <el-button link size="small" type="primary" @click="$emit('open-output', { si: selected.si, ti: selected.ti })">
            查看输出
          </el-button>
        </div>
        <p v-if="taskRun?.error" class="pl-run-strip-error" :title="taskRun.error">
          {{ friendlyError(taskRun.error) }}
        </p>

        <label class="pl-field">
          <span class="pl-label">任务名称</span>
          <el-input v-model="task.name" size="small" :disabled="readonly" maxlength="40" />
        </label>

        <div class="pl-field">
          <span class="pl-label pl-with-help">
            任务类型
            <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
              <template #reference>
                <button type="button" class="pl-help-btn" title="任务类型说明">?</button>
              </template>
              <div class="pl-help-body">
                <p><b>本机脚本</b>：在 T-Nexus 所在机器执行命令，适合构建、打包、清理本地目录。</p>
                <p><b>远程脚本</b>：通过 SSH 在服务器执行命令，适合重启服务、清理日志。</p>
                <p><b>上传 / 下载</b>：SFTP 传文件或整个目录，目录递归处理。上传单次限 2000 个文件 / 512 MiB。</p>
                <p><b>等待</b>：等若干秒，给服务留启动时间，可被取消。</p>
                <p><b>HTTP 检查</b>：请求 URL 校验状态码，配合失败重试可做发布后探活。</p>
                <p><b>S3 上传 / 下载</b>：对接「S3 存储」里配置的桶（阿里云 OSS、MinIO、AWS 等），目录按前缀递归处理。</p>
                <p>所有路径、URL、脚本都支持 <code>${VAR}</code> 和 <code>&#123;&#123;vault:id&#125;&#125;</code>。</p>
              </div>
            </el-popover>
          </span>
          <el-select
            v-model="task.type"
            size="small"
            :disabled="readonly"
            style="width: 100%"
            @change="onTypeChange"
          >
            <el-option
              v-for="tt in TASK_TYPES"
              :key="tt.value"
              :label="tt.label"
              :value="tt.value"
            />
          </el-select>
          <p class="pl-tip">{{ taskTypeMeta(task.type).hint }}</p>
        </div>

        <label v-if="isServerTask(task.type)" class="pl-field">
          <span class="pl-label">目标服务器</span>
          <el-select
            v-model="task.server"
            size="small"
            filterable
            placeholder="选择服务器别名"
            :disabled="readonly"
            style="width: 100%"
          >
            <el-option
              v-for="sv in servers"
              :key="sv.alias"
              :label="`${sv.alias}${sv.host ? ' · ' + sv.host : ''}`"
              :value="sv.alias"
            />
          </el-select>
        </label>

        <label v-if="isS3Task(task.type)" class="pl-field">
          <span class="pl-label">S3 存储</span>
          <el-select
            v-model="task.s3"
            size="small"
            filterable
            placeholder="选择 S3 配置"
            :disabled="readonly"
            style="width: 100%"
          >
            <el-option
              v-for="st in s3Storages"
              :key="st.alias"
              :label="st.alias"
              :value="st.alias"
            />
          </el-select>
          <p v-if="!s3Storages.length" class="pl-inline-warn">
            <el-icon :size="12"><WarningFilled /></el-icon>
            <span>还没有 S3 配置，先到左侧「S3 存储」里新增。</span>
          </p>
        </label>

        <label v-if="isCommandTask(task.type)" class="pl-field">
          <span class="pl-label">脚本</span>
          <el-input
            v-model="task.script"
            type="textarea"
            :autosize="{ minRows: 8, maxRows: 20 }"
            class="pl-code"
            :disabled="readonly"
            placeholder="逐行编写，按 bash -lc 执行&#10;npm ci&#10;npm run build"
          />
        </label>

        <template v-if="task.type === 'upload' || task.type === 'download'">
          <template v-if="task.type === 'upload'">
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                本机路径（源）
                <el-popover placement="left-start" trigger="click" :width="280" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="路径说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>本机是目录时会在远端建同名目录并递归上传，文件则直接传成目标文件。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.localPath"
                size="small"
                :disabled="readonly"
                placeholder="例如 ~/build/dist 或 ~/build/app.jar"
              />
            </label>
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                远端路径（目标）
                <el-popover placement="left-start" trigger="click" :width="280" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="路径说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>远端目录不存在会自动创建。</p>
                    <p>目标文件已存在时直接覆盖，不做内容比对。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.remotePath"
                size="small"
                :disabled="readonly"
                placeholder="例如 /opt/app/dist"
              />
            </label>
          </template>
          <template v-else>
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                远端路径（源）
                <el-popover placement="left-start" trigger="click" :width="280" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="路径说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>远端是目录时会递归拉取整棵目录树，文件则下载成单个文件。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.remotePath"
                size="small"
                :disabled="readonly"
                placeholder="例如 /var/log/app/app.log"
              />
            </label>
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                本机路径（目标）
                <el-popover placement="left-start" trigger="click" :width="280" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="路径说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>本机目录不存在会自动创建。</p>
                    <p>同名文件已存在时直接覆盖，不做内容比对。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.localPath"
                size="small"
                :disabled="readonly"
                placeholder="例如 ~/downloads"
              />
            </label>
          </template>
        </template>

        <template v-if="isS3Task(task.type)">
          <template v-if="task.type === 's3_upload'">
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                本机路径（源）
                <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="路径说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>本机是目录时按「前缀/相对路径」逐个上传。</p>
                    <p>单次上限 2000 个文件 / 512 MiB，超出需先打包。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.localPath"
                size="small"
                :disabled="readonly"
                placeholder="例如 ~/dist/T-Nexus.dmg"
              />
            </label>
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                对象键（目标）
                <el-popover placement="left-start" trigger="click" :width="320" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="对象键说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>本机是目录时，对象键为「该前缀/相对路径」。</p>
                    <p>本机是单个文件时：留空或以 <code>/</code> 结尾会保留文件名（如 <code>releases/</code> → <code>releases/app.dmg</code>）；否则该值就是最终对象键，可用于改名。</p>
                    <p>支持 <code>${VAR}</code>；S3 凭据保存在「S3 存储」，不会写进流水线定义。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.remotePath"
                size="small"
                :disabled="readonly"
                placeholder="例如 releases/macos/v0.1.0/（空表示桶根）"
              />
            </label>
          </template>
          <template v-else>
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                对象键（源）
                <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="对象键说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>以 <code>/</code> 结尾时按前缀批量下载该目录下所有对象。</p>
                    <p>否则下载单个对象。</p>
                    <p>支持 <code>${VAR}</code>；S3 凭据保存在「S3 存储」，不会写进流水线定义。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.remotePath"
                size="small"
                :disabled="readonly"
                placeholder="例如 releases/macos/v0.1.0/，以 / 结尾按前缀批量下载"
              />
            </label>
            <label class="pl-field">
              <span class="pl-label pl-with-help">
                本机路径（目标）
                <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="pl-help-btn" title="路径说明">?</button>
                  </template>
                  <div class="pl-help-body">
                    <p>本机目录不存在会自动创建。</p>
                    <p>下载单个对象且本机路径是目录时，用对象名作为文件名。</p>
                  </div>
                </el-popover>
              </span>
              <el-input
                v-model="task.localPath"
                size="small"
                :disabled="readonly"
                placeholder="例如 ~/downloads"
              />
            </label>
          </template>
        </template>

        <label v-if="task.type === 'wait'" class="pl-field">
          <span class="pl-label">等待秒数</span>
          <el-input-number
            v-model="task.waitSecs"
            size="small"
            :min="1"
            :max="3600"
            :step="5"
            :disabled="readonly"
            controls-position="right"
            style="width: 100%"
          />
        </label>

        <template v-if="task.type === 'approve'">
          <label class="pl-field">
            <span class="pl-label">卡点说明</span>
            <el-input
              v-model="task.message"
              type="textarea"
              :rows="3"
              size="small"
              :disabled="readonly"
              maxlength="500"
              show-word-limit
              placeholder="运行到此会暂停，把需要人确认的事项写清楚"
            />
          </label>
          <label class="pl-field">
            <span class="pl-label">可编辑变量</span>
            <el-select
              v-model="task.promptVars"
              size="small"
              multiple
              filterable
              clearable
              collapse-tags
              collapse-tags-tooltip
              :disabled="readonly || !pipelineVarOptions.length"
              placeholder="从流水线环境变量中选择"
              style="width: 100%"
            >
              <el-option
                v-for="opt in pipelineVarOptions"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
              />
            </el-select>
            <p class="pl-hint">
              {{ pipelineVarOptions.length
                ? '卡点弹窗里可改所选变量，点继续后写回本次运行。'
                : '请先在「流水线设置 → 环境变量」里添加变量，再回来选择。' }}
            </p>
          </label>
          <label class="pl-field">
            <span class="pl-label">等待超时（秒）</span>
            <el-input-number
              v-model="task.timeoutSecs"
              size="small"
              :min="60"
              :max="86400"
              :step="60"
              :disabled="readonly"
              controls-position="right"
              style="width: 100%"
            />
            <p class="pl-hint">超时未确认则本任务失败；建议放在单独的「顺序」阶段。</p>
          </label>
        </template>

        <label
          v-if="task.type === 'shell' || task.type === 'ssh'"
          class="pl-field"
        >
          <span class="pl-label">写入变量（stdout 末行）</span>
          <el-select
            v-model="task.outputVar"
            size="small"
            clearable
            filterable
            :disabled="readonly || !pipelineVarOptions.length"
            placeholder="从流水线环境变量中选择"
            style="width: 100%"
          >
            <el-option
              v-for="opt in pipelineVarOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
          <p class="pl-hint">
            {{ pipelineVarOptions.length
              ? '成功后把标准输出最后一行非空内容写入所选运行变量。'
              : '请先在「流水线设置 → 环境变量」里添加变量，再回来选择。' }}
          </p>
        </label>

        <template v-if="task.type === 'http'">
          <label class="pl-field">
            <span class="pl-label">检查地址</span>
            <el-input
              v-model="task.url"
              size="small"
              :disabled="readonly"
              placeholder="http://127.0.0.1:8080/health"
            />
          </label>
          <div class="pl-grid2">
            <label class="pl-field">
              <span class="pl-label">请求方法</span>
              <el-select v-model="task.method" size="small" :disabled="readonly" style="width: 100%">
                <el-option label="GET" value="GET" />
                <el-option label="HEAD" value="HEAD" />
              </el-select>
            </label>
            <label class="pl-field">
              <span class="pl-label">期望状态码</span>
              <el-input-number
                v-model="task.expectStatus"
                size="small"
                :min="100"
                :max="599"
                :step="1"
                :disabled="readonly"
                controls-position="right"
                style="width: 100%"
              />
            </label>
          </div>
        </template>

        <div v-if="isCommandTask(task.type)" class="pl-grid2">
          <label class="pl-field">
            <span class="pl-label">工作目录</span>
            <el-input v-model="task.workdir" size="small" :disabled="readonly" placeholder="可选" />
          </label>
          <label class="pl-field">
            <span class="pl-label">超时（秒）</span>
            <el-input-number
              v-model="task.timeoutSecs"
              size="small"
              :min="5"
              :max="3600"
              :step="30"
              :disabled="readonly"
              controls-position="right"
              style="width: 100%"
            />
          </label>
        </div>

        <div v-else-if="task.type !== 'wait'" class="pl-grid2">
          <label class="pl-field">
            <span class="pl-label">超时（秒）</span>
            <el-input-number
              v-model="task.timeoutSecs"
              size="small"
              :min="5"
              :max="3600"
              :step="30"
              :disabled="readonly"
              controls-position="right"
              style="width: 100%"
            />
          </label>
          <label v-if="task.type === 'http'" class="pl-field">
            <span class="pl-label">重试间隔（秒）</span>
            <el-input-number
              v-model="task.intervalSecs"
              size="small"
              :min="1"
              :max="300"
              :step="1"
              :disabled="readonly"
              controls-position="right"
              style="width: 100%"
            />
          </label>
        </div>

        <div v-if="task.type !== 'wait' && task.type !== 'approve'" class="pl-grid2">
          <label class="pl-field">
            <span class="pl-label">失败重试</span>
            <el-input-number
              v-model="task.retry"
              size="small"
              :min="0"
              :max="5"
              :disabled="readonly"
              controls-position="right"
              style="width: 100%"
            />
          </label>
          <div class="pl-field">
            <span class="pl-label">失败继续</span>
            <el-checkbox v-model="task.continueOnFail" size="small" :disabled="readonly">
              不中断后续阶段
            </el-checkbox>
          </div>
        </div>

        <div v-if="task.type !== 'wait' && task.type !== 'approve'" class="pl-field">
          <div class="pl-section-head">
            <span class="pl-label pl-with-help">
              任务环境变量
              <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
                <template #reference>
                  <button type="button" class="pl-help-btn" title="怎么用">?</button>
                </template>
                <div class="pl-help-body">
                  <p><b>什么时候用</b>：只对这个任务生效，同名时覆盖流水线环境变量。大多数情况用流水线的「环境变量」就够了，仅当这个任务需要不同取值（例如切到测试环境）时再在这里覆盖。</p>
                  <p><b>怎么引用</b>：脚本里写 <code>${KEY}</code> 或 <code>$KEY</code>，例如 <code>${APP_ENV}</code>。</p>
                  <p><b>值不展开</b>：这里填的值不会做 <code>${...}</code> 替换，需要引用流水线变量请直接写进脚本。</p>
                  <p><b>凭据</b>：密码/密钥写 <code>&#123;&#123;vault:id&#125;&#125;</code>，执行时本机解密、输出自动脱敏。</p>
                  <p><b>备注</b>：只用于说明用途，不会传给脚本。</p>
                </div>
              </el-popover>
            </span>
            <span v-if="taskEnvCount" class="pl-count">已填 {{ taskEnvCount }} 项</span>
            <el-button v-if="!readonly" link size="small" type="primary" @click="addTaskEnv">+ 新增</el-button>
          </div>
          <div v-if="task.envRows?.length" class="pl-vars">
            <div v-for="(v, i) in task.envRows" :key="i" class="pl-var-block">
              <div class="pl-var-row">
                <el-input
                  v-model="v.key"
                  size="small"
                  placeholder="KEY"
                  :class="{ 'pl-input-invalid': !VAR_KEY_RE.test(String(v.key || '').trim()) }"
                  :disabled="readonly"
                />
                <el-input v-model="v.value" size="small" placeholder="值" :disabled="readonly" />
                <button v-if="!readonly" type="button" class="pl-icon-btn" title="删除变量" @click="task.envRows.splice(i, 1)">
                  <el-icon :size="12"><Delete /></el-icon>
                </button>
              </div>
              <el-input
                v-model="v.note"
                size="small"
                class="pl-var-note"
                maxlength="200"
                placeholder="备注（可选）：这个变量是干什么的"
                :disabled="readonly"
              />
            </div>
          </div>
          <p v-else class="pl-tip">
            没有填写任务变量。需要只对这个任务生效的参数时，点右上角「+ 新增」。
          </p>
          <p v-if="taskEnvIssues.length" class="pl-inline-warn">
            <el-icon :size="12"><WarningFilled /></el-icon>
            <span>{{ taskEnvIssues[0].msg }}</span>
            <em v-if="taskEnvIssues.length > 1">等 {{ taskEnvIssues.length }} 处</em>
          </p>
          <p v-if="missingRefs.length" class="pl-inline-warn">
            <el-icon :size="12"><WarningFilled /></el-icon>
            <span>
              脚本引用了未定义的 <code v-for="k in missingRefs" :key="k">{{ '${' + k + '}' }}</code>，
              将回落到系统环境变量，若系统也没有会原样保留。
            </span>
          </p>
        </div>

        <div v-if="!readonly" class="pl-footer-actions">
          <el-button size="small" @click="$emit('copy-task', selected.si, selected.ti)">复制任务</el-button>
          <el-button size="small" type="danger" plain @click="$emit('remove-task', selected.si, selected.ti)">
            删除任务
          </el-button>
        </div>
      </template>

      <p v-else class="pl-empty">节点不存在，可能已被删除</p>
    </div>
  </aside>
</template>

<script setup>
import { computed } from 'vue'
import { Close, Cloudy, Delete, Files, Link, Monitor, Setting, WarningFilled } from '@element-plus/icons-vue'
import {
  TASK_TYPES,
  VAR_KEY_RE,
  emptyTask,
  envPairsFromRows,
  envRowIssues,
  formatDuration,
  isCommandTask,
  isS3Task,
  isServerTask,
  missingVarRefs,
  statusMeta,
  taskTypeMeta,
} from '../../utils/pipelineModel'
import { friendlyError } from '../../utils/errorMessage'

const props = defineProps({
  model: { type: Object, required: true },
  selected: { type: Object, default: null },
  run: { type: Object, default: null },
  servers: { type: Array, default: () => [] },
  s3Storages: { type: Array, default: () => [] },
  readonly: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'select', 'remove-stage', 'remove-task', 'copy-task', 'open-output'])

const kind = computed(() => props.selected?.kind || 'pipeline')

const stage = computed(() => {
  if (kind.value !== 'stage' && kind.value !== 'task') return null
  return props.model.stages?.[props.selected?.si] || null
})

const task = computed(() => {
  if (kind.value !== 'task') return null
  return stage.value?.tasks?.[props.selected?.ti] || null
})

const taskRun = computed(() => {
  if (kind.value !== 'task') return null
  return props.run?.stages?.[props.selected.si]?.tasks?.[props.selected.ti] || null
})

const headTitle = computed(() => {
  if (kind.value === 'pipeline') return '流水线设置'
  if (kind.value === 'stage') return `阶段 ${Number(props.selected.si) + 1}`
  return '任务配置'
})

const taskTotal = computed(() =>
  (props.model.stages || []).reduce((n, s) => n + (s.tasks?.length || 0), 0),
)

function addVariable() {
  props.model.variables.push({ key: '', value: '', note: '' })
}

// 流水线变量区：第一个不合法的变量名（空 / 非法字符），与后端校验规则一致
const variableIssue = computed(() => {
  const list = props.model.variables || []
  for (let i = 0; i < list.length; i += 1) {
    const key = String(list[i]?.key || '').trim()
    if (!key) return `第 ${i + 1} 个变量还没有填写变量名，保存时会被忽略`
    if (!VAR_KEY_RE.test(key)) {
      return `第 ${i + 1} 个变量名「${key}」不合法：只能用字母、数字、下划线，且不能以数字开头`
    }
  }
  return ''
})

// 任务「写入变量 / 卡点可编辑变量」只从流水线环境变量里选，避免手填造出未定义键
const pipelineVarOptions = computed(() => {
  const seen = new Set()
  const out = []
  ;(props.model.variables || []).forEach((v) => {
    const key = String(v?.key || '').trim()
    if (!key || !VAR_KEY_RE.test(key) || seen.has(key)) return
    seen.add(key)
    const note = String(v?.note || '').trim()
    out.push({
      value: key,
      label: note ? `${key}（${note}）` : key,
    })
  })
  return out
})

// 任务环境变量：与流水线变量同构（key/value/note 行），合法项数量 + 逐行问题
const taskEnvIssues = computed(() => envRowIssues(task.value?.envRows || []))
const taskEnvCount = computed(() => envPairsFromRows(task.value?.envRows).length)

// 脚本里引用了、但流水线变量和任务环境变量都没有定义的 KEY
const missingRefs = computed(() => {
  if (!task.value) return []
  const variables = {}
  ;(props.model.variables || []).forEach((v) => {
    const key = String(v?.key || '').trim()
    if (key) variables[key] = v.value
  })
  return missingVarRefs(task.value.script || '', variables, task.value.envRows || [])
})

function addTaskEnv() {
  if (!task.value) return
  if (!Array.isArray(task.value.envRows)) task.value.envRows = []
  task.value.envRows.push({ key: '', value: '', note: '' })
}

function onTypeChange(type) {
  if (!task.value) return
  // 切换类型时清掉不适用的字段，避免旧配置在审批预览里造成误解
  if (isServerTask(type)) {
    // 保留已选服务器，远程脚本 / 上传 / 下载之间切换大多是同一个目标
  } else {
    task.value.server = ''
  }
  if (!isS3Task(type)) {
    task.value.s3 = ''
  }
  if (!isCommandTask(type)) {
    task.value.script = ''
    task.value.workdir = ''
    task.value.outputVar = ''
  }
  if (type !== 'approve') {
    task.value.promptVars = []
  } else if (!Array.isArray(task.value.promptVars)) {
    task.value.promptVars = []
  }
  if (!isS3Task(type) && type !== 'upload' && type !== 'download') {
    task.value.localPath = ''
    task.value.remotePath = ''
  }
  if (type === 'wait' && !Number(task.value.waitSecs)) {
    task.value.waitSecs = 10
  }
  if (type === 'http') {
    if (!task.value.method) task.value.method = 'GET'
    if (!Number(task.value.expectStatus)) task.value.expectStatus = 200
    if (!Number(task.value.intervalSecs)) task.value.intervalSecs = 3
  }
  if (!task.value.name || TASK_TYPES.some((t) => t.defaultName === task.value.name)) {
    task.value.name = taskTypeMeta(type).defaultName
  }
}
</script>

<style scoped>
.pl-inspector {
  width: 372px;
  flex-shrink: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--app-border);
  background: var(--app-panel-bg);
}
.pl-inspector-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 9px 12px;
  border-bottom: 1px solid var(--app-border);
  flex-shrink: 0;
}
.pl-inspector-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--app-text);
}
.pl-inspector-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pl-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.pl-row-field {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
}
.pl-label {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--app-text-secondary);
}
.pl-hint {
  margin: 0;
  font-size: 11px;
  line-height: 1.5;
  color: var(--app-text-muted);
}
.pl-hint code {
  background: var(--app-inset-bg);
  padding: 0 3px;
  border-radius: 3px;
}
.pl-divider {
  height: 1px;
  background: var(--app-border);
  margin: 2px 0;
}
.pl-section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.pl-vars {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.pl-var-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 5px 6px;
  border: 1px solid var(--app-card-border);
  border-radius: 6px;
  background: var(--app-inset-bg);
}
.pl-var-note :deep(input) {
  font-size: 11px;
}
.pl-with-help {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.pl-help-btn {
  width: 14px;
  height: 14px;
  padding: 0;
  border: 1px solid var(--app-border);
  border-radius: 50%;
  background: var(--app-inset-bg);
  color: var(--app-text-muted);
  font-size: 9.5px;
  font-weight: 700;
  line-height: 1;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.pl-help-btn:hover {
  color: var(--app-accent-color);
  border-color: var(--app-accent-color);
}
.pl-help-body {
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--app-text-secondary);
}
.pl-help-body p {
  margin: 0 0 7px;
}
.pl-help-body p:last-child {
  margin-bottom: 0;
}
.pl-help-body b {
  color: var(--app-text);
}
.pl-help-body code {
  background: var(--app-inset-bg);
  padding: 0 3px;
  border-radius: 3px;
  font-size: 11px;
}
.pl-var-row {
  display: grid;
  grid-template-columns: 116px minmax(0, 1fr) 20px;
  gap: 5px;
  align-items: center;
}
.pl-empty {
  margin: 0;
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-tip {
  margin: 0;
  padding: 7px 9px;
  font-size: 11px;
  line-height: 1.55;
  color: var(--app-text-muted);
  background: var(--app-inset-bg);
  border: 1px dashed var(--app-border);
  border-radius: 6px;
}
.pl-tip code,
.pl-inline-warn code {
  background: var(--app-inset-bg);
  padding: 0 3px;
  border-radius: 3px;
  font-size: 10.5px;
}
.pl-inline-warn {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  margin: 0;
  font-size: 11px;
  line-height: 1.5;
  color: var(--warning);
}
.pl-inline-warn .el-icon {
  margin-top: 2px;
  flex-shrink: 0;
}
.pl-inline-warn em {
  font-style: normal;
  opacity: 0.8;
}
.pl-count {
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.pl-summary {
  display: flex;
  gap: 18px;
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-summary span {
  font-weight: 700;
  color: var(--app-text);
}
.pl-task-link {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  border: 1px solid var(--app-card-border);
  border-radius: 6px;
  background: var(--app-card-bg);
  padding: 5px 8px;
  cursor: pointer;
  font-size: 11.5px;
  color: var(--app-text);
  text-align: left;
}
.pl-task-link:hover {
  border-color: var(--app-accent-color);
}
.pl-task-dot {
  width: 3px;
  height: 14px;
  border-radius: 2px;
  background: #3b82f6;
  flex-shrink: 0;
}
.pl-task-dot.t-ssh {
  background: #f59e0b;
}
.pl-task-dot.t-upload {
  background: #10b981;
}
.pl-task-dot.t-download {
  background: #06b6d4;
}
.pl-task-dot.t-wait {
  background: #8b5cf6;
}
.pl-task-dot.t-http {
  background: #ec4899;
}
.pl-task-dot.t-s3_upload {
  background: #0ea5e9;
}
.pl-task-dot.t-s3_download {
  background: #14b8a6;
}
.pl-task-link-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-task-link-type {
  font-size: 10px;
  color: var(--app-text-muted);
}
.pl-grid2 {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 8px;
}
.pl-code :deep(textarea) {
  font-family: var(--app-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: 11.5px;
  line-height: 1.5;
}
.pl-input-invalid :deep(.el-input__wrapper) {
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--danger) 60%, transparent) inset;
}
.pl-run-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  border: 1px solid var(--app-border);
  border-radius: 7px;
  background: var(--app-inset-bg);
}
.pl-run-strip.failed {
  border-color: color-mix(in srgb, var(--danger) 45%, var(--app-border));
}
.pl-run-strip.success {
  border-color: color-mix(in srgb, var(--success) 40%, var(--app-border));
}
.pl-run-strip-meta {
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.pl-run-strip-spacer {
  flex: 1;
}
.pl-run-strip-error {
  margin: -4px 0 0;
  font-size: 11px;
  color: var(--danger);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}
.pl-footer-actions {
  margin-top: auto;
  padding-top: 10px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  border-top: 1px solid var(--app-border);
}
.pl-icon-btn {
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
}
.pl-icon-btn:hover {
  color: var(--app-accent-color);
  background: color-mix(in srgb, var(--app-accent-color) 12%, transparent);
}
</style>
