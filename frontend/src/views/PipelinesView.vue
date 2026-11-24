<template>
  <div class="view-page pl-page">
    <!-- 列表：先选流水线，再进入编辑 -->
    <template v-if="mode === 'list'">
      <header class="page-head">
        <div class="head-row">
          <div>
            <h2 class="hub-main-title">流水线</h2>
            <p class="page-desc">编排多步任务 · 可加人工卡点 · AI 触发走同一套审批</p>
          </div>
          <div class="head-actions">
            <el-tooltip
              content="开启后阻止系统空闲睡眠，避免定时或长时间流水线被打断；退出应用后自动解除"
              placement="bottom"
            >
              <div class="pl-sleep-switch">
                <span class="pl-sleep-label">防止睡眠</span>
                <el-switch
                  v-model="preventSleep"
                  size="small"
                  :loading="preventSleepSaving"
                  @change="onPreventSleepChange"
                />
              </div>
            </el-tooltip>
            <el-button
              v-if="listTab === 'pipelines' && pipelines.length"
              size="small"
              @click="tplOpen = true"
            >从模板新建</el-button>
            <el-button
              v-if="listTab === 'pipelines'"
              size="small"
              type="primary"
              @click="createPipeline"
            >+ 新建流水线</el-button>
            <el-button
              v-else
              size="small"
              :loading="histLoading"
              @click="reloadHistory"
            >刷新</el-button>
          </div>
        </div>
      </header>
      <div class="page-scroll">
        <el-tabs v-model="listTab" class="pl-list-tabs" @tab-change="onListTabChange">
          <el-tab-pane :label="`流水线（${pipelines.length}）`" name="pipelines">
            <el-alert
              v-if="tamperedPipelines.length"
              class="pl-guard-alert"
              type="warning"
              :closable="false"
              show-icon
              title="检测到流水线定义被平台外修改"
            >
              <template #default>
                <div class="pl-guard-body">
                  <span>
                    《{{ tamperedPipelines.map((p) => p.name).join('、') }}》的内容与平台最后保存的不一致（可能有人或 AI 直接改了
                    pipelines.yaml）。这些流水线已暂停 AI 运行，请在逐条核对后点「确认改动」。
                  </span>
                  <el-button
                    size="small"
                    type="warning"
                    plain
                    :loading="confirmingId === tamperedPipelines[0].id"
                    @click="confirmRow(tamperedPipelines[0])"
                  >
                    确认《{{ tamperedPipelines[0].name }}》
                  </el-button>
                </div>
              </template>
            </el-alert>
            <section class="app-card">
              <div class="pl-list-toolbar">
                <el-input
                  v-model="keyword"
                  class="pl-search"
                  size="small"
                  clearable
                  placeholder="搜索名称或描述"
                >
                  <template #prefix>
                    <el-icon><Search /></el-icon>
                  </template>
                </el-input>
                <span class="pl-hint">{{ filteredPipelines.length }} / {{ pipelines.length }} 条</span>
              </div>
              <div v-if="!pipelines.length" class="pl-empty-tpl">
                <p class="pl-empty-title">还没有流水线</p>
                <p class="pl-empty-desc">从模板快速开始，或空白新建后自己编排阶段。</p>
                <div class="pl-tpl-grid">
                  <button
                    v-for="t in pipelineTemplates"
                    :key="t.id"
                    type="button"
                    class="pl-tpl-card"
                    :disabled="tplCreating"
                    @click="createFromTemplate(t)"
                  >
                    <strong>{{ t.name }}</strong>
                    <span>{{ t.desc }}</span>
                  </button>
                </div>
                <el-button size="small" type="primary" plain @click="createPipeline">空白新建</el-button>
              </div>
              <el-table
                v-else
                :data="filteredPipelines"
                size="small"
                empty-text="没有符合筛选的流水线"
                @row-click="openRow"
              >
                <el-table-column label="名称" min-width="200">
                  <template #default="{ row }">
                    <div class="pl-row-name">
                      <span class="pl-dot" :class="{ off: !row.enabled }" />
                      <span class="pl-row-title">{{ row.name }}</span>
                      <el-tag v-if="row.tampered" size="small" type="danger" effect="dark">平台外修改</el-tag>
                      <el-tag v-if="!row.enabled" size="small" type="info" effect="plain">停用</el-tag>
                      <el-tag v-else-if="row.allowAIRun" size="small" type="warning" effect="plain">AI 可运行</el-tag>
                    </div>
                  </template>
                </el-table-column>
                <el-table-column label="描述" min-width="220" show-overflow-tooltip>
                  <template #default="{ row }">
                    <span :class="{ 'pl-muted': !row.description }">{{ row.description || '—' }}</span>
                  </template>
                </el-table-column>
                <el-table-column label="结构" width="140">
                  <template #default="{ row }">
                    {{ (row.stages || []).length }} 阶段 · {{ stageTaskCount(row) }} 任务
                  </template>
                </el-table-column>
                <el-table-column label="定时" width="200">
                  <template #default="{ row }">
                    <el-tooltip
                      v-if="row.schedule?.enabled"
                      :content="scheduleTip(row)"
                      placement="top"
                      :show-after="200"
                      raw-content
                    >
                      <div class="pl-row-sched">
                        <el-tag size="small" type="warning" effect="plain">定时中</el-tag>
                        <span class="pl-next-run">
                          {{ scheduleNext(row) ? relativeFire(scheduleNext(row)) : scheduleInfo[row.id]?.error || '计算中…' }}
                        </span>
                      </div>
                    </el-tooltip>
                    <el-tooltip
                      v-else-if="row.schedule?.cron"
                      :content="scheduleOffTip(row)"
                      placement="top"
                    >
                      <span class="pl-sched-off">定时已停</span>
                    </el-tooltip>
                    <span v-else class="pl-muted">—</span>
                  </template>
                </el-table-column>
                <el-table-column label="最近运行" width="170">
                  <template #default="{ row }">
                    <div v-if="lastRunByPipeline[row.id]" class="pl-row-run">
                      <el-tag size="small" :type="statusMeta(lastRunByPipeline[row.id].status).type" effect="light">
                        {{ statusMeta(lastRunByPipeline[row.id].status).label }}
                      </el-tag>
                      <span class="pl-muted">{{ fmtTime(lastRunByPipeline[row.id].startedAt) }}</span>
                    </div>
                    <span v-else class="pl-muted">—</span>
                  </template>
                </el-table-column>
                <el-table-column label="更新时间" width="140">
                  <template #default="{ row }">
                    <span class="pl-muted">{{ fmtTime(row.updatedAt) }}</span>
                  </template>
                </el-table-column>
                <el-table-column label="操作" width="230" fixed="right">
                  <template #default="{ row }">
                    <el-button v-if="row.tampered" link type="warning" @click.stop="confirmRow(row)">确认改动</el-button>
                    <el-button link type="primary" @click.stop="openRow(row)">编辑</el-button>
                    <el-button link type="primary" @click.stop="runRow(row)">运行</el-button>
                    <el-button link type="danger" @click.stop="removeRow(row)">删除</el-button>
                  </template>
                </el-table-column>
              </el-table>
            </section>
          </el-tab-pane>

          <el-tab-pane :label="`运行历史（${historyRuns.length}）`" name="history">
            <section class="app-card">
              <div class="hist-filter">
                <el-select v-model="histStatus" size="small" style="width:118px">
                  <el-option label="全部状态" value="all" />
                  <el-option label="成功" value="success" />
                  <el-option label="失败" value="failed" />
                  <el-option label="运行中" value="running" />
                  <el-option label="待确认" value="waiting" />
                  <el-option label="已取消" value="cancelled" />
                  <el-option label="已跳过" value="skipped" />
                </el-select>
                <el-select v-model="histTrigger" size="small" style="width:110px">
                  <el-option label="全部来源" value="all" />
                  <el-option label="界面" value="ui" />
                  <el-option label="AI" value="mcp" />
                  <el-option label="定时" value="schedule" />
                  <el-option label="补跑" value="catchup" />
                </el-select>
                <el-select v-model="histRange" size="small" style="width:118px">
                  <el-option label="全部时间" value="all" />
                  <el-option label="今天" value="today" />
                  <el-option label="近 7 天" value="7d" />
                  <el-option label="近 30 天" value="30d" />
                </el-select>
                <el-input
                  v-model="histText"
                  size="small"
                  clearable
                  placeholder="流水线 / 运行 ID / 错误"
                  style="width:200px"
                />
                <span class="pl-hint">{{ filteredRuns.length }} / {{ historyRuns.length }} 条</span>
                <el-button size="small" text @click="resetHistFilter">重置</el-button>
              </div>
              <el-table :data="filteredRuns" size="small" empty-text="没有符合条件的运行记录" @row-click="openRunRow">
                <el-table-column label="状态" width="86">
                  <template #default="{ row }">
                    <el-tag size="small" :type="statusMeta(row.status).type" effect="light">
                      {{ statusMeta(row.status).label }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column label="流水线" prop="pipelineName" min-width="150" show-overflow-tooltip />
                <el-table-column label="运行" width="110">
                  <template #default="{ row }">
                    <span class="pl-mono">#{{ row.id.slice(-8) }}</span>
                  </template>
                </el-table-column>
                <el-table-column label="来源" width="76">
                  <template #default="{ row }">{{ triggerLabel(row.trigger) }}</template>
                </el-table-column>
                <el-table-column label="变量" width="90">
                  <template #default="{ row }">
                    <el-tooltip
                      v-if="row.overriddenVars?.length"
                      :content="`本次运行覆盖：${row.overriddenVars.join('、')}`"
                      placement="top"
                    >
                      <span class="pl-var-chip">覆盖 {{ row.overriddenVars.length }} 项</span>
                    </el-tooltip>
                    <span v-else class="pl-muted">—</span>
                  </template>
                </el-table-column>
                <el-table-column label="开始时间" width="180">
                  <template #default="{ row }">{{ fmtTime(row.startedAt) }}</template>
                </el-table-column>
                <el-table-column label="结果" min-width="140" show-overflow-tooltip>
                  <template #default="{ row }">
                    <span :class="{ 'pl-err': row.status === 'failed' }" :title="row.error || ''">
                      {{ row.error ? friendlyError(row.error) : '—' }}
                    </span>
                  </template>
                </el-table-column>
                <el-table-column label="" width="88" fixed="right">
                  <template #default="{ row }">
                    <el-button
                      v-if="row.status === 'failed' || row.status === 'cancelled'"
                      text
                      size="small"
                      type="warning"
                      @click.stop="openReview(row)"
                    >复盘</el-button>
                  </template>
                </el-table-column>
              </el-table>
            </section>
          </el-tab-pane>
        </el-tabs>

        <el-dialog v-model="tplOpen" title="从模板新建" width="560px" destroy-on-close>
          <div class="pl-tpl-grid pl-tpl-grid--dialog">
            <button
              v-for="t in pipelineTemplates"
              :key="t.id"
              type="button"
              class="pl-tpl-card"
              :disabled="tplCreating"
              @click="createFromTemplate(t)"
            >
              <strong>{{ t.name }}</strong>
              <span>{{ t.desc }}</span>
            </button>
          </div>
        </el-dialog>

        <el-drawer v-model="reviewOpen" title="失败复盘" size="420px" destroy-on-close>
          <div v-if="reviewLoading" class="pl-review-loading">加载中…</div>
          <div v-else-if="reviewRun" class="pl-review">
            <p class="pl-review-headline">
              <el-tag size="small" :type="statusMeta(reviewRun.status).type">{{ statusMeta(reviewRun.status).label }}</el-tag>
              <span>{{ reviewRun.pipelineName || reviewRun.pipelineId }}</span>
            </p>
            <p v-if="reviewRun.error" class="pl-review-err">{{ friendlyError(reviewRun.error) }}</p>
            <dl class="pl-review-dl">
              <div><dt>运行</dt><dd class="pl-mono">#{{ String(reviewRun.id || '').slice(-8) }}</dd></div>
              <div><dt>来源</dt><dd>{{ triggerLabel(reviewRun.trigger) }}</dd></div>
              <div><dt>开始</dt><dd>{{ fmtTime(reviewRun.startedAt) }}</dd></div>
              <div><dt>结束</dt><dd>{{ fmtTime(reviewRun.finishedAt) }}</dd></div>
            </dl>
            <h4 class="pl-review-h">失败任务</h4>
            <ul v-if="reviewFailedTasks.length" class="pl-review-tasks">
              <li v-for="(t, i) in reviewFailedTasks" :key="i">
                <strong>{{ t.stage }} / {{ t.name }}</strong>
                <span v-if="t.exitCode != null">退出码 {{ t.exitCode }}</span>
                <pre v-if="t.tail">{{ t.tail }}</pre>
              </li>
            </ul>
            <p v-else class="pl-muted">未解析到具体任务输出，可打开定义对照错误信息。</p>
            <div class="pl-review-actions">
              <el-button size="small" @click="openDefinitionFromReview">打开定义</el-button>
              <el-button size="small" type="primary" :loading="reviewRerunning" @click="rerunFromReview">再跑一次</el-button>
            </div>
          </div>
        </el-drawer>
      </div>
    </template>

    <!-- 编辑：画布 + 配置抽屉 -->
    <template v-else>
      <header class="pl-toolbar">
        <div class="pl-toolbar-left">
          <el-button size="small" class="pl-back" @click="backToList">
            <el-icon><ArrowLeft /></el-icon>
            流水线
          </el-button>
          <el-input
            v-model="model.name"
            class="pl-name"
            size="small"
            maxlength="80"
            placeholder="流水线名称"
            :disabled="readonly"
          />
          <el-switch
            v-model="model.enabled"
            size="small"
            inline-prompt
            active-text="启用"
            inactive-text="停用"
            :disabled="readonly"
          />
          <span v-if="model.tampered" class="pl-unsaved pl-tampered" title="定义与平台最后保存的不一致，保存或确认改动后重新建立基线">
            平台外修改
          </span>
          <span v-if="dirty" class="pl-unsaved">{{ model.id ? '有未保存修改' : '未保存' }}</span>
        </div>
        <div class="pl-toolbar-right">
          <el-button size="small" @click="openHistory">运行历史</el-button>
          <el-button
            size="small"
            :disabled="!model.id"
            :loading="preflighting"
            title="运行前检查：服务器、S3、本机路径与凭据占位符"
            @click="runPreflight(false)"
          >
            <el-icon class="btn-ico"><Search /></el-icon>
            预检
          </el-button>
          <el-button
            size="small"
            :type="model.schedule?.enabled ? 'warning' : 'default'"
            :plain="!!model.schedule?.enabled"
            :disabled="!model.id || readonly"
            title="定时调度（仅界面可设，AI 改过定义会自动停用）"
            @click="openSchedule"
          >
            <el-icon class="btn-ico"><Timer /></el-icon>
            {{ model.schedule?.enabled ? '定时中' : '定时' }}
          </el-button>
          <el-button size="small" @click="openYaml">YAML</el-button>
          <el-button size="small" type="primary" :loading="saving" :disabled="readonly" @click="save">保存</el-button>
          <el-button
            v-if="!running"
            size="small"
            type="success"
            :disabled="!model.id"
            :loading="starting"
            @click="runNow"
          >
            <el-icon class="btn-ico"><VideoPlay /></el-icon>
            运行
          </el-button>
          <el-button v-else size="small" type="danger" plain @click="cancelRun">
            <el-icon class="btn-ico"><Close /></el-icon>
            停止
          </el-button>
          <el-button
            size="small"
            :type="consoleOpen ? 'primary' : 'default'"
            :plain="consoleOpen"
            :disabled="!currentRun"
            title="执行输出控制台"
            @click="toggleConsole"
          >
            <span v-if="running" class="pl-live-dot" />
            <el-icon v-else class="btn-ico"><Monitor /></el-icon>
            输出
          </el-button>
          <el-button
            size="small"
            circle
            :title="inspectorOpen ? '隐藏配置面板' : '显示配置面板'"
            @click="inspectorOpen = !inspectorOpen"
          >
            <el-icon><Setting /></el-icon>
          </el-button>
          <el-button size="small" circle title="删除流水线" :disabled="!model.id || readonly" @click="removePipeline">
            <el-icon><Delete /></el-icon>
          </el-button>
        </div>
      </header>

      <div v-if="currentRun" class="pl-runbar" :class="currentRun.status">
        <el-tag size="small" :type="statusMeta(currentRun.status).type" effect="dark">
          {{ statusMeta(currentRun.status).label }}
        </el-tag>
        <span class="pl-runbar-id">#{{ currentRun.id.slice(-8) }}</span>
        <span class="pl-runbar-text">
          <template v-if="currentRun.status === 'waiting'">
            等待人工确认 · {{ gateInfo?.taskName || currentRun.currentStage || '卡点' }}
          </template>
          <template v-else-if="currentRun.status === 'running'">
            正在执行 {{ currentRun.currentStage || '…' }} · {{ progress.done }}/{{ progress.total }}
            <template v-if="liveUploadPercent"> · 上传 {{ liveUploadPercent }}%</template>
          </template>
          <template v-else-if="currentRun.error">
            <span :title="currentRun.error">{{ friendlyError(currentRun.error) }}</span>
          </template>
          <template v-else>运行完成 · {{ fmtTime(currentRun.startedAt) }}</template>
        </span>
        <span v-if="currentRun.overriddenVars?.length" class="pl-runbar-vars">
          本次覆盖 {{ currentRun.overriddenVars.join('、') }}
        </span>
        <span class="pl-runbar-spacer" />
        <template v-if="currentRun.status === 'waiting'">
          <el-button size="small" type="danger" plain :loading="gateResolving" @click="resolveGate(false)">拒绝</el-button>
          <el-button size="small" type="primary" :loading="gateResolving" @click="resolveGate(true)">继续</el-button>
        </template>
        <el-button link size="small" @click="currentRun = null">收起</el-button>
      </div>

      <div class="pl-work">
        <div class="pl-main">
          <PipelineCanvas
            :stages="model.stages"
            :selected="selected"
            :run="currentRun"
            :readonly="readonly"
            @select="onSelect"
            @add-stage="addStage"
            @move-stage="moveStage"
            @shift-stage="shiftStage"
            @remove-stage="removeStage"
            @rename-stage="selectStage"
            @copy-stage="copyStage"
            @add-task="addTask"
            @remove-task="removeTask"
            @move-task="moveTaskAt"
          />
          <PipelineInspector
            v-if="showInspector"
            :model="model"
            :selected="selected"
            :run="currentRun"
            :servers="servers"
            :s3-storages="s3Storages"
            :readonly="readonly"
            @close="inspectorOpen = false"
            @select="onSelect"
            @remove-stage="removeStage"
            @remove-task="removeTask"
            @copy-task="copyTask"
            @open-output="openOutput"
          />
        </div>
        <PipelineConsole
          v-if="consoleOpen"
          v-model="consoleActive"
          v-model:height="consoleHeight"
          :run="currentRun"
          :stages="model.stages"
          @select="focusTask"
          @close="consoleOpen = false"
        />
      </div>
    </template>

    <el-dialog v-model="yamlOpen" title="YAML 导入 / 导出" width="780px" append-to-body destroy-on-close>
      <div class="yaml-toolbar">
        <el-button size="small" :disabled="!model.id" @click="loadYamlFromBackend">从当前流水线导出</el-button>
        <span class="pl-hint">可直接粘贴修改后应用；应用会覆盖当前流水线。</span>
      </div>
      <el-input
        v-model="yamlText"
        type="textarea"
        :rows="24"
        class="pl-code"
        placeholder="name: 发布&#10;stages:&#10;  - name: 构建&#10;    tasks:&#10;      - name: build&#10;        type: shell&#10;        script: npm run build"
      />
      <template #footer>
        <el-button @click="yamlOpen = false">关闭</el-button>
        <el-button type="primary" :loading="yamlSaving" @click="applyYaml">应用 YAML</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="scheduleOpen" title="定时调度" width="560px" append-to-body>
      <div class="pl-sched">
        <div class="pl-sched-row">
          <span class="pl-sched-label">启用</span>
          <el-switch v-model="scheduleEnabled" size="small" inline-prompt active-text="开启" inactive-text="关闭" />
          <span class="pl-hint">只由人在此设置；MCP 没有对应工具</span>
        </div>

        <div class="pl-sched-row">
          <span class="pl-sched-label">频率</span>
          <el-radio-group v-model="scheduleMode" size="small" :disabled="!scheduleEnabled">
            <el-radio-button value="daily">每天</el-radio-button>
            <el-radio-button value="weekly">每周</el-radio-button>
            <el-radio-button value="monthly">每月</el-radio-button>
            <el-radio-button value="interval">按间隔</el-radio-button>
            <el-radio-button value="custom">自定义</el-radio-button>
          </el-radio-group>
        </div>

        <div v-if="scheduleMode === 'monthly'" class="pl-sched-row">
          <span class="pl-sched-label">日期</span>
          <span class="pl-hint">每月第</span>
          <el-input-number
            v-model="scheduleMonthDay"
            :min="1"
            :max="31"
            size="small"
            controls-position="right"
            :disabled="!scheduleEnabled"
          />
          <span class="pl-hint">天（没有这一天的月份自动跳过）</span>
        </div>

        <div v-if="scheduleMode === 'daily' || scheduleMode === 'weekly' || scheduleMode === 'monthly'" class="pl-sched-row">
          <span class="pl-sched-label">时间</span>
          <el-time-picker
            v-model="scheduleTime"
            format="HH:mm"
            value-format="HH:mm"
            placeholder="03:00"
            size="small"
            :clearable="false"
            :disabled="!scheduleEnabled"
            style="width:120px"
          />
          <span v-if="scheduleMode === 'daily'" class="pl-hint">每天 {{ scheduleTime }} 执行</span>
        </div>

        <div v-if="scheduleMode === 'weekly'" class="pl-sched-row">
          <span class="pl-sched-label">星期</span>
          <el-checkbox-group v-model="scheduleWeekdays" size="small" :disabled="!scheduleEnabled">
            <el-checkbox-button v-for="d in WEEKDAYS" :key="d.value" :value="d.value">{{ d.label }}</el-checkbox-button>
          </el-checkbox-group>
          <span class="pl-hint">可多选</span>
        </div>

        <div v-if="scheduleMode === 'interval'" class="pl-sched-row">
          <span class="pl-sched-label">间隔</span>
          <span class="pl-hint">每</span>
          <el-input-number
            v-model="scheduleInterval"
            :min="1"
            :max="scheduleIntervalUnit === 'hour' ? 23 : 59"
            size="small"
            controls-position="right"
            :disabled="!scheduleEnabled"
          />
          <el-select v-model="scheduleIntervalUnit" size="small" style="width:88px" :disabled="!scheduleEnabled" @change="onIntervalUnitChange">
            <el-option label="分钟" value="minute" />
            <el-option label="小时" value="hour" />
          </el-select>
          <span class="pl-hint">执行一次</span>
        </div>

        <div v-if="scheduleMode === 'custom'" class="pl-sched-row">
          <span class="pl-sched-label">cron</span>
          <el-input
            v-model="scheduleCron"
            size="small"
            style="max-width:220px"
            placeholder="0 3 * * *"
            :disabled="!scheduleEnabled"
            @change="previewSchedule"
          />
          <el-button size="small" :disabled="!scheduleEnabled" @click="previewSchedule">校验</el-button>
        </div>

        <div class="pl-sched-row">
          <span class="pl-sched-label">时区</span>
          <el-input
            v-model="scheduleTz"
            size="small"
            style="max-width:220px"
            placeholder="留空=本机时区"
            :disabled="!scheduleEnabled"
            @change="previewSchedule"
          />
        </div>

        <div class="pl-sched-row">
          <span class="pl-sched-label">错过补偿</span>
          <el-select v-model="scheduleCatchUp" size="small" style="width:160px" :disabled="!scheduleEnabled">
            <el-option label="不补跑（只提醒）" value="skip" />
            <el-option label="补跑最近一次" value="once" />
            <el-option label="补跑最近几次" value="all" />
          </el-select>
          <el-select
            v-if="scheduleCatchUp !== 'skip'"
            v-model="scheduleCatchUpWindow"
            size="small"
            style="width:110px"
            :disabled="!scheduleEnabled"
          >
            <el-option label="1 小时内" :value="60" />
            <el-option label="6 小时内" :value="360" />
            <el-option label="24 小时内" :value="1440" />
            <el-option label="3 天内" :value="4320" />
            <el-option label="7 天内" :value="10080" />
          </el-select>
          <span class="pl-hint">应用关闭或电脑休眠错过的触发</span>
        </div>
        <p v-if="scheduleCatchUp !== 'skip'" class="pl-hint pl-catchup-tip">
          恢复后按上面的窗口补跑，一次最多补 5 次，避免长时间停机后堆积执行。
        </p>
        <p v-if="lastScheduleState?.lastFiredAt" class="pl-hint pl-catchup-tip">
          上次调度处理：{{ fmtTime(lastScheduleState.lastFiredAt) }}
          <span v-if="lastScheduleState.lastCatchUp">· {{ lastScheduleState.lastCatchUp }}</span>
        </p>

        <p class="pl-hint pl-cron-echo">
          实际表达式：<code>{{ scheduleCron || '—' }}</code>
          <span v-if="scheduleMode !== 'custom'">（由上面的选项自动生成）</span>
        </p>
        <p v-if="scheduleMode === 'custom'" class="pl-hint">
          五段式：分 时 日 月 周。支持 <code>*</code>、<code>a-b</code>、<code>*/n</code>、<code>a-b/n</code> 与逗号列表，周字段 0/7 都是周日。
        </p>

        <div v-if="schedulePreview" class="pl-sched-preview">
          <p v-if="!schedulePreview.valid" class="pl-err">
            {{ schedulePreview.error ? friendlyError(schedulePreview.error) : '表达式无效' }}
          </p>
          <template v-else>
            <div class="pl-sched-preview-head">
              <span class="pl-hint">接下来 {{ schedulePreview.next?.length || 0 }} 次触发</span>
              <span v-if="schedulePreview.next?.length" class="pl-hint">首次：{{ relativeFire(schedulePreview.next[0]) }}</span>
            </div>
            <div class="pl-sched-next-list">
              <div v-for="(t, i) in schedulePreview.next" :key="t" class="pl-sched-next">
                <span class="pl-sched-next-i">{{ i + 1 }}</span>
                <span class="pl-sched-next-time">{{ fmtTime(t) }}</span>
                <span class="pl-sched-next-rel">{{ relativeFire(t) }}</span>
                <span class="pl-sched-next-wd">{{ weekdayOf(t) }}</span>
              </div>
            </div>
          </template>
        </div>
        <el-alert
          v-if="model.tampered"
          type="warning"
          :closable="false"
          show-icon
          title="定义在平台外被修改，请先确认改动再设置定时"
          style="margin-top:8px"
        />
      </div>
      <template #footer>
        <el-button @click="scheduleOpen = false">取消</el-button>
        <el-button type="primary" :loading="scheduleSaving" :disabled="scheduleEnabled && !scheduleCron.trim()" @click="saveSchedule">
          保存
        </el-button>
      </template>
    </el-dialog>

    <PipelineRunDialog
      v-model="runDialog.open"
      :name="runDialog.name"
      :variables="runDialog.variables"
      :loading="starting"
      @confirm="onRunConfirm"
    />

    <el-dialog
      v-model="gateDialogOpen"
      title="流水线人工卡点"
      width="480px"
      append-to-body
      :close-on-click-modal="false"
    >
      <p class="pl-hint" style="margin-top:0">
        {{ gateInfo?.pipelineName || '流水线' }} · 阶段「{{ gateInfo?.stageName || '—' }}」 / 任务「{{ gateInfo?.taskName || '—' }}」
      </p>
      <pre class="pl-gate-msg">{{ gateInfo?.message || '请人工确认后继续' }}</pre>
      <div v-if="gateVarRows.length" class="pl-gate-vars">
        <label v-for="row in gateVarRows" :key="row.key" class="pl-gate-var">
          <span class="pl-gate-var-label">
            {{ row.label || row.key }}
            <em v-if="row.required">必填</em>
          </span>
          <el-input v-model="row.value" size="small" :placeholder="row.key" />
        </label>
      </div>
      <p v-if="gateInfo?.remainingSecs != null" class="pl-hint">
        剩余约 {{ Math.max(0, Math.floor(gateInfo.remainingSecs / 60)) }} 分 {{ Math.max(0, gateInfo.remainingSecs % 60) }} 秒
      </p>
      <template #footer>
        <el-button :loading="gateResolving" @click="resolveGate(false)">拒绝</el-button>
        <el-button type="primary" :loading="gateResolving" @click="resolveGate(true)">继续运行</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="preflightDialog.open" title="运行前检查" width="640px" append-to-body>
      <div v-if="!preflightDialog.result" class="pref-empty">正在检查…</div>
      <template v-else>
        <el-alert
          :type="preflightDialog.result.ok ? 'success' : 'error'"
          :closable="false"
          show-icon
          :title="preflightDialog.result.ok
            ? `检查通过（${preflightDialog.result.deep ? '已拨测端口与 Bucket' : '快速检查'}）`
            : '发现阻断问题，运行会被拒绝'"
        />
        <ul v-if="preflightDialog.result.issues?.length" class="pref-list">
          <li v-for="(it, idx) in preflightDialog.result.issues" :key="idx" :class="it.level">
            <span class="pref-badge">{{ it.level === 'error' ? '阻断' : '提示' }}</span>
            <span class="pref-where">{{ it.taskName || '流水线' }}</span>
            <span class="pref-msg">{{ it.message }}</span>
          </li>
        </ul>
        <p v-else class="pref-empty">没有发现问题</p>
      </template>
      <template #footer>
        <el-button size="small" @click="preflightDialog.open = false">关闭</el-button>
        <el-button size="small" :loading="preflighting" @click="runPreflight(true)">深度检查（拨测端口）</el-button>
        <el-button size="small" type="success" :disabled="!preflightDialog.result?.ok || running" @click="proceedRun">
          立即运行
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { ArrowLeft, Close, Delete, Monitor, Search, Setting, Timer, VideoPlay } from '@element-plus/icons-vue'
import * as App from '@/api/app'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import PipelineCanvas from '../components/pipeline/PipelineCanvas.vue'
import PipelineConsole from '../components/pipeline/PipelineConsole.vue'
import PipelineInspector from '../components/pipeline/PipelineInspector.vue'
import PipelineRunDialog from '../components/pipeline/PipelineRunDialog.vue'
import {
  VAR_KEY_RE,
  cloneStage,
  cloneTask,
  emptyPipeline,
  emptyStage,
  emptyTask,
  envRowIssues,
  isCommandTask,
  isS3Task,
  isServerTask,
  moveItem,
  moveTask,
  normalizeTaskType,
  runProgress,
  stageTaskCount,
  statusMeta,
  toEditorModel,
  toSavePayload,
} from '../utils/pipelineModel'
import { PIPELINE_TEMPLATES, templateToPipeline } from '../pipeline/templates'

const props = defineProps({ active: { type: Boolean, default: false } })

// 视图模式：list 列表 / edit 编辑
const mode = ref('list')
const keyword = ref('')
const pipelines = ref([])
const recentRuns = ref([])
const servers = ref([])
const s3Storages = ref([])
const model = reactive(emptyPipeline())
const selected = ref({ kind: 'pipeline' })

// ---- 定时调度（仅界面可设，走后端 SetPipelineSchedule）----
const WEEKDAYS = [
  { label: '日', value: 0 },
  { label: '一', value: 1 },
  { label: '二', value: 2 },
  { label: '三', value: 3 },
  { label: '四', value: 4 },
  { label: '五', value: 5 },
  { label: '六', value: 6 },
]
const WEEKDAY_NAMES = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']

const scheduleOpen = ref(false)
const scheduleEnabled = ref(false)
const scheduleCron = ref('')
const scheduleTz = ref('')
const schedulePreview = ref(null)
const scheduleSaving = ref(false)
// 停机/休眠错过后的补偿：skip 只提醒 / once 补最近一次 / all 补窗口内最近几次
const scheduleCatchUp = ref('skip')
const scheduleCatchUpWindow = ref(1440)
const lastScheduleState = ref(null)
// 友好编辑器：不是每个人都会写 cron，按「频率 + 时间」拼出表达式
const scheduleMode = ref('daily') // daily | weekly | monthly | interval | custom
const scheduleTime = ref('03:00')
const scheduleWeekdays = ref([1])
const scheduleMonthDay = ref(1)
const scheduleInterval = ref(30)
const scheduleIntervalUnit = ref('minute') // minute | hour
// 回填选项时抑制 watcher，避免把原始表达式「规范化」成另一条
let scheduleSyncing = false
// 列表「定时」列：流水线 id → 触发预览（只对开了定时的取）
const scheduleInfo = ref({})

function pad2(n) {
  return String(n).padStart(2, '0')
}

// 拆 "HH:mm"，非法值回落到 03:00
function timeParts(v) {
  const m = /^(\d{1,2}):(\d{2})$/.exec(String(v || '').trim())
  if (!m) return { h: 3, m: 0 }
  return { h: Math.min(23, parseInt(m[1], 10)), m: Math.min(59, parseInt(m[2], 10)) }
}

// 识别常见 cron 形态，用于把已存的表达式回填到友好编辑器
function analyzeCron(cron) {
  const parts = String(cron || '').trim().split(/\s+/)
  if (parts.length !== 5) return { mode: 'custom' }
  const [min, hour, dom, mon, dow] = parts
  const isNum = (v) => /^\d+$/.test(v)
  const star = (v) => v === '*'
  if (star(dom) && star(mon) && star(dow)) {
    if (star(min) && star(hour)) return { mode: 'interval', minutes: 1 }
    const mm = /^\*\/(\d+)$/.exec(min)
    if (mm && star(hour)) return { mode: 'interval', minutes: parseInt(mm[1], 10) }
    if (min === '0' && star(hour)) return { mode: 'interval', hours: 1 }
    const hh = /^\*\/(\d+)$/.exec(hour)
    if (min === '0' && hh) return { mode: 'interval', hours: parseInt(hh[1], 10) }
    if (isNum(min) && isNum(hour)) {
      const h = parseInt(hour, 10)
      const m = parseInt(min, 10)
      if (h > 23 || m > 59) return { mode: 'custom' }
      return { mode: 'daily', time: `${pad2(h)}:${pad2(m)}` }
    }
    return { mode: 'custom' }
  }
  if (!isNum(min) || !isNum(hour)) return { mode: 'custom' }
  const h = parseInt(hour, 10)
  const m = parseInt(min, 10)
  if (h > 23 || m > 59) return { mode: 'custom' }
  const time = `${pad2(h)}:${pad2(m)}`
  if (star(dom) && star(mon)) {
    // 只认纯数字与逗号列表；1-5 这类交给自定义，避免回填时把语义改窄
    if (!/^\d+(?:,\d+)*$/.test(dow)) return { mode: 'custom' }
    const days = dow
      .split(',')
      .map((v) => parseInt(v, 10))
      .map((v) => (v === 7 ? 0 : v))
      .filter((v) => Number.isInteger(v) && v >= 0 && v <= 6)
    if (days.length) return { mode: 'weekly', time, weekdays: [...new Set(days)].sort((a, b) => a - b) }
    return { mode: 'custom' }
  }
  if (star(mon) && star(dow) && isNum(dom)) {
    const d = parseInt(dom, 10)
    if (d >= 1 && d <= 31) return { mode: 'monthly', time, monthDay: d }
  }
  return { mode: 'custom' }
}

// 给人看的摘要；识别不了就返回空串，由调用方回落到原始表达式
function describeCron(cron) {
  const info = analyzeCron(cron)
  if (info.mode === 'interval') {
    if (info.minutes) return info.minutes === 1 ? '每分钟' : `每 ${info.minutes} 分钟`
    return info.hours === 1 ? '每小时' : `每 ${info.hours} 小时`
  }
  if (info.mode === 'daily') return `每天 ${info.time}`
  if (info.mode === 'weekly') return `每${info.weekdays.map((d) => WEEKDAY_NAMES[d]).join('、')} ${info.time}`
  if (info.mode === 'monthly') return `每月 ${info.monthDay} 日 ${info.time}`
  return ''
}

function cronFromOptions() {
  const { h, m } = timeParts(scheduleTime.value)
  if (scheduleMode.value === 'daily') return `${m} ${h} * * *`
  if (scheduleMode.value === 'weekly') {
    const days = [...new Set(scheduleWeekdays.value || [])].sort((a, b) => a - b)
    return days.length ? `${m} ${h} * * ${days.join(',')}` : ''
  }
  if (scheduleMode.value === 'monthly') return `${m} ${h} ${scheduleMonthDay.value || 1} * *`
  if (scheduleMode.value === 'interval') {
    const max = scheduleIntervalUnit.value === 'hour' ? 23 : 59
    const n = Math.min(max, Math.max(1, Number(scheduleInterval.value) || 1))
    if (scheduleIntervalUnit.value === 'hour') return n === 1 ? '0 * * * *' : `0 */${n} * * *`
    return n === 1 ? '* * * * *' : `*/${n} * * * *`
  }
  return scheduleCron.value.trim()
}

// 分钟换到小时时把超出范围的值收进 23，避免生成 */45 这种无效小时步长
function onIntervalUnitChange(unit) {
  const max = unit === 'hour' ? 23 : 59
  if (Number(scheduleInterval.value) > max) scheduleInterval.value = max
}

function applyCronToOptions(cron) {
  const info = analyzeCron(cron)
  scheduleSyncing = true
  scheduleMode.value = info.mode
  if (info.time) scheduleTime.value = info.time
  if (info.weekdays) scheduleWeekdays.value = info.weekdays
  if (info.monthDay) scheduleMonthDay.value = info.monthDay
  if (info.mode === 'interval') {
    if (info.minutes) {
      scheduleIntervalUnit.value = 'minute'
      scheduleInterval.value = info.minutes
    } else {
      scheduleIntervalUnit.value = 'hour'
      scheduleInterval.value = info.hours || 1
    }
  }
  scheduleSyncing = false
}

// 选项变化后重算表达式并刷新预览（防抖，避免连点数字时狂打后端）
let schedulePreviewTimer = null
function schedulePreviewSoon() {
  clearTimeout(schedulePreviewTimer)
  schedulePreviewTimer = setTimeout(() => {
    if (scheduleEnabled.value) previewSchedule()
  }, 250)
}

watch(
  [scheduleMode, scheduleTime, scheduleWeekdays, scheduleMonthDay, scheduleInterval, scheduleIntervalUnit],
  () => {
    if (scheduleSyncing || scheduleMode.value === 'custom') return
    const next = cronFromOptions()
    if (next && next !== scheduleCron.value) {
      scheduleCron.value = next
      schedulePreviewSoon()
    }
  },
  { deep: true, flush: 'sync' },
)

function openSchedule() {
  if (!model.id) return
  scheduleEnabled.value = !!model.schedule?.enabled
  // 保留上次填过的表达式：AI 改定义会把调度停用，但 cron 还在，人一键就能重开
  scheduleCron.value = model.schedule?.cron || scheduleCron.value || '0 3 * * *'
  scheduleTz.value = model.schedule?.timezone || ''
  scheduleCatchUp.value = model.schedule?.catchUp || 'skip'
  scheduleCatchUpWindow.value = model.schedule?.catchUpWindowMins || 1440
  schedulePreview.value = null
  lastScheduleState.value = null
  applyCronToOptions(scheduleCron.value)
  scheduleOpen.value = true
  App.PipelineScheduleState(model.id)
    .then((st) => {
      lastScheduleState.value = st || null
    })
    .catch(() => {})
  if (scheduleEnabled.value) previewSchedule()
}

async function previewSchedule() {
  const cron = scheduleCron.value.trim()
  if (!cron) {
    schedulePreview.value = null
    return
  }
  try {
    schedulePreview.value = await App.PreviewPipelineSchedule(cron, scheduleTz.value.trim())
  } catch (e) {
    schedulePreview.value = { valid: false, error: friendlyError(e, '表达式无效'), next: [] }
  }
}

async function saveSchedule() {
  const cron = (scheduleMode.value === 'custom' ? scheduleCron.value.trim() : cronFromOptions()).trim()
  if (scheduleEnabled.value) {
    if (!cron) {
      ElMessage.warning(scheduleMode.value === 'weekly' ? '至少选择一个星期' : '请先设置触发时间')
      return
    }
    scheduleCron.value = cron
    // 先本地验一遍，省得为一个手误跑一次后端往返
    await previewSchedule()
    if (schedulePreview.value && !schedulePreview.value.valid) return
  }
  scheduleSaving.value = true
  try {
    const saved = await App.SetPipelineSchedule(
      model.id,
      scheduleEnabled.value,
      cron,
      scheduleTz.value.trim(),
      scheduleCatchUp.value,
      scheduleCatchUpWindow.value,
    )
    model.schedule = saved?.schedule ? { ...saved.schedule } : null
    scheduleOpen.value = false
    ElMessage.success(scheduleEnabled.value ? '定时调度已开启' : '定时调度已关闭')
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    scheduleSaving.value = false
  }
}
// 运行来源：界面手动 / AI（MCP）/ 定时调度
function triggerLabel(t) {
  if (t === 'mcp') return 'AI'
  if (t === 'schedule') return '定时'
  if (t === 'catchup') return '补跑'
  return '界面'
}

// 开了定时的流水线才请求预览，列表里直接给出「下次触发」；失败了给错误而不是空着
async function loadScheduleInfo() {
  const out = {}
  await Promise.all(
    (pipelines.value || [])
      .filter((p) => p?.schedule?.enabled && p?.schedule?.cron)
      .map(async (p) => {
        try {
          out[p.id] = await App.PreviewPipelineSchedule(p.schedule.cron, p.schedule.timezone || '')
        } catch (e) {
          out[p.id] = { valid: false, error: friendlyError(e, '预览失败'), next: [] }
        }
      }),
  )
  scheduleInfo.value = out
}

function scheduleNext(row) {
  const info = scheduleInfo.value[row?.id]
  return info?.valid && info.next?.length ? info.next[0] : ''
}

function scheduleNextList(row, n = 3) {
  const info = scheduleInfo.value[row?.id]
  if (!info?.valid || !info.next?.length) return []
  return info.next.slice(0, n)
}

const WEEKDAY_SHORT = ['日', '一', '二', '三', '四', '五', '六']

function weekdayOf(iso) {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `周${WEEKDAY_SHORT[d.getDay()]}`
}

// 相对时间：今天/明天/后天 / N 天后
function relativeFire(iso) {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const now = new Date()
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const startThat = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  const dayDiff = Math.round((startThat - startToday) / 86400000)
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  if (dayDiff === 0) return `今天 ${hm}`
  if (dayDiff === 1) return `明天 ${hm}`
  if (dayDiff === 2) return `后天 ${hm}`
  if (dayDiff > 2 && dayDiff < 14) return `${dayDiff} 天后 ${hm}`
  return hm
}

function scheduleOffTip(row) {
  const friendly = describeCron(row?.schedule?.cron)
  return friendly
    ? `定时已停用（原定${friendly}），打开编辑可一键重开`
    : '定时已停用（cron 保留），打开编辑可一键重开'
}

function scheduleTip(row) {
  const s = row?.schedule
  if (!s?.enabled) return ''
  const info = scheduleInfo.value[row.id]
  const friendly = describeCron(s.cron)
  const lines = [
    `<div>${friendly ? `${friendly}（<code>${s.cron}</code>）` : `cron：<code>${s.cron}</code>`}</div>`,
    `<div>时区：${s.timezone || '本机'}</div>`,
  ]
  const nextList = scheduleNextList(row, 8)
  if (nextList.length) {
    lines.push('<div style="margin-top:4px">接下来：</div>')
    nextList.forEach((t, i) => {
      lines.push(`<div>${i + 1}. ${fmtTime(t)} · ${relativeFire(t)} · ${weekdayOf(t)}</div>`)
    })
  } else if (info?.error) {
    lines.push(`<div>预览失败：${info.error}</div>`)
  }
  return lines.join('')
}

const currentRun = ref(null)
const gateInfo = ref(null)
const gateDialogOpen = ref(false)
const gateResolving = ref(false)
const gateVarRows = ref([])
// 运行历史 Tab 专用（与编辑页无关，避免被单流水线 loadRuns 覆盖导致条数错乱）
const historyRuns = ref([])
const saving = ref(false)
const starting = ref(false)
const yamlOpen = ref(false)
const yamlText = ref('')
const yamlSaving = ref(false)
const listTab = ref('pipelines') // pipelines | history
const histLoading = ref(false)
const preventSleep = ref(false)
const preventSleepSaving = ref(false)
// 运行历史筛选：状态 / 来源 / 时间范围 / 关键字
// 不再单独做「流水线」筛选：从某条流水线进来时把它的名字填进关键字框即可，
// 用户看得见、改得掉、清得掉，不需要额外的隐式上下文。
const histStatus = ref('all')
const histTrigger = ref('all')
const histRange = ref('all')
const histText = ref('')
const inspectorOpen = ref(true)
// 执行输出控制台：默认收起，随运行/选中任务展开
const consoleOpen = ref(false)
const consoleActive = ref('all')
const consoleHeight = ref(208)
const baseline = ref('')
let pollTimer = null
let offPipelineChanged = null
let offPipelineRun = null
let offPipelineLog = null
let offPipelineGate = null

function syncGateVarRows(info) {
  gateVarRows.value = (info?.promptVars || []).map((pv) => ({
    key: pv.key,
    label: pv.label || pv.key,
    value: pv.value ?? '',
    required: !!pv.required,
  }))
}

function onPipelineGate(info) {
  if (!info?.runId) return
  gateInfo.value = info
  syncGateVarRows(info)
  // 当前正在看这次运行，或弹窗还不在时，弹出确认框
  if (!currentRun.value || currentRun.value.id === info.runId) {
    gateDialogOpen.value = true
  }
}

async function resolveGate(allow) {
  const id = gateInfo.value?.runId || currentRun.value?.id
  if (!id) return
  const vars = {}
  gateVarRows.value.forEach((r) => {
    if (r?.key) vars[r.key] = String(r.value ?? '').trim()
  })
  if (allow) {
    const miss = gateVarRows.value.find((r) => r.required && !String(r.value ?? '').trim())
    if (miss) {
      ElMessage.warning(`请填写「${miss.label || miss.key}」后再继续`)
      return
    }
  }
  gateResolving.value = true
  try {
    await App.ResolvePipelineGate(id, allow, allow ? '' : '人工拒绝继续', allow ? vars : {})
    ElMessage.success(allow ? '已继续运行' : '已拒绝，流水线将失败结束')
    gateDialogOpen.value = false
    if (!allow) {
      gateInfo.value = null
      gateVarRows.value = []
    }
  } catch (e) {
    ElMessage.error(friendlyError(e, '处理卡点失败'))
  } finally {
    gateResolving.value = false
  }
}

const running = computed(() => {
  const s = currentRun.value?.status
  return s === 'running' || s === 'pending' || s === 'waiting'
})

const readonly = computed(() => running.value)

const progress = computed(() => runProgress(currentRun.value))

// 只在本地过滤：运行记录最多保留 30 条，没必要每次都跑一次后端
const filteredRuns = computed(() => {
  const now = Date.now()
  let minTime = 0
  if (histRange.value === 'today') {
    const d = new Date()
    d.setHours(0, 0, 0, 0)
    minTime = d.getTime()
  } else if (histRange.value === '7d') {
    minTime = now - 7 * 86400000
  } else if (histRange.value === '30d') {
    minTime = now - 30 * 86400000
  }
  const kw = histText.value.trim().toLowerCase()
  return (historyRuns.value || []).filter((r) => {
    if (histStatus.value && histStatus.value !== 'all' && r.status !== histStatus.value) return false
    if (histTrigger.value && histTrigger.value !== 'all' && r.trigger !== histTrigger.value) return false
    if (minTime) {
      const t = Date.parse(r.startedAt || '')
      if (!Number.isFinite(t) || t < minTime) return false
    }
    if (kw) {
      const hay = [r.pipelineName, r.id, r.error, r.currentStage].filter(Boolean).join(' ').toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

function resetHistFilter() {
  histStatus.value = 'all'
  histTrigger.value = 'all'
  histRange.value = 'all'
  histText.value = ''
}

// 运行中的上传任务会持续刷新进度行（「正在上传 3/12 个文件 · … （42%）」），
// 状态条上直接显示整体百分比，控制台收起时也能看到进度。
const liveUploadPercent = computed(() => {
  if (currentRun.value?.status !== 'running') return 0
  for (const st of currentRun.value.stages || []) {
    for (const tr of st.tasks || []) {
      if (tr.status !== 'running') continue
      const out = String(tr.output || '')
      if (!/正在上传|正在计算文件校验/.test(out)) continue
      const m = out.match(/（(\d+)%）/)
      if (m) return Number(m[1])
    }
  }
  return 0
})

const showInspector = computed(() => inspectorOpen.value && selected.value?.kind !== 'none')

// 未保存检测：以保存载荷快照对比
const dirty = computed(() => {
  if (!model.id) return true
  return JSON.stringify(toSavePayload(model)) !== baseline.value
})

const filteredPipelines = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return pipelines.value
  return pipelines.value.filter((p) => {
    const name = String(p.name || '').toLowerCase()
    const desc = String(p.description || '').toLowerCase()
    return name.includes(kw) || desc.includes(kw)
  })
})

// 定义在平台外被改过、等人工确认的流水线
const tamperedPipelines = computed(() => pipelines.value.filter((p) => p.tampered))
const confirmingId = ref('')

// 人工确认平台外改动：重置完整性基线；AI 运行授权需要单独重新开启
async function confirmRow(row) {
  if (!row?.id) return
  try {
    await ElMessageBox.confirm(
      `确认《${row.name}》当前的内容就是你要的？确认后平台会以这份内容作为基线；AI 运行授权仍为关闭，需要单独开启。`,
      '确认平台外改动',
      { type: 'warning', confirmButtonText: '确认改动', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  confirmingId.value = row.id
  try {
    await App.ConfirmPipelineModification(row.id)
    ElMessage.success('已确认改动并更新完整性基线')
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '确认失败'))
  } finally {
    confirmingId.value = ''
  }
}

// 每条流水线取最近一次运行（ListPipelineRuns 已按开始时间倒序）
const lastRunByPipeline = computed(() => {
  const map = {}
  recentRuns.value.forEach((r) => {
    if (!map[r.pipelineId]) map[r.pipelineId] = r
  })
  return map
})

function fmtTime(s) {
  if (!s) return '—'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

function onSelect(node) {
  selected.value = node || { kind: 'pipeline' }
  inspectorOpen.value = true
  // 输出控制台已展开时，选中任务即切换到该任务输出
  if (consoleOpen.value && node?.kind === 'task') {
    consoleActive.value = `${node.si}:${node.ti}`
  }
}

function toggleConsole() {
  if (!currentRun.value) {
    ElMessage.info('先运行流水线再查看输出')
    return
  }
  consoleOpen.value = !consoleOpen.value
}

// 配置面板「查看输出」：展开控制台并定位到该任务
function openOutput({ si, ti }) {
  consoleOpen.value = true
  consoleActive.value = `${si}:${ti}`
}

// 控制台标签点击：同步画布选中
function focusTask({ si, ti }) {
  selected.value = { kind: 'task', si, ti }
  inspectorOpen.value = true
}

function applyModel(next) {
  Object.assign(model, next)
}

function markBaseline() {
  baseline.value = JSON.stringify(toSavePayload(model))
}

async function load() {
  try {
    pipelines.value = (await App.ListPipelines()) || []
    servers.value = (await App.ListServers()) || []
    s3Storages.value = (await App.ListS3Storages()) || []
  } catch (e) {
    ElMessage.error(friendlyError(e, '加载失败'))
  }
  await loadPreventSleep()
  await loadScheduleInfo()
  await refreshRunSummaries()
  // 预取历史，保证「运行历史（N）」在切 Tab 前就是正确条数
  if (listTab.value === 'history') await reloadHistory()
  else if (!historyRuns.value.length) {
    try {
      historyRuns.value = (await App.ListPipelineRuns('', 100)) || []
    } catch {
      /* 条数预取失败不影响主列表 */
    }
  }
}

async function loadPreventSleep() {
  try {
    preventSleep.value = !!(await App.GetPreventSleep())
  } catch {
    preventSleep.value = false
  }
}

async function onPreventSleepChange(v) {
  const next = !!v
  preventSleepSaving.value = true
  try {
    await App.SetPreventSleep(next)
    ElMessage.success(next ? '已开启防止睡眠' : '已关闭防止睡眠')
  } catch (e) {
    preventSleep.value = !next
    ElMessage.error(friendlyError(e, '设置失败'))
  } finally {
    preventSleepSaving.value = false
  }
}

// 只刷新运行摘要（列表「最近运行」/ 运行历史用），开销比整表重载小
async function refreshRunSummaries() {
  try {
    recentRuns.value = (await App.ListPipelineRuns('', 100)) || []
  } catch {
    /* 保留旧值，避免一次失败把列表清空 */
  }
}

// 列表进入编辑
async function openRow(row, keepRun = false) {
  if (!row?.id) return
  await selectPipeline(row.id, keepRun)
  mode.value = 'edit'
  if (!keepRun) await attachRunningRun(row.id)
}

// 进入编辑时若该流水线正在跑，接管实时状态
async function attachRunningRun(pipelineId) {
  try {
    const list = (await App.ListPipelineRuns(pipelineId, 5)) || []
    const live = list.find((r) => r.status === 'running' || r.status === 'pending')
    if (!live) return
    currentRun.value = await App.GetPipelineRun(live.id)
    consoleOpen.value = true
    consoleActive.value = 'all'
    startPolling()
  } catch {
    /* 无运行记录时忽略 */
  }
}

async function selectPipeline(id, keepRun = false) {
  if (!id) return
  try {
    const p = await App.GetPipeline(id)
    applyModel(toEditorModel(p))
    markBaseline()
    if (!keepRun) {
      currentRun.value = null
      selected.value = { kind: 'pipeline' }
    }
  } catch (e) {
    ElMessage.error(friendlyError(e, '读取失败'))
  }
}

async function backToList() {
  if (dirty.value) {
    try {
      await ElMessageBox.confirm('当前流水线有未保存的修改，确定离开？', '未保存修改', {
        type: 'warning',
        confirmButtonText: '离开',
        cancelButtonText: '继续编辑',
      })
    } catch {
      return
    }
  }
  stopPolling()
  currentRun.value = null
  consoleOpen.value = false
  listTab.value = 'pipelines'
  mode.value = 'list'
  await load()
}

function createPipeline() {
  applyModel(emptyPipeline())
  baseline.value = ''
  currentRun.value = null
  consoleOpen.value = false
  selected.value = { kind: 'pipeline' }
  inspectorOpen.value = true
  mode.value = 'edit'
}

const pipelineTemplates = PIPELINE_TEMPLATES
const tplOpen = ref(false)
const tplCreating = ref(false)
const reviewOpen = ref(false)
const reviewLoading = ref(false)
const reviewRerunning = ref(false)
const reviewRun = ref(null)

const reviewFailedTasks = computed(() => {
  const run = reviewRun.value
  if (!run?.stages) return []
  const out = []
  for (const st of run.stages) {
    for (const t of st.tasks || []) {
      if (t.status !== 'failed' && t.status !== 'cancelled') continue
      const raw = String(t.output || t.error || t.stderr || '')
      const lines = raw.trim().split('\n')
      const tail = lines.slice(-12).join('\n')
      out.push({
        stage: st.name || '',
        name: t.name || '',
        exitCode: t.exitCode,
        tail,
      })
    }
  }
  return out
})

async function createFromTemplate(tpl) {
  if (!tpl || tplCreating.value) return
  tplCreating.value = true
  try {
    const draft = toEditorModel(templateToPipeline(tpl))
    const saved = await App.SavePipeline(toSavePayload(draft))
    tplOpen.value = false
    ElMessage.success(`已从模板创建「${saved.name || tpl.name}」`)
    await load()
    await selectPipeline(saved.id, true)
  } catch (e) {
    ElMessage.error(friendlyError(e, '从模板创建失败'))
  } finally {
    tplCreating.value = false
  }
}

async function openReview(row) {
  reviewOpen.value = true
  reviewLoading.value = true
  reviewRun.value = null
  try {
    reviewRun.value = await App.GetPipelineRun(row.id)
  } catch (e) {
    ElMessage.error(friendlyError(e, '读取运行失败'))
    reviewOpen.value = false
  } finally {
    reviewLoading.value = false
  }
}

async function openDefinitionFromReview() {
  const id = reviewRun.value?.pipelineId
  if (!id) return
  reviewOpen.value = false
  await selectPipeline(id, true)
}

async function rerunFromReview() {
  const id = reviewRun.value?.pipelineId
  if (!id) return
  reviewRerunning.value = true
  try {
    const run = await App.RunPipeline(id)
    reviewOpen.value = false
    ElMessage.success('已重新触发运行')
    await selectPipeline(id, true)
    currentRun.value = run
    consoleOpen.value = true
    if (run.status === 'running' || run.status === 'waiting' || run.status === 'pending') startPolling()
    await reloadHistory()
  } catch (e) {
    ElMessage.error(friendlyError(e, '再跑失败'))
  } finally {
    reviewRerunning.value = false
  }
}

// 保存前体检：变量名 / 任务环境变量格式有问题时，直接定位到对应输入框
function firstVariableIssue() {
  const list = model.variables || []
  for (let i = 0; i < list.length; i += 1) {
    const key = String(list[i]?.key || '').trim()
    if (!key) return { index: i, msg: `第 ${i + 1} 个流水线变量还没有填写变量名，保存时会被忽略` }
    if (!VAR_KEY_RE.test(key)) {
      return { index: i, msg: `第 ${i + 1} 个流水线变量名「${key}」不合法：只能用字母、数字、下划线，且不能以数字开头` }
    }
  }
  return null
}

function firstTaskEnvIssue() {
  for (let si = 0; si < model.stages.length; si += 1) {
    const tasks = model.stages[si].tasks || []
    for (let ti = 0; ti < tasks.length; ti += 1) {
      const issues = envRowIssues(tasks[ti].envRows)
      if (issues.length) return { si, ti, name: tasks[ti].name, msg: issues[0].msg }
    }
  }
  return null
}

// 按任务类型做本地必填校验，避免保存后才被后端拒绝
function firstTaskBodyIssue() {
  for (let si = 0; si < model.stages.length; si += 1) {
    const tasks = model.stages[si].tasks || []
    for (let ti = 0; ti < tasks.length; ti += 1) {
      const t = tasks[ti]
      const type = normalizeTaskType(t.type)
      const name = t.name || `任务 ${si + 1}-${ti + 1}`
      let msg = ''
      if (isServerTask(type) && !String(t.server || '').trim()) {
        msg = `任务「${name}」还没有选择目标服务器`
      } else if (isS3Task(type) && !String(t.s3 || '').trim()) {
        msg = `任务「${name}」还没有选择 S3 配置`
      } else if (isCommandTask(type) && !String(t.script || '').trim()) {
        msg = `任务「${name}」的脚本为空`
      } else if (type === 'upload' || type === 'download') {
        if (!String(t.localPath || '').trim()) msg = `任务「${name}」还没有填写本机路径`
        else if (!String(t.remotePath || '').trim()) msg = `任务「${name}」还没有填写远端路径`
      } else if (type === 's3_upload' || type === 's3_download') {
        if (!String(t.localPath || '').trim()) msg = `任务「${name}」还没有填写本机路径`
        else if (type === 's3_download' && !String(t.remotePath || '').trim()) msg = `任务「${name}」还没有填写对象键`
      } else if (type === 'wait' && !(Number(t.waitSecs) > 0)) {
        msg = `任务「${name}」需要填写等待秒数`
      } else if (type === 'http') {
        if (!/^https?:\/\/\S+$/i.test(String(t.url || '').trim())) {
          msg = `任务「${name}」的检查地址需要以 http:// 或 https:// 开头`
        }
      }
      if (msg) return { si, ti, msg }
    }
  }
  return null
}

async function save() {
  if (!(model.name || '').trim()) {
    ElMessage.warning('请填写流水线名称')
    selected.value = { kind: 'pipeline' }
    return
  }
  if (!model.stages.length) {
    ElMessage.warning('至少需要一个阶段')
    return
  }
  const varIssue = firstVariableIssue()
  if (varIssue) {
    ElMessage.warning(varIssue.msg)
    selected.value = { kind: 'pipeline' }
    return
  }
  const envIssue = firstTaskEnvIssue()
  if (envIssue) {
    ElMessage.warning(`任务「${envIssue.name}」的环境变量：${envIssue.msg}`)
    selected.value = { kind: 'task', si: envIssue.si, ti: envIssue.ti }
    return
  }
  const taskIssue = firstTaskBodyIssue()
  if (taskIssue) {
    ElMessage.warning(taskIssue.msg)
    selected.value = { kind: 'task', si: taskIssue.si, ti: taskIssue.ti }
    return
  }
  saving.value = true
  try {
    const saved = await App.SavePipeline(toSavePayload(model))
    ElMessage.success('已保存')
    await load()
    await selectPipeline(saved.id, true)
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    saving.value = false
  }
}

// 列表内直接删除
async function removeRow(row) {
  try {
    await ElMessageBox.confirm(`确定删除流水线「${row.name}」？`, '删除流水线', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await App.DeletePipeline(row.id)
    ElMessage.success('已删除')
  } catch (e) {
    ElMessage.error(friendlyError(e, '删除失败'))
  }
  await load()
}

// 编辑页删除：删完回列表
async function removePipeline() {
  if (!model.id) return
  try {
    await ElMessageBox.confirm(`确定删除流水线「${model.name}」？`, '删除流水线', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await App.DeletePipeline(model.id)
    ElMessage.success('已删除')
  } catch (e) {
    ElMessage.error(friendlyError(e, '删除失败'))
    return
  }
  stopPolling()
  currentRun.value = null
  consoleOpen.value = false
  baseline.value = ''
  applyModel(emptyPipeline())
  mode.value = 'list'
  await load()
}

// 列表内运行：进入编辑并展示实时状态
async function runRow(row) {
  await openRow(row)
  await runNow()
}

// 运行前弹窗：有环境变量的流水线先让人确认本次取值（只影响本次运行）
const runDialog = reactive({ open: false, name: '', variables: [], loading: false, id: '' })

// 运行前检查结果：error 级问题会阻止启动
const preflighting = ref(false)
const preflightDialog = reactive({ open: false, result: null })

async function runPreflight(deep) {
  if (!model.id) return
  preflighting.value = true
  preflightDialog.open = true
  preflightDialog.result = null
  try {
    preflightDialog.result = await App.PreflightPipeline(model.id, !!deep)
  } catch (e) {
    ElMessage.error(friendlyError(e, '运行前检查失败'))
    preflightDialog.open = false
  } finally {
    preflighting.value = false
  }
}

// 点「运行」先快速预检：配置/路径有问题就别启动，避免跑到一半才失败。
// 预检接口自身异常不阻断，后端启动时还会再做一次同样的静态检查。
async function runNow() {
  if (!model.id) return
  let pf = null
  try {
    pf = await App.PreflightPipeline(model.id, false)
  } catch (e) {
    console.warn('preflight failed', e)
  }
  if (pf && pf.ok === false) {
    preflightDialog.result = pf
    preflightDialog.open = true
    return
  }
  await proceedRun()
}

async function proceedRun() {
  preflightDialog.open = false
  if (!model.id) return
  // 用已保存的定义弹窗：编辑中未保存的变量不应悄悄带进这次运行
  let saved = null
  try {
    saved = await App.GetPipeline(model.id)
  } catch (e) {
    ElMessage.error(friendlyError(e, '读取流水线失败'))
    return
  }
  const vars = Object.entries(saved?.variables || {})
  if (!vars.length) {
    await startRun(model.id, null)
    return
  }
  const notes = saved?.variableNotes || {}
  runDialog.id = model.id
  runDialog.name = saved.name || model.name
  runDialog.variables = vars.map(([key, value]) => ({ key, value, note: notes[key] || '' }))
  runDialog.open = true
}

async function onRunConfirm(overrides) {
  runDialog.open = false
  await startRun(runDialog.id || model.id, overrides)
}

async function startRun(id, overrides) {
  if (!id) return
  starting.value = true
  try {
    const hasOverrides = overrides && Object.keys(overrides).length > 0
    const run = hasOverrides
      ? await App.RunPipelineWithVars(id, overrides)
      : await App.RunPipeline(id)
    currentRun.value = run
    selected.value = { kind: 'task', si: 0, ti: 0 }
    inspectorOpen.value = true
    consoleOpen.value = true
    consoleActive.value = 'all'
    startPolling()
  } catch (e) {
    ElMessage.error(friendlyError(e, '启动失败'))
  } finally {
    starting.value = false
  }
}

async function cancelRun() {
  if (!currentRun.value) return
  try {
    await App.CancelPipelineRun(currentRun.value.id)
    ElMessage.success('已请求停止')
  } catch (e) {
    ElMessage.error(friendlyError(e, '取消失败'))
  }
}

function startPolling() {
  stopPolling()
  // 任务输出由 pipeline:log 事件实时推送，轮询只做兜底：
  // 频率过高会与服务端快照相互覆盖，反而让控制台闪烁
  pollTimer = setInterval(async () => {
    if (!currentRun.value) {
      stopPolling()
      return
    }
    try {
      await pullRunSnapshot()
    } catch {
      stopPolling()
    }
  }, 2000)
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

// 拉一次完整快照（含输出）。运行结束时统一走 onRunSettled，避免重复提示
async function pullRunSnapshot() {
  const cur = currentRun.value
  if (!cur?.id) return
  const run = await App.GetPipelineRun(cur.id)
  const prev = cur.status
  currentRun.value = run
  if (isRunSettled(run.status) && !isRunSettled(prev)) await onRunSettled(run)
}
function isRunSettled(status) {
  return status !== 'running' && status !== 'pending' && status !== 'waiting'
}

// 运行结束：停轮询、补拉完整快照、提示结果（事件与轮询共用，避免重复提示）
const settledNotified = new Set()

async function onRunSettled(run) {
  stopPolling()
  if (!run?.id || settledNotified.has(run.id)) return
  settledNotified.add(run.id)
  // 事件只带摘要，任务状态/日志要单独拉一次：
  // 否则控制台会停在「上一次轮询」的快照上，明明传完了还显示正在执行
  let final = run
  if (!Array.isArray(run.stages)) {
    try {
      final = await App.GetPipelineRun(run.id)
      if (currentRun.value?.id === final.id) currentRun.value = final
    } catch {
      final = run
    }
  }
  // 终态以服务端为准，顺带校正事件期间可能落后的摘要
  await refreshRunSummaries()
  if (listTab.value === 'history' || mode.value === 'list') await reloadHistory()
  if (final.status === 'success') ElMessage.success('流水线运行成功')
  else if (final.status === 'failed') ElMessage.error(friendlyError(final.error, '流水线运行失败'))
  else if (final.status === 'cancelled') ElMessage.info(final.error || '运行已取消')
}

// 把运行摘要并入列表（按 id 去重，按开始时间倒序）
function upsertRunSummary(list, run) {
  const summary = {
    id: run.id,
    pipelineId: run.pipelineId,
    pipelineName: run.pipelineName,
    status: run.status,
    trigger: run.trigger,
    actor: run.actor,
    overriddenVars: run.overriddenVars,
    startedAt: run.startedAt,
    finishedAt: run.finishedAt,
    currentStage: run.currentStage,
    error: run.error,
  }
  const at = list.findIndex((r) => r.id === summary.id)
  if (at >= 0) list[at] = { ...list[at], ...summary }
  else list.unshift(summary)
  list.sort((a, b) => String(b.startedAt || '').localeCompare(String(a.startedAt || '')))
  return list
}

// 后端在运行开始、阶段/任务状态推进、结束时广播 pipeline:run（轻量摘要）。
// 列表「最近运行」、运行历史、编辑页状态条都靠它即时更新。
function onPipelineRun(run) {
  if (!run?.id) return
  if (summaryNeedsUpdate(recentRuns.value, run)) {
    recentRuns.value = upsertRunSummary([...recentRuns.value], run).slice(0, 100)
  }
  if (listTab.value === 'history' && summaryNeedsUpdate(historyRuns.value, run)) {
    historyRuns.value = upsertRunSummary([...historyRuns.value], run).slice(0, 100)
  }
  const cur = currentRun.value
  if (cur?.id !== run.id) return
  // 摘要覆盖状态字段，保留已有 tasks 输出，控制台不至于被清空
  currentRun.value = { ...cur, ...run }
  if (run.status === 'waiting') {
    // 卡点事件可能先于 pipeline:gate 到达：主动拉一次卡点说明
    App.ListPipelineGates()
      .then((list) => {
        const hit = (list || []).find((g) => g.runId === run.id)
        if (hit) {
          gateInfo.value = hit
          syncGateVarRows(hit)
          gateDialogOpen.value = true
        }
      })
      .catch(() => {})
  }
  if (isRunSettled(run.status)) {
    gateDialogOpen.value = false
    if (gateInfo.value?.runId === run.id) {
      gateInfo.value = null
      gateVarRows.value = []
    }
    // 传摘要本身（不含 stages），让 onRunSettled 去补拉一次完整快照
    if (!isRunSettled(cur.status)) onRunSettled(run)
    return
  }
  // 事件驱动的运行（例如 AI 触发）也需要跟读输出
  if (!pollTimer) startPolling()
}

// 后端把任务输出的增量实时推过来（pipeline:log）：默认追加，replace=true 时整段覆盖。
// 终态之后晚到的增量直接丢弃，避免与补拉的完整快照重复显示。
function onPipelineLog(ev) {
  if (!ev?.runId || !ev.text) return
  const cur = currentRun.value
  if (!cur || cur.id !== ev.runId) return
  if (isRunSettled(cur.status)) return
  const task = cur.stages?.[ev.stage]?.tasks?.[ev.task]
  if (!task) return
  task.output = ev.replace ? ev.text : (task.output || '') + ev.text
}

// 摘要是否与事件不同：状态/阶段/错误/结束时间任一变化才需要重建
function summaryNeedsUpdate(list, run) {
  const exist = list.find((r) => r.id === run.id)
  if (!exist) return true
  return exist.status !== run.status ||
    exist.currentStage !== run.currentStage ||
    exist.error !== run.error ||
    exist.finishedAt !== run.finishedAt
}

// 窗口从后台回到前台时补一次摘要：后台被冻结期间的事件可能没有执行
function onVisibilityChange() {
  if (document.visibilityState === 'visible') refreshRunSummaries()
}

async function reloadHistory() {
  histLoading.value = true
  try {
    // 与列表「最近运行」同口径拉全量摘要，避免 Tab 条数与表格不一致
    historyRuns.value = (await App.ListPipelineRuns('', 100)) || []
  } catch {
    historyRuns.value = []
  } finally {
    histLoading.value = false
  }
}

function onListTabChange(name) {
  if (name === 'history') {
    // 手点 Tab 进来：不沿用编辑页留下的检索词
    histText.value = ''
    reloadHistory()
  }
}

async function openHistory() {
  // 编辑页点「运行历史」：把这条流水线的名字填进检索框，当作筛选条件
  if (!(await confirmLeaveEdit())) return
  histText.value = model.name || ''
  stopPolling()
  consoleOpen.value = false
  mode.value = 'list'
  listTab.value = 'history'
  await reloadHistory()
}

async function openRunRow(row) {
  try {
    if (row.pipelineId !== model.id) {
      await selectPipeline(row.pipelineId, true)
    }
    mode.value = 'edit'
    listTab.value = 'pipelines'
    currentRun.value = await App.GetPipelineRun(row.id)
    consoleOpen.value = true
    consoleActive.value = 'all'
    if (currentRun.value.status === 'running' || currentRun.value.status === 'waiting') startPolling()
  } catch (e) {
    ElMessage.error(friendlyError(e, '读取运行失败'))
  }
}

function addStage(index) {
  model.stages.splice(index, 0, emptyStage(index))
  selected.value = { kind: 'stage', si: index }
}

function moveStage(from, to) {
  if (from === to) return
  const [item] = model.stages.splice(from, 1)
  model.stages.splice(to, 0, item)
  if (selected.value.kind === 'stage' && selected.value.si != null) {
    selected.value = { kind: 'stage', si: to }
  } else if (selected.value.kind === 'task' && selected.value.si === from) {
    selected.value = { kind: 'task', si: to, ti: selected.value.ti }
  }
}

function shiftStage(si, delta) {
  if (!moveItem(model.stages, si, delta)) return
  if (selected.value.kind === 'stage' && selected.value.si === si) {
    selected.value = { kind: 'stage', si: si + delta }
  } else if (selected.value.kind === 'task' && selected.value.si === si) {
    selected.value = { kind: 'task', si: si + delta, ti: selected.value.ti }
  }
}

async function removeStage(si) {
  if (model.stages.length <= 1) return
  try {
    await ElMessageBox.confirm(`确定删除阶段「${model.stages[si]?.name || si + 1}」？`, '删除阶段', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  model.stages.splice(si, 1)
  selected.value = { kind: 'pipeline' }
}

function selectStage(si) {
  selected.value = { kind: 'stage', si }
}

function copyStage(si) {
  const stage = model.stages[si]
  if (!stage) return
  model.stages.splice(si + 1, 0, cloneStage(stage, si + 1))
  selected.value = { kind: 'stage', si: si + 1 }
}

function addTask(si, index, type) {
  const stage = model.stages[si]
  if (!stage) return
  const at = index == null ? stage.tasks.length : index
  const task = emptyTask(type)
  stage.tasks.splice(at, 0, task)
  selected.value = { kind: 'task', si, ti: at }
}

function removeTask(si, ti) {
  const stage = model.stages[si]
  if (!stage || stage.tasks.length <= 1) {
    ElMessage.warning('每个阶段至少保留一个任务')
    return
  }
  stage.tasks.splice(ti, 1)
  if (selected.value.kind === 'task' && selected.value.si === si) {
    selected.value = { kind: 'stage', si }
  }
}

function moveTaskAt(fromSi, fromTi, toSi, toTi) {
  const at = moveTask(model.stages, fromSi, fromTi, toSi, toTi)
  if (at) selected.value = { kind: 'task', si: at.si, ti: at.ti }
}

function copyTask(si, ti) {
  const stage = model.stages[si]
  const task = stage?.tasks?.[ti]
  if (!task) return
  stage.tasks.splice(ti + 1, 0, cloneTask(task))
  selected.value = { kind: 'task', si, ti: ti + 1 }
}

async function openYaml() {
  yamlOpen.value = true
  yamlText.value = ''
  if (model.id) await loadYamlFromBackend()
  else yamlText.value = draftYaml()
}

async function loadYamlFromBackend() {
  if (!model.id) {
    yamlText.value = draftYaml()
    return
  }
  try {
    yamlText.value = await App.GetPipelineYAML(model.id)
  } catch (e) {
    ElMessage.error(friendlyError(e, '导出失败'))
  }
}

function draftYaml() {
  const payload = toSavePayload(model)
  const lines = [
    `name: ${payload.name}`,
    `description: ${payload.description || ''}`,
    `enabled: ${payload.enabled}`,
    `allowAIRun: ${payload.allowAIRun}`,
  ]
  const vars = Object.entries(payload.variables)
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
  payload.stages.forEach((st) => {
    lines.push(`  - name: ${st.name}`)
    if (st.mode === 'serial') lines.push('    mode: serial')
    if (st.maxParallel) lines.push(`    maxParallel: ${st.maxParallel}`)
    if (st.ignoreFailure) lines.push('    ignoreFailure: true')
    lines.push('    tasks:')
    st.tasks.forEach((t) => {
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
        String(t.script || '').split('\n').forEach((l) => lines.push(`          ${l}`))
      }
    })
  })
  return lines.join('\n')
}

async function applyYaml() {
  yamlSaving.value = true
  try {
    const saved = await App.SavePipelineYAML(yamlText.value, model.id)
    ElMessage.success('YAML 已应用')
    yamlOpen.value = false
    await load()
    await selectPipeline(saved.id, true)
    mode.value = 'edit'
  } catch (e) {
    ElMessage.error(friendlyError(e, 'YAML 应用失败'))
  } finally {
    yamlSaving.value = false
  }
}

// AI 经 MCP 改动流水线时同步刷新列表，不覆盖正在编辑的内容
async function onPipelineChanged() {
  if (!props.active) return
  await load()
  if (mode.value !== 'edit' || !model.id) return
  const latest = pipelines.value.find((p) => p.id === model.id)
  if (!latest) {
    ElMessage.warning('当前流水线已被删除，已退回列表')
    stopPolling()
    currentRun.value = null
    consoleOpen.value = false
    baseline.value = ''
    applyModel(emptyPipeline())
    mode.value = 'list'
    return
  }
  // AI 改过流水线会关闭「允许 AI 运行」，编辑面板必须跟真实状态一致，避免看着是开启其实已关闭
  if (!!latest.allowAIRun !== !!model.allowAIRun) {
    model.allowAIRun = !!latest.allowAIRun
    ElMessage.warning('该流水线已被改动，「允许 AI 运行」已自动关闭，需要时请重新开启')
  }
}

watch(
  () => props.active,
  async (v) => {
    if (!v) {
      stopPolling()
      return
    }
    await load()
    // 编辑中的流水线被外部删除时退回列表
    if (mode.value === 'edit' && model.id && !pipelines.value.some((p) => p.id === model.id)) {
      mode.value = 'list'
      baseline.value = ''
      applyModel(emptyPipeline())
      return
    }
    // 回到本页时若该流水线正在跑（例如 AI 触发），接管实时状态
    if (mode.value === 'edit' && model.id && !currentRun.value) await attachRunningRun(model.id)
  },
  { immediate: true },
)

// 事件监听在 setup 阶段就注册，不等 onMounted：
// 组件用 v-show 常驻，早点订阅才能接住首次渲染前发生的运行事件
offPipelineChanged = EventsOn('pipeline:changed', onPipelineChanged)
offPipelineRun = EventsOn('pipeline:run', onPipelineRun)
offPipelineLog = EventsOn('pipeline:log', onPipelineLog)
offPipelineGate = EventsOn('pipeline:gate', onPipelineGate)
document.addEventListener('visibilitychange', onVisibilityChange)

// 运行记录被清空（收起状态条/切换流水线）时同步收起控制台
watch(currentRun, (run) => {
  if (!run) consoleOpen.value = false
})

onUnmounted(() => {
  stopPolling()
  clearTimeout(schedulePreviewTimer)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  if (typeof offPipelineChanged === 'function') offPipelineChanged()
  if (typeof offPipelineRun === 'function') offPipelineRun()
  if (typeof offPipelineLog === 'function') offPipelineLog()
  if (typeof offPipelineGate === 'function') offPipelineGate()
})

// 从概览跳转进来前的未保存修改确认：
// mode 是 list 时 model 本来就不是用户的草稿，不能因为它弹窗
async function confirmLeaveEdit() {
  if (mode.value !== 'edit' || !dirty.value) return true
  try {
    await ElMessageBox.confirm('当前流水线有未保存的修改，跳转将丢失这些修改，确定继续？', '未保存修改', {
      type: 'warning',
      confirmButtonText: '继续跳转',
      cancelButtonText: '留在当前页',
    })
    return true
  } catch {
    return false
  }
}

// 概览跳转入口：runId 直接展开该次运行；只有 pipelineId 时打开流水线编辑页
async function openTarget(target) {
  const runId = target?.runId || ''
  const pipelineId = target?.pipelineId || ''
  if (!runId && !pipelineId) return
  if (!(await confirmLeaveEdit())) return
  try {
    if (runId) {
      const run = await App.GetPipelineRun(runId)
      if (!run?.id) throw new Error('运行记录不存在')
      // 历史运行可能属于别的流水线：先切过去，再挂上运行详情
      if (run.pipelineId) {
        await selectPipeline(run.pipelineId, true)
        mode.value = 'edit'
      }
      currentRun.value = run
      selected.value = { kind: 'pipeline' }
      inspectorOpen.value = true
      consoleOpen.value = true
      consoleActive.value = 'all'
      if (run.status === 'running' || run.status === 'pending') startPolling()
      else stopPolling()
      return
    }
    mode.value = 'list'
    await load()
    await openRow({ id: pipelineId })
  } catch (e) {
    ElMessage.error(friendlyError(e, '跳转失败'))
  }
}

defineExpose({ openTarget })
</script>

<style scoped>
.pl-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: transparent;
  color: var(--app-text);
}
.page-scroll {
  flex: 1;
  overflow: auto;
  padding: var(--app-space-panel-body);
}
.pl-list-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
.pl-list-tabs :deep(.el-tabs__content) {
  padding: 0;
}
.pl-list-tabs :deep(.el-tab-pane) {
  outline: none;
}
/* 平台外改动提示：内容被手改过，确认前 AI 运行授权已暂停 */
.pl-guard-alert {
  margin-bottom: 10px;
}
.pl-guard-body {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  line-height: 1.6;
}
.pl-empty-tpl {
  padding: 28px 20px 32px;
  text-align: center;
}
.pl-empty-title {
  margin: 0;
  font-size: 15px;
  font-weight: 650;
}
.pl-empty-desc {
  margin: 6px 0 18px;
  font-size: 13px;
  color: var(--muted);
}
.pl-tpl-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 16px;
  text-align: left;
}
.pl-tpl-grid--dialog {
  margin: 0;
}
.pl-tpl-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px;
  border-radius: 10px;
  border: 1px solid var(--hairline, var(--app-border));
  background: transparent;
  cursor: pointer;
  color: inherit;
  text-align: left;
}
.pl-tpl-card:hover:not(:disabled) {
  border-color: color-mix(in oklch, var(--accent) 45%, var(--app-border));
}
.pl-tpl-card:disabled { opacity: 0.6; cursor: wait; }
.pl-tpl-card strong { font-size: 13px; font-weight: 650; }
.pl-tpl-card span { font-size: 12px; color: var(--muted); line-height: 1.45; }
.pl-review-loading { padding: 24px; color: var(--muted); }
.pl-review-headline {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
}
.pl-review-err {
  margin: 0 0 12px;
  padding: 8px 10px;
  border-radius: 8px;
  background: color-mix(in oklch, var(--danger) 10%, transparent);
  color: var(--danger);
  font-size: 12px;
  line-height: 1.45;
}
.pl-review-dl {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 12px;
  margin: 0 0 16px;
}
.pl-review-dl div { display: flex; flex-direction: column; gap: 2px; }
.pl-review-dl dt { font-size: 11px; color: var(--muted); }
.pl-review-dl dd { margin: 0; font-size: 12px; }
.pl-review-h {
  margin: 0 0 8px;
  font-size: 12px;
  font-weight: 650;
  color: var(--muted);
}
.pl-review-tasks {
  list-style: none;
  margin: 0 0 16px;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pl-review-tasks li {
  padding: 10px;
  border-radius: 8px;
  border: 1px solid var(--hairline, var(--app-border));
}
.pl-review-tasks strong { display: block; font-size: 12px; margin-bottom: 4px; }
.pl-review-tasks span { font-size: 11px; color: var(--muted); }
.pl-review-tasks pre {
  margin: 8px 0 0;
  max-height: 160px;
  overflow: auto;
  font-size: 11px;
  white-space: pre-wrap;
  word-break: break-word;
}
.pl-review-actions { display: flex; gap: 8px; }
.pl-list-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.pl-search {
  width: 240px;
}
.pl-sleep-switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  background: var(--app-panel-bg, transparent);
}
.pl-sleep-label {
  font-size: 12px;
  color: var(--app-text);
  white-space: nowrap;
  user-select: none;
}
.pl-row-name {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.pl-row-title {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  flex-shrink: 0;
}
.pl-dot.off {
  background: var(--app-text-muted);
  opacity: 0.6;
}
.pl-row-run {
  display: flex;
  align-items: center;
  gap: 6px;
}
.pl-muted {
  color: var(--app-text-muted);
}
.pl-var-chip {
  font-size: 10px;
  font-weight: 600;
  padding: 0 6px;
  border-radius: 9px;
  color: var(--warning);
  background: color-mix(in oklch, var(--warning) 14%, transparent);
  border: 1px solid color-mix(in oklch, var(--warning) 36%, transparent);
}
.pl-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-panel-bg);
  flex-wrap: wrap;
  flex-shrink: 0;
}
.pl-toolbar-left,
.pl-toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.pref-list {
  list-style: none;
  margin: 12px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 320px;
  overflow: auto;
}
.pref-list li {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 12px;
  line-height: 1.5;
}
.pref-badge {
  flex-shrink: 0;
  padding: 0 6px;
  border-radius: 4px;
  font-size: 11px;
  line-height: 18px;
}
.pref-list li.error .pref-badge {
  background: var(--el-color-danger-light-8);
  color: var(--el-color-danger);
}
.pref-list li.warn .pref-badge {
  background: var(--el-color-warning-light-8);
  color: var(--el-color-warning);
}
.pref-where {
  flex-shrink: 0;
  color: var(--app-text);
  font-weight: 600;
}
.pref-msg {
  color: var(--app-text-secondary);
  word-break: break-all;
}
.pref-empty {
  margin: 12px 0 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}
.pl-back {
  margin-right: 2px;
}
.pl-name {
  width: 220px;
}
.pl-unsaved {
  font-size: 11px;
  color: var(--warning);
  border: 1px solid color-mix(in oklch, var(--warning) 45%, transparent);
  border-radius: var(--r-md);
  padding: 0 6px;
  line-height: 16px;
}
.btn-ico {
  margin-right: 4px;
}
/* 平台外改动：比「未保存」更醒目，提示需要人工确认 */
.pl-tampered {
  color: var(--danger);
  border-color: color-mix(in oklch, var(--danger) 55%, transparent);
  background: color-mix(in oklch, var(--danger) 10%, transparent);
  font-weight: 600;
}
.pl-runbar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 14px;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-inset-bg);
  font-size: 12px;
  flex-shrink: 0;
}
.pl-runbar.failed {
  background: color-mix(in oklch, var(--danger) 10%, var(--surface));
}
.pl-runbar.success {
  background: color-mix(in oklch, var(--accent) 10%, var(--surface));
}
.pl-runbar-id {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  font-size: 11px;
  color: var(--app-text-muted);
}
.pl-runbar-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-runbar-vars {  flex-shrink: 0;
  font-size: 10.5px;
  padding: 1px 7px;
  border-radius: 9px;
  color: var(--warning);
  background: color-mix(in oklch, var(--warning) 14%, transparent);
  border: 1px solid color-mix(in oklch, var(--warning) 36%, transparent);
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-runbar-spacer {
  flex: 1;
}
.pl-main {
  flex: 1;
  min-height: 0;
  display: flex;
}
.pl-work {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.pl-live-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
  margin-right: 5px;
  animation: pl-live 1.2s ease-in-out infinite;
}
@keyframes pl-live {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.3;
  }
}
.pl-gate-msg {
  margin: 8px 0;
  padding: 10px 12px;
  max-height: 180px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 12px;
  line-height: 1.5;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-inset-bg);
}
.pl-gate-vars {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 10px 0 4px;
}
.pl-gate-var {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.pl-gate-var-label {
  font-size: 12px;
  color: var(--app-text-secondary, #666);
}
.pl-gate-var-label em {
  margin-left: 6px;
  font-style: normal;
  font-size: 11px;
  color: var(--el-color-danger);
}
.pl-hint {
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-mono {
  font-family: var(--app-font-mono, ui-monospace, monospace);
}
.pl-err {
  color: var(--danger);
}
.yaml-toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
}
.pl-code :deep(textarea) {
  font-family: var(--app-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: 12px;
  line-height: 1.55;
}
.pl-sched { display: flex; flex-direction: column; gap: 10px; }
.pl-row-sched { display: flex; flex-direction: column; align-items: flex-start; gap: 3px; }
.pl-next-run { font-size: 11px; color: var(--app-text-muted); white-space: nowrap; }
.pl-sched-off { font-size: 11.5px; color: var(--app-text-muted); border-bottom: 1px dashed var(--app-border); cursor: default; }
.pl-sched-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.pl-sched-label { min-width: 48px; font-size: 12px; color: var(--app-text-secondary); }
.pl-cron-echo { margin: 6px 0 0; display: flex; align-items: center; gap: 4px; flex-wrap: wrap; }
.pl-cron-echo code {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  font-size: 11.5px;
  padding: 1px 6px;
  border-radius: 4px;
  border: 1px solid var(--app-border);
  background: var(--app-inset-bg, rgba(127, 127, 127, 0.08));
}
.pl-sched-preview-head {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}
.pl-sched-next-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 200px;
  overflow: auto;
}
.pl-sched-next {
  display: grid;
  grid-template-columns: 22px 1fr auto auto;
  gap: 8px;
  align-items: baseline;
  font-size: 11.5px;
}
.pl-sched-next-i {
  color: var(--app-text-muted);
  font-family: var(--app-font-mono, ui-monospace, monospace);
}
.pl-sched-next-time {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  color: var(--app-text);
}
.pl-sched-next-rel {
  color: var(--app-accent-color, var(--el-color-primary));
  font-weight: 600;
}
.pl-sched-next-wd {
  color: var(--app-text-muted);
}
.pl-sched-preview {
  border: 1px dashed var(--app-border);
  border-radius: 6px;
  padding: 8px 10px;
  font-size: 11.5px;
}
.pl-catchup-tip { margin: 0; line-height: 1.5; }
.hist-filter {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}
</style>
