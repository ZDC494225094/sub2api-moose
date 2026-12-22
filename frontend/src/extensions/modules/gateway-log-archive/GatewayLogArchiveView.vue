<template>
  <AppLayout>
    <div class="mx-auto w-full max-w-7xl space-y-5">
      <header class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div class="min-w-0">
          <h1 class="text-2xl font-bold tracking-tight text-gray-900 dark:text-white sm:text-[28px]">网关日志存储</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">按模型聚合会话 JSONL，上传到所有启用的目标桶。</p>
        </div>
        <div class="flex shrink-0 gap-2">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="refreshAll">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': busy }" />刷新
          </button>
          <button type="button" class="btn btn-primary" :disabled="busy || !status?.running" @click="flush">
            <Icon name="upload" size="sm" />立即结束写入并上传
          </button>
        </div>
      </header>

      <div
        class="flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-xl border border-gray-100 bg-white/70 px-4 py-2.5 text-sm text-gray-500 shadow-sm dark:border-dark-700/60 dark:bg-dark-800/40 dark:text-dark-400"
        data-testid="status-strip"
      >
        <span class="inline-flex items-center gap-2 font-medium" :class="status?.capturing ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-600 dark:text-dark-300'">
          <span class="h-2 w-2 rounded-full" :class="status?.capturing ? 'animate-pulse bg-emerald-500' : 'bg-gray-400'" />
          {{ !status ? '读取中' : status.capturing ? '正在采集' : '未在采集' }}
        </span>
        <template v-if="status">
          <span v-if="status.reason" class="text-amber-600 dark:text-amber-400">{{ status.reason }}</span>
          <template v-if="status.node_id">
            <span class="text-gray-300 dark:text-dark-600" aria-hidden="true">·</span>
            <span :title="status.node_id">当前节点 <span class="font-mono text-gray-800 dark:text-gray-200">{{ status.node_id.slice(0, 8) }}</span></span>
          </template>
          <span class="text-gray-300 dark:text-dark-600" aria-hidden="true">·</span>
          <span>今日 <span class="font-mono text-gray-800 dark:text-gray-200">{{ status.today }}</span></span>
          <span class="text-gray-300 dark:text-dark-600" aria-hidden="true">·</span>
          <span>剩余空间 <span class="font-mono text-gray-800 dark:text-gray-200">{{ status.disk_free_bytes >= 0 ? formatBytes(status.disk_free_bytes) : '未知' }}</span></span>
          <span class="text-gray-300 dark:text-dark-600" aria-hidden="true">·</span>
          <span class="flex min-w-0 gap-1" :title="status.data_dir">
            <span class="shrink-0">数据目录</span><span class="max-w-[16rem] truncate font-mono text-gray-800 dark:text-gray-200">{{ status.data_dir }}</span>
          </span>
        </template>
      </div>

      <p v-if="status?.rustfs_fallback" role="status" class="flex items-start gap-2 rounded-xl bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-300">
        <Icon name="exclamationTriangle" size="sm" class="mt-0.5 shrink-0" />
        <span class="min-w-0 break-words">
          此节点正在使用本地回退，RustFS 恢复后自动补传。
          <template v-if="status.rustfs_probe">上次 RustFS 探测（{{ formatTime(status.rustfs_probe.at) }}）：{{ status.rustfs_probe.error || '成功' }}</template>
        </span>
      </p>
      <p v-if="error" role="alert" class="flex items-start gap-2 rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">
        <Icon name="exclamationCircle" size="sm" class="mt-0.5 shrink-0" /><span class="min-w-0 break-words">{{ error }}</span>
      </p>
      <p v-if="notice" role="status" class="flex items-start gap-2 rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700 dark:bg-emerald-950/30 dark:text-emerald-300">
        <Icon name="checkCircle" size="sm" class="mt-0.5 shrink-0" /><span class="min-w-0 break-words">{{ notice }}</span>
      </p>

      <section v-if="status" class="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <button type="button" class="card gla-stat" @click="tab = 'stats'">
          <span class="gla-stat-icon"><Icon name="cloud" size="md" /></span>
          <span class="min-w-0">
            <span class="gla-stat-label">已上传总量</span>
            <span class="gla-stat-value">{{ formatBytes(status.uploaded_bytes) }}</span>
            <span class="gla-stat-sub">{{ status.uploaded_bundles.toLocaleString() }} 个文件 · <span class="text-primary-600 dark:text-primary-400">按模型查看 ›</span></span>
          </span>
        </button>
        <button type="button" class="card gla-stat" @click="tab = 'buckets'">
          <span class="gla-stat-icon"><Icon name="database" size="md" /></span>
          <span class="min-w-0">
            <span class="gla-stat-label">可用存储桶</span>
            <span class="gla-stat-value" :class="{ '!text-amber-600 dark:!text-amber-400': !status.storage_buckets }">{{ status.storage_buckets }}</span>
            <span class="gla-stat-sub">共 {{ buckets.length }} 个 · 各桶独立重试 ›</span>
          </span>
        </button>
        <div class="card gla-stat">
          <span class="gla-stat-icon"><Icon name="users" size="md" /></span>
          <span class="min-w-0">
            <span class="gla-stat-label">活跃会话</span>
            <span class="gla-stat-value">{{ status.active_sessions }}</span>
            <span class="gla-stat-sub">待写入 {{ status.queued_exchanges + status.pending_flushes }} 条</span>
          </span>
        </div>
        <div class="card gla-stat">
          <span class="gla-stat-icon"><Icon name="clock" size="md" /></span>
          <span class="min-w-0">
            <span class="gla-stat-label">本次运行</span>
            <span class="gla-stat-value">{{ status.sessions_archived.toLocaleString() }} <small class="text-sm font-semibold">个会话</small></span>
            <span class="gla-stat-sub !whitespace-normal">
              采集 {{ status.captured.toLocaleString() }} · <template v-if="status.skipped_user != null">按用户跳过 {{ status.skipped_user }} · </template>丢弃 {{ status.dropped }} ·
              <span :class="{ 'text-red-600 dark:text-red-400': status.upload_errors > 0 }">上传失败 {{ status.upload_errors }}</span>
            </span>
          </span>
        </div>
      </section>

      <p v-if="status?.last_error" class="break-words rounded-xl bg-red-50 px-4 py-2.5 text-xs text-red-700 dark:bg-red-950/30 dark:text-red-300">
        最近错误（{{ formatTime(status.last_error_at) }}）：{{ status.last_error }}
      </p>

      <div class="card sticky top-16 z-20 flex flex-col gap-4 p-4 lg:flex-row lg:items-center" data-testid="upload-progress">
        <div class="flex min-w-0 items-center gap-3 lg:w-80 lg:shrink-0">
          <span class="gla-stat-icon !h-10 !w-10"><Icon name="document" size="md" /></span>
          <div class="min-w-0">
            <p class="text-sm font-semibold text-gray-900 dark:text-white">当前节点上传进度</p>
            <p class="break-all text-sm text-gray-600 dark:text-dark-300">
              <template v-if="upload">正在上传 {{ upload.file_name }}<template v-if="upload.bucket"> → {{ upload.bucket }}</template></template>
              <template v-else>{{ progressLabel }}</template>
            </p>
          </div>
        </div>
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <span class="font-mono text-xs text-gray-600 dark:text-dark-300">
              <template v-if="upload && upload.total > 0">存储桶已确认 {{ formatBytes(upload.sent) }} / {{ formatBytes(upload.total) }}</template>
              <template v-else-if="upload">存储桶已确认 {{ formatBytes(upload.sent) }} · 总大小待确定</template>
              <template v-else>上传进度</template>
            </span>
            <span v-if="upload && upload.total > 0" class="text-base font-semibold tabular-nums text-gray-900 dark:text-white">{{ uploadPercent.toFixed(2) }}%</span>
          </div>
          <div class="progress mt-2" role="progressbar" aria-label="当前节点上传进度" aria-valuemin="0" aria-valuemax="100"
               :aria-valuenow="progressIndeterminate ? undefined : uploadPercent" :aria-valuetext="progressLabel">
            <div class="progress-bar" :class="{ 'progress-indeterminate': progressIndeterminate }" :style="progressIndeterminate ? undefined : { width: uploadPercent + '%' }" />
          </div>
          <p v-if="upload" class="mt-2 break-words text-xs text-gray-500 dark:text-dark-400">
            <template v-if="upload.phase">{{ upload.phase }} · </template>
            已交给网络传输 {{ formatBytes(upload.body_bytes ?? 0) }}（含重传）
            <template v-if="uploadRate !== null"> · 速度 {{ formatBytes(uploadRate) }}/s</template>
            <template v-if="uploadEta"> · 预计剩余 {{ uploadEta }}</template>
            <template v-if="uploadElapsed"> · 本次已用 {{ uploadElapsed }}</template>
            <template v-if="upload.attempt"> · 第 {{ upload.attempt }} 次尝试</template>
            <template v-if="upload.part_retries"> · 分片重试 {{ upload.part_retries }} 次</template>
            <template v-if="status"> · 字节进度来自当前节点 {{ status.node_id }}</template>
          </p>
        </div>
        <button v-if="upload && !upload.delivery" type="button" class="btn btn-ghost btn-sm shrink-0 self-start text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-950/30 lg:self-center" :disabled="busy" @click="askDelete(uploadingBundle)">
          删除此文件
        </button>
      </div>

      <nav class="tabs max-w-full overflow-x-auto sm:w-fit" role="tablist">
        <button
          v-for="item in tabs"
          :key="item.key"
          type="button"
          role="tab"
          class="tab whitespace-nowrap sm:px-6"
          :class="{ 'tab-active': tab === item.key }"
          :aria-selected="tab === item.key"
          @click="tab = item.key"
        >{{ item.label }}<span v-if="item.key === 'buckets' && buckets.length" class="ml-1.5 text-xs opacity-70">{{ buckets.length }}</span></button>
      </nav>

      <!-- Capture settings -->
      <section v-if="tab === 'capture' && form" class="grid gap-4 lg:grid-cols-5">
        <div class="space-y-4 lg:col-span-3">
          <div class="card p-5">
            <h2 class="gla-card-title">采集范围</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">需同时在「二开插件管理」中启用本扩展，并至少启用一个存储桶。</p>
            <div class="mt-3 divide-y divide-gray-100 dark:divide-dark-700">
              <div class="setting-row">
                <div class="min-w-0">
                  <p class="setting-title">开启采集</p>
                  <p class="setting-desc">记录网关对话接口的原始请求与返回</p>
                </div>
                <Toggle v-model="form.capture_enabled" />
              </div>
              <div class="setting-row">
                <div class="min-w-0">
                  <p class="setting-title">只存储成功的请求</p>
                  <p class="setting-desc">仅保存 2xx 响应。排查完整执行链路时建议关闭，以保留错误请求和重试前的失败轮次。</p>
                </div>
                <Toggle v-model="form.success_only" />
              </div>
              <div class="setting-row">
                <div class="min-w-0">
                  <p class="setting-title">上传时脱敏个人信息（存储桶默认值）</p>
                  <p class="setting-desc">默认开启。识别邮箱、手机号、身份证号，以及明确标注的姓名、住址、银行卡号等个人信息；其他内容保留。仅在后台上传时处理，不修改正常请求与响应。</p>
                  <p class="setting-desc mt-1">每个存储桶可覆盖此设置。本地待上传日志保留原文；上传后的预览读取主归档。规则无法识别所有自然语言中的个人信息。</p>
                </div>
                <Toggle v-model="form.redact_pii" aria-label="上传时脱敏个人信息" />
              </div>
              <div class="py-3">
                <p class="setting-title">排除日志留存的用户</p>
                <p class="setting-desc mb-2">所选用户的所有 API Key 仍可正常请求。生效后不再采集其请求和响应，也不会写入本地、RustFS 或目标存储桶。已采集的数据不受影响。</p>
                <ExcludedUsersEditor v-if="form.excluded_user_ids" v-model="form.excluded_user_ids" />
                <p v-else class="text-sm text-amber-600">当前节点不支持按用户排除，请先升级所有网关节点。</p>
              </div>
            </div>
          </div>

          <div v-if="form.redact_scope || form.detector" class="card space-y-4 p-5">
            <h2 class="gla-card-title">脱敏设置</h2>
            <div v-if="form.redact_scope">
              <p class="setting-title">脱敏范围</p>
              <div class="tabs mt-2 w-fit" role="radiogroup" aria-label="脱敏范围">
                <button type="button" class="tab" role="radio" :aria-checked="form.redact_scope === 'all'" :class="{ 'tab-active': form.redact_scope === 'all' }" @click="form.redact_scope = 'all'">全部内容</button>
                <button type="button" class="tab" role="radio" :aria-checked="form.redact_scope === 'natural_language'" :class="{ 'tab-active': form.redact_scope === 'natural_language' }" @click="form.redact_scope = 'natural_language'">仅自然语言</button>
              </div>
              <p class="setting-desc mt-2">
                「仅自然语言」只处理用户、助手和系统消息里的文字；工具调用参数、工具返回结果、执行的命令和代码原样上传，内置规则和模型脱敏都会跳过它们，同时减少送检量。
                注意：工具返回结果中可能含有读取到的文件、网页或数据库内容里的个人信息。
              </p>
            </div>
            <DetectorSettings
              v-if="form.detector"
              v-model="form.detector"
              :key-set="!!form.detector_api_key_set"
              :status="status?.detector"
              :disabled="busy"
            />
          </div>

          <div class="card p-5">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <h2 class="gla-card-title">模型规则</h2>
              <button type="button" class="btn btn-secondary btn-sm" @click="addRule"><Icon name="plus" size="sm" />添加规则</button>
            </div>
            <div class="tabs mt-3 w-fit">
              <button type="button" class="tab" :class="{ 'tab-active': form.mode === 'all' }" @click="form.mode = 'all'">全量存储所有模型</button>
              <button type="button" class="tab" :class="{ 'tab-active': form.mode === 'selected' }" @click="form.mode = 'selected'">只存储指定模型</button>
            </div>
            <div class="mt-3 overflow-hidden rounded-xl border border-gray-100 dark:border-dark-700">
              <div class="grid grid-cols-[minmax(0,1fr)_minmax(0,11rem)_2.5rem] gap-2 bg-gray-50 px-3 py-2 text-xs font-medium text-gray-600 dark:bg-dark-800/60 dark:text-dark-300">
                <span>模型匹配规则</span><span>归档文件名</span><span />
              </div>
              <div v-if="!form.rules.length" class="px-4 py-6 text-center text-sm text-gray-500 dark:text-dark-400">
                {{ form.mode === 'selected' ? '“指定模型”模式至少需要一条规则' : '暂无规则，所有模型按原名打包' }}
              </div>
              <div
                v-for="(rule, i) in form.rules"
                :key="i"
                class="grid grid-cols-[minmax(0,1fr)_minmax(0,11rem)_2.5rem] items-center gap-2 border-t border-gray-100 px-3 py-2 dark:border-dark-700"
              >
                <input v-model="rule.pattern" class="input !py-1.5 font-mono" placeholder="claude-opus-5*" :aria-label="`规则 ${i + 1} 模型`" />
                <input v-model="rule.alias" class="input !py-1.5 font-mono" placeholder="如 Opus5" :aria-label="`规则 ${i + 1} 归档文件名`" />
                <button type="button" class="btn btn-ghost btn-sm !px-2" :aria-label="`删除规则 ${i + 1}`" @click="form.rules.splice(i, 1)">
                  <Icon name="trash" size="sm" />
                </button>
              </div>
            </div>
            <p class="setting-desc mt-2">
              按客户端请求的模型名匹配，支持 * 通配（不区分大小写）。「归档文件名」相同的模型合并到同一个 JSONL，留空用模型名；全量模式下规则只用于合并命名。
            </p>
          </div>
        </div>

        <div class="space-y-4 lg:col-span-2">
          <div class="card p-5">
            <h2 class="gla-card-title">文件与保留</h2>
            <div class="mt-3 divide-y divide-gray-100 dark:divide-dark-700">
              <label class="retention-row">
                <span class="min-w-0"><span class="setting-title block">单个 JSONL 上限</span></span>
                <span class="unit-input"><input v-model.number="fileSizeGB" type="number" min="0.0625" max="1024" step="1" class="input" aria-label="单个 JSONL 上限（GB）" /><span>GB</span></span>
              </label>
              <label class="retention-row">
                <span class="min-w-0"><span class="setting-title block">会话空闲结束</span></span>
                <span class="unit-input"><input v-model.number="idleMinutes" type="number" min="1" class="input" aria-label="会话空闲结束（分钟）" /><span>分钟</span></span>
              </label>
              <label class="retention-row">
                <span class="min-w-0">
                  <span class="setting-title block">请求/响应体上限</span>
                  <span class="setting-desc block">仅限制日志副本，超限标记截断，不影响客户端请求；最高 256 MB。</span>
                </span>
                <span class="unit-input"><input v-model.number="form.max_body_mb" type="number" min="1" max="256" class="input" aria-label="请求/响应体上限（MB）" /><span>MB</span></span>
              </label>
              <label class="retention-row">
                <span class="min-w-0">
                  <span class="setting-title block">上传后本地保留</span>
                  <span class="setting-desc block">0 为上传后立即清理。本地直传会等所有目标桶上传完成。</span>
                </span>
                <span class="unit-input"><input v-model.number="form.keep_local_hours" type="number" min="0" class="input" aria-label="上传后本地保留（小时）" /><span>小时</span></span>
              </label>
              <label class="retention-row">
                <span class="min-w-0">
                  <span class="setting-title block">后台索引保留</span>
                  <span class="setting-desc block">不影响上传统计</span>
                </span>
                <span class="unit-input"><input v-model.number="form.entry_retention_days" type="number" min="1" class="input" aria-label="后台索引保留（天）" /><span>天</span></span>
              </label>
              <label class="retention-row">
                <span class="min-w-0"><span class="setting-title block">磁盘低于此值暂停采集</span></span>
                <span class="unit-input"><input v-model.number="form.min_free_disk_gb" type="number" min="0" class="input" aria-label="磁盘低于此值暂停采集（GB）" /><span>GB</span></span>
              </label>
            </div>
            <p class="setting-desc mt-3">默认聚合到 10 GB，达到上限、跨天或手动结束写入时上传；会话结束后继续追加，减少小文件。</p>
          </div>

          <div class="card p-5">
            <h2 class="gla-card-title">写入中的归档文件</h2>
            <div class="mt-3 overflow-hidden rounded-xl border border-gray-100 dark:border-dark-700">
              <table class="table text-xs">
                <thead>
                  <tr><th>文件名</th><th>当前大小</th><th>会话</th><th>状态</th></tr>
                </thead>
                <tbody>
                  <tr v-if="!status?.open_bundles?.length">
                    <td colspan="4" class="py-6 text-center text-gray-500 dark:text-dark-400">当前节点没有写入中的文件</td>
                  </tr>
                  <tr v-for="b in status?.open_bundles || []" :key="b.id">
                    <td class="break-all font-medium text-gray-800 dark:text-gray-200" :title="`${b.day}/${b.file_name}`">{{ b.file_name }}</td>
                    <td class="whitespace-nowrap tabular-nums">{{ formatBytes(b.size_bytes) }}</td>
                    <td class="tabular-nums">{{ b.entry_count }}</td>
                    <td><span class="badge badge-primary whitespace-nowrap">写入中</span></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <div class="card flex flex-wrap items-center justify-end gap-3 px-5 py-3 lg:col-span-5">
          <span v-if="form.updated_at" class="mr-auto text-xs text-gray-500 dark:text-dark-400">最后保存 {{ formatTime(form.updated_at) }}</span>
          <button type="button" class="btn btn-primary" :disabled="busy" @click="saveConfig">保存采集配置</button>
        </div>
      </section>

      <BucketsPanel v-if="tab === 'buckets'" :today="today" @changed="onBucketsChanged" />

      <section v-if="tab === 'stats'" class="space-y-4">
        <DayStatsChart :retention-days="form?.entry_retention_days" />
        <ModelStatsPanel :buckets="buckets" @view-bundles="viewModelBundles" />
        <UploadStatsPanel v-if="status?.upload_stats" :status="status" :detector-enabled="!!status.detector?.enabled && form?.detector?.enabled !== false" />
      </section>

      <!-- Bundles -->
      <section v-if="tab === 'bundles'" class="card overflow-hidden">
        <div class="space-y-4 p-5">
          <h2 class="gla-title">归档文件</h2>
          <div class="gla-filters">
            <label class="gla-filter"><span class="gla-filter-label">日期</span><input v-model="bundleFilter.day" type="date" class="input w-44" aria-label="日期" /></label>
            <label class="gla-filter min-w-[16rem] flex-1">
              <span class="gla-filter-label">模型 / 归档文件名</span>
              <input v-model="bundleFilter.model" class="input" placeholder="请输入模型名称或归档文件名" aria-label="模型" @keyup.enter="loadBundles(1)" />
            </label>
            <select v-model="bundleFilter.status" class="input w-36" aria-label="状态">
              <option value="">全部状态</option>
              <option v-for="(label, key) in statusLabels" :key="key" :value="key">{{ label }}</option>
            </select>
            <button type="button" class="btn btn-primary" @click="loadBundles(1)"><Icon name="search" size="sm" />查询</button>
          </div>
        </div>
        <div class="overflow-x-auto border-t border-gray-100 dark:border-dark-700">
          <table class="table min-w-[1040px]">
            <thead>
              <tr>
                <th>日期</th>
                <th>文件</th>
                <th>状态</th>
                <th>会话数</th>
                <th>大小</th>
                <th>存储位置</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!bundles.items.length">
                <td colspan="7" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">暂无归档文件</td>
              </tr>
              <template v-for="b in bundles.items" :key="b.id">
                <tr>
                  <td class="whitespace-nowrap tabular-nums">{{ b.day }}</td>
                  <td>
                    <span class="flex items-center gap-2 font-medium text-gray-900 dark:text-white">
                      <Icon name="document" size="sm" class="gla-file-icon" /><span class="break-all">{{ b.file_name }}</span>
                    </span>
                  </td>
                  <td class="min-w-[11rem]">
                    <span v-if="b.delete_requested_at" class="badge badge-gray"><Icon name="trash" size="xs" />删除中</span>
                    <span v-else class="badge" :class="statusBadge(b.status)"><Icon :name="statusIcon(b.status)" size="xs" />{{ statusLabels[b.status] || b.status }}</span>
                    <div v-if="!b.delete_requested_at && status?.uploading?.bundle_id === b.id" class="mt-1.5 w-44" data-testid="row-progress">
                      <p v-if="upload?.delivery" class="text-xs text-gray-500 dark:text-dark-400">正在上传至 {{ upload.bucket }}</p>
                      <div class="progress !h-1.5"><div class="progress-bar" :class="{ 'progress-indeterminate': progressIndeterminate }" :style="progressIndeterminate ? undefined : { width: uploadPercent + '%' }" /></div>
                      <p class="mt-0.5 font-mono text-xs text-gray-500 dark:text-dark-400">
                        {{ progressLabel }}<template v-if="uploadRate !== null"> · {{ formatBytes(uploadRate) }}/s</template>
                      </p>
                    </div>
                    <div v-else-if="!b.delete_requested_at && b.status === 'uploading'" class="mt-1.5 w-44">
                      <div class="progress !h-1.5"><div class="progress-bar progress-indeterminate" /></div>
                      <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">由节点 {{ b.node_id }} 上传</p>
                    </div>
                    <p v-if="b.delete_requested_at && staleDelete(b)" class="mt-1 max-w-xs text-xs text-amber-700 dark:text-amber-400" data-testid="stale-delete">
                      节点 {{ b.node_id }} 超过 {{ FORGET_AFTER_MIN }} 分钟未完成清理，可能已不在运行
                    </p>
                    <p v-else-if="b.delete_requested_at" class="mt-1 max-w-xs text-xs text-gray-500 dark:text-dark-400">节点 {{ b.node_id }} 正在清理本地数据</p>
                    <p v-else-if="b.last_error" class="mt-1 max-w-xs break-words text-xs text-red-600 dark:text-red-400" :title="b.last_error">
                      {{ shortError(b.last_error) }}
                    </p>
                  </td>
                  <td class="tabular-nums">{{ b.entry_count }}</td>
                  <td class="whitespace-nowrap tabular-nums">{{ formatBytes(b.size_bytes) }}</td>
                  <td class="max-w-xs text-xs">
                    <template v-if="b.object_key && b.bucket">
                      <p class="text-sm font-medium text-gray-800 dark:text-gray-200">{{ bucketLabel(b) }}</p>
                      <p class="break-all font-mono text-gray-500 dark:text-dark-400">s3://{{ b.bucket }}/{{ b.object_key }}</p>
                      <p class="text-gray-500 dark:text-dark-400">由节点 {{ b.node_id }} 上传</p>
                    </template>
                    <span v-else class="text-gray-400">—</span>
                  </td>
                  <td>
                    <div class="gla-links !justify-start">
                      <button type="button" class="gla-link" @click="openBundle(b)">查看数据</button>
                      <button v-if="b.status === 'uploaded'" type="button" class="gla-link" @click="download(b)">下载</button>
                      <button v-if="b.status === 'uploaded'" type="button" class="gla-link" :aria-expanded="!!deliveries[b.id]" @click="toggleDeliveries(b)">转存状态</button>
                      <button v-if="b.status === 'failed' && !b.local_deleted && b.sealed_at && !b.delete_requested_at" type="button" class="gla-link" @click="retry(b)">重试上传</button>
                      <button v-if="canDelete(b)" type="button" class="gla-link gla-link-danger" @click="askDelete(b)">删除</button>
                      <button v-if="b.delete_requested_at && staleDelete(b)" type="button" class="gla-link gla-link-danger" @click="forgetting = b">移除索引</button>
                    </div>
                  </td>
                </tr>
                <tr v-if="deliveries[b.id]" class="!bg-transparent">
                  <td colspan="7" class="!pt-0">
                    <div class="flex flex-wrap items-start gap-x-6 gap-y-2 rounded-xl bg-gray-50 px-4 py-3 dark:bg-dark-800/60">
                      <span class="shrink-0 text-sm font-semibold text-gray-700 dark:text-gray-200">转存状态</span>
                      <p v-if="!deliveries[b.id].length" class="text-sm text-gray-500 dark:text-dark-400">无转存任务</p>
                      <ul v-else class="grid min-w-0 flex-1 gap-1.5">
                        <li v-for="copy in deliveries[b.id]" :key="copy.bucket_id" class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                          <span class="inline-flex min-w-[8rem] items-center gap-1.5 text-gray-700 dark:text-gray-200" :title="copy.object_key"><Icon name="database" size="sm" class="text-gray-400" />{{ deliveryLabel(copy.bucket_id) }}</span>
                          <span class="badge" :class="deliveryBadge(copy.status)"><Icon :name="copy.status === 'uploaded' ? 'checkCircle' : 'clock'" size="xs" />{{ copy.status === 'uploaded' ? '上传完成' : copy.status === 'failed' ? '重试中' : '待上传' }}</span>
                          <span v-if="copy.last_error" class="min-w-0 break-words text-xs text-red-600 dark:text-red-400">{{ shortError(copy.last_error) }}</span>
                        </li>
                      </ul>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <Pager :page="bundles.page" :total="bundles.total" :size="bundles.page_size" @change="loadBundles" />
      </section>

      <!-- Entries -->
      <section v-if="tab === 'entries'" class="space-y-4">
        <div>
          <h2 class="gla-title">会话数据</h2>
          <p class="gla-desc">
            每条记录是一个节点的会话片段。「合并会话导出」汇总同一用户、API Key 与会话 ID 在各节点、日期和模型下已上传的片段，并还原流式 assistant、工具调用和签名。
            活跃会话、未上传或已清理索引的数据不代表已收齐；导出附带完整性诊断，无法补回未采集的内容。
          </p>
        </div>
        <div class="gla-filters">
          <label class="gla-filter"><span class="gla-filter-label">日期</span><input v-model="entryFilter.day" type="date" class="input w-44" aria-label="日期" /></label>
          <label class="gla-filter"><span class="gla-filter-label">模型</span><input v-model="entryFilter.model" class="input w-44" placeholder="全部模型" aria-label="模型" @keyup.enter="loadEntries(1)" /></label>
          <label class="gla-filter"><span class="gla-filter-label">会话 ID</span><input v-model="entryFilter.session_id" class="input w-56" placeholder="请输入会话 ID" aria-label="会话 ID" @keyup.enter="loadEntries(1)" /></label>
          <label class="gla-filter"><span class="gla-filter-label">用户 ID</span><input v-model.number="entryFilter.user_id" type="number" min="0" class="input w-36" placeholder="请输入用户 ID" aria-label="用户 ID" @keyup.enter="loadEntries(1)" /></label>
          <button type="button" class="btn btn-primary" @click="loadEntries(1)"><Icon name="search" size="sm" />查询</button>
        </div>
        <span v-if="entryFilter.bundle_id" class="inline-flex items-center gap-1.5 rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-sm text-gray-700 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200">
          归档文件 #{{ entryFilter.bundle_id }}
          <button type="button" class="text-gray-400 hover:text-gray-700 dark:hover:text-white" aria-label="清除归档文件筛选" @click="clearBundleFilter"><Icon name="x" size="xs" /></button>
        </span>
        <div class="card overflow-hidden">
          <div class="overflow-x-auto">
            <table class="table min-w-[1080px]">
              <thead>
                <tr>
                  <th>归档文件 / 文件</th>
                  <th>会话 ID</th>
                  <th>模型</th>
                  <th>轮次</th>
                  <th>大小</th>
                  <th>用户 / Key</th>
                  <th>时间</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!entries.items.length">
                  <td colspan="8" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">暂无数据</td>
                </tr>
                <tr v-for="e in entries.items" :key="e.id">
                  <td class="whitespace-nowrap">
                    <span class="flex items-center gap-2">
                      <Icon name="document" size="sm" class="gla-file-icon" />
                      <span class="min-w-0">
                        <span class="block text-sm font-medium text-gray-900 dark:text-white" :title="`${e.day}/${e.file_name}`">{{ e.file_name }}</span>
                        <span class="block font-mono text-xs text-gray-500 dark:text-dark-400">{{ e.entry_name }}</span>
                      </span>
                    </span>
                  </td>
                  <td class="max-w-[14rem] break-all font-mono text-xs">{{ e.session_id || '—' }}</td>
                  <td class="text-sm">{{ e.model }}</td>
                  <td class="tabular-nums">{{ e.exchange_count }}</td>
                  <td class="whitespace-nowrap tabular-nums">{{ formatBytes(e.uncompressed_size) }}</td>
                  <td class="whitespace-nowrap font-mono text-xs">#{{ e.user_id }} / #{{ e.api_key_id }}</td>
                  <td class="whitespace-nowrap text-xs tabular-nums">
                    <span class="text-gray-500 dark:text-dark-400">开始：</span>{{ formatTime(e.started_at) }}<br />
                    <span class="text-gray-500 dark:text-dark-400">结束：</span>{{ formatTime(e.ended_at) }}
                  </td>
                  <td>
                    <div class="gla-links !justify-start">
                      <button type="button" class="gla-link" @click="preview(e)">预览</button>
                      <button type="button" class="gla-link" @click="downloadEntry(e)">下载 JSON</button>
                      <button type="button" class="gla-link" :disabled="busy" @click="exportSession(e)">合并会话导出</button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <Pager :page="entries.page" :total="entries.total" :size="entries.page_size" @change="loadEntries" />
        </div>
      </section>
    </div>

    <BaseDialog :show="!!deleting" title="删除归档文件" width="narrow" @close="deleting = null">
      <div v-if="deleting" class="space-y-3 text-sm text-gray-600 dark:text-dark-300" data-testid="delete-dialog">
        <p>
          确定删除 <span class="font-medium text-gray-900 dark:text-white">{{ deleting.file_name }}</span>？
          <template v-if="deleting.entry_count">其中 {{ deleting.entry_count }} 个会话</template><template v-if="deleting.size_bytes">（{{ formatBytes(deleting.size_bytes) }}）</template>尚未上传到存储桶，删除后无法恢复。
        </p>
        <p>正在进行的上传会被中止，存储桶中未完成的分片上传会被取消；节点 {{ deleting.node_id }} 随后删除本地文件和这条索引，释放磁盘空间，后面排队的文件继续上传。</p>
      </div>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button type="button" class="btn btn-secondary" @click="deleting = null">取消</button>
          <button type="button" class="btn btn-danger" :disabled="busy" data-testid="confirm-delete" @click="confirmDelete">删除</button>
        </div>
      </template>
    </BaseDialog>

    <BaseDialog :show="!!forgetting" title="移除归档索引" width="narrow" @close="forgetting = null">
      <div v-if="forgetting" class="space-y-3 text-sm text-gray-600 dark:text-dark-300" data-testid="forget-dialog">
        <p>
          节点 <span class="font-mono text-xs">{{ forgetting.node_id }}</span> 已超过 {{ FORGET_AFTER_MIN }} 分钟没有处理
          <span class="font-medium text-gray-900 dark:text-white">{{ forgetting.file_name }}</span> 的删除请求。通常是该实例已不存在，例如容器重建时没有保留数据卷，重新启动后换了节点 ID。
        </p>
        <p>移除后删除这条索引及其 {{ forgetting.entry_count }} 个会话记录，RustFS 暂存片段一并删除。如果该节点的磁盘还在，上面的本地文件不会被删除，需要到它的数据目录手动清理。</p>
      </div>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button type="button" class="btn btn-secondary" @click="forgetting = null">取消</button>
          <button type="button" class="btn btn-danger" :disabled="busy" data-testid="confirm-forget" @click="confirmForget">移除索引</button>
        </div>
      </template>
    </BaseDialog>

    <BaseDialog :show="!!previewing" title="会话数据预览" width="extra-wide" @close="previewing = null">
      <div v-if="previewing" class="space-y-3">
        <p class="text-xs text-gray-500 dark:text-dark-400">
          {{ previewing.bundle.day }}/{{ previewing.bundle.file_name }} → {{ previewing.entry.entry_name }} · 会话
          {{ previewing.entry.session_id || '—' }} · {{ formatBytes(previewing.size) }}
          <span v-if="previewing.truncated" class="text-amber-600 dark:text-amber-400">（只显示前 {{ formatBytes(previewing.content.length) }}，完整内容请下载）</span>
        </p>
        <pre class="max-h-[65vh] overflow-auto whitespace-pre-wrap break-all rounded-xl bg-gray-900 p-4 font-mono text-[12.5px] leading-relaxed text-gray-100 dark:bg-dark-950">{{ prettyContent }}</pre>
      </div>
      <template #footer>
        <div class="flex w-full flex-wrap items-center justify-end gap-3">
          <span class="mr-auto text-xs text-gray-500 dark:text-dark-400">预览截断时可下载完整 JSON。</span>
          <button v-if="previewing" type="button" class="btn btn-secondary" @click="downloadEntry(previewing.entry)"><Icon name="download" size="sm" />下载 JSON</button>
          <button type="button" class="btn btn-primary" @click="previewing = null">关闭</button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineComponent, h, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import BucketsPanel from './BucketsPanel.vue'
import ModelStatsPanel from './ModelStatsPanel.vue'
import ExcludedUsersEditor from './ExcludedUsersEditor.vue'
import DetectorSettings from './DetectorSettings.vue'
import UploadStatsPanel from './UploadStatsPanel.vue'
import DayStatsChart from './DayStatsChart.vue'
import {
  archiveAPI,
  type ArchiveBucket,
  type ArchiveConfig,
  type ArchiveStatus,
  type Bundle,
  type Delivery,
  type Entry,
  type EntryContent,
  type Page,
} from './api'
import { errorMessage, formatBytes, formatTime, shortError } from './format'
import './archive.css'

type TabKey = 'capture' | 'buckets' | 'stats' | 'bundles' | 'entries'
const tabs: { key: TabKey; label: string }[] = [
  { key: 'capture', label: '采集配置' },
  { key: 'buckets', label: '存储桶' },
  { key: 'stats', label: '上传统计' },
  { key: 'bundles', label: '归档文件' },
  { key: 'entries', label: '会话数据' },
]
const tab = ref<TabKey>('capture')
const status = ref<ArchiveStatus | null>(null)
const form = ref<ArchiveConfig | null>(null)
let savedExclusions: number[] | undefined
const buckets = ref<ArchiveBucket[]>([])
const busy = ref(false)
const error = ref('')
const notice = ref('')
const emptyPage = <T,>(): Page<T> => ({ items: [], total: 0, page: 1, page_size: 20 })
const bundles = ref<Page<Bundle>>(emptyPage<Bundle>())
const deliveries = ref<Record<number, Delivery[]>>({})
function deliveryLabel(id: number) {
  const target = buckets.value.find(item => item.id === id)
  return target?.name || target?.bucket || `桶 #${id}`
}
async function loadDeliveries(bundle: Bundle): Promise<Delivery[]> {
  const copies = await archiveAPI.deliveries(bundle.id)
  if (!bundle.bucket_id) return copies
  return [{ bucket_id: bundle.bucket_id, object_key: bundle.object_key, status: 'uploaded', last_error: '' }, ...copies]
}
async function toggleDeliveries(bundle: Bundle) {
  const id = bundle.id
  if (deliveries.value[id]) {
    delete deliveries.value[id]
    return
  }
  await run(async () => { deliveries.value[id] = await loadDeliveries(bundle) }, '读取转存状态失败')
}
async function refreshPendingDeliveries() {
  await Promise.allSettled(bundles.value.items.map(async bundle => {
    const current = deliveries.value[bundle.id]
    if (!current?.some(copy => copy.status !== 'uploaded')) return
    const next = await loadDeliveries(bundle)
    if (deliveries.value[bundle.id] === current) deliveries.value[bundle.id] = next
  }))
}
const entries = ref<Page<Entry>>(emptyPage<Entry>())
const bundleFilter = reactive({ day: '', model: '', status: '' })
const entryFilter = reactive<{ day: string; model: string; session_id: string; user_id: number | ''; bundle_id: number }>({
  day: '',
  model: '',
  session_id: '',
  user_id: '',
  bundle_id: 0,
})
const previewing = ref<EntryContent | null>(null)

const statusLabels: Record<string, string> = {
  open: '写入中',
  sealed: '待上传',
  uploading: '上传中',
  uploaded: '已上传',
  failed: '失败',
}

const Pager = defineComponent({
  props: { page: { type: Number, required: true }, total: { type: Number, required: true }, size: { type: Number, required: true } },
  emits: ['change'],
  setup(props, { emit }) {
    return () => {
      const pages = Math.max(1, Math.ceil(props.total / props.size))
      return h('div', { class: 'gla-pager' }, [
        h('span', `共 ${props.total} 条`),
        h('div', { class: 'flex items-center gap-3' }, [
          h('button', { type: 'button', class: 'btn btn-secondary btn-sm', disabled: props.page <= 1, onClick: () => emit('change', props.page - 1) }, '上一页'),
          h('span', { class: 'font-mono text-gray-700 dark:text-gray-300' }, `${props.page} / ${pages}`),
          h('button', { type: 'button', class: 'btn btn-secondary btn-sm', disabled: props.page >= pages, onClick: () => emit('change', props.page + 1) }, '下一页'),
        ]),
      ])
    }
  },
})

const today = computed(() => status.value?.today || new Date().toISOString().slice(0, 10))

const fileSizeGB = computed({
  get: () => (form.value ? Math.round((form.value.max_file_size_mb / 1024) * 1000) / 1000 : 10),
  set: (v: number) => {
    if (form.value) form.value.max_file_size_mb = Math.round((Number(v) || 0) * 1024)
  },
})
const idleMinutes = computed({
  get: () => (form.value ? Math.round(form.value.session_idle_seconds / 60) : 30),
  set: (v: number) => {
    if (form.value) form.value.session_idle_seconds = Math.round((Number(v) || 0) * 60)
  },
})

const upload = computed(() => status.value?.uploading)
const uploadingCount = computed(() => status.value?.bundles?.find(b => b.status === 'uploading')?.count ?? 0)
const progressIndeterminate = computed(() => !status.value || (upload.value ? upload.value.total <= 0 : uploadingCount.value > 0))
const uploadPercent = computed(() => {
  const up = upload.value
  return up && up.total > 0 ? Math.min(100, Math.max(0, Math.floor((up.sent / up.total) * 10000) / 100)) : 0
})
const progressLabel = computed(() => {
  if (!status.value) return error.value ? '上传状态暂不可用' : '正在读取上传状态'
  if (!upload.value) return uploadingCount.value ? `${uploadingCount.value} 个归档标为上传中，本节点暂无字节进度` : '当前节点暂无上传任务'
  return progressIndeterminate.value ? '总大小待确定' : `${uploadPercent.value}%`
})

// Network rate from two consecutive polls of the same upload; the first poll
// falls back to the average since the attempt started.
let rateSample: { id: number; started?: string; bytes: number; at: number } | null = null
const uploadRate = ref<number | null>(null)
function trackRate(next: ArchiveStatus) {
  const up = next.uploading
  if (!up) {
    rateSample = null
    uploadRate.value = null
    return
  }
  const bytes = up.body_bytes ?? up.sent
  const now = Date.now()
  if (rateSample && rateSample.id === up.bundle_id && rateSample.started === up.started_at && now > rateSample.at && bytes >= rateSample.bytes) {
    uploadRate.value = ((bytes - rateSample.bytes) * 1000) / (now - rateSample.at)
  } else {
    const elapsed = up.started_at ? now - Date.parse(up.started_at) : NaN
    uploadRate.value = elapsed > 1000 ? (bytes * 1000) / elapsed : null
  }
  rateSample = { id: up.bundle_id, started: up.started_at, bytes, at: now }
}

function formatDuration(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (h) return `${h} 小时 ${m} 分`
  if (m) return `${m} 分 ${s % 60} 秒`
  return `${s} 秒`
}

const uploadElapsed = computed(() => {
  const started = status.value?.uploading?.started_at
  const at = started ? Date.parse(started) : NaN
  return Number.isNaN(at) ? '' : formatDuration(Date.now() - at)
})

const uploadEta = computed(() => {
  const up = status.value?.uploading
  const rate = uploadRate.value
  if (!up || !rate || rate <= 0 || up.total <= up.sent) return ''
  return formatDuration(((up.total - up.sent) / rate) * 1000)
})

type DeleteTarget = Pick<Bundle, 'id' | 'file_name' | 'node_id'> & { entry_count?: number; size_bytes?: number }
const deleting = ref<DeleteTarget | null>(null)
const deletableStatuses = new Set(['sealed', 'uploading', 'failed'])
function canDelete(b: Bundle) {
  return deletableStatuses.has(b.status) && !b.delete_requested_at
}
const uploadingBundle = computed<DeleteTarget | null>(() => {
  const up = status.value?.uploading
  if (!up || !status.value) return null
  return bundles.value.items.find(b => b.id === up.bundle_id) ?? { id: up.bundle_id, file_name: up.file_name, node_id: status.value.node_id, size_bytes: up.total }
})
function askDelete(target: DeleteTarget | null) {
  if (target) deleting.value = target
}
async function confirmDelete() {
  const target = deleting.value
  if (!target) return
  deleting.value = null
  await run(async () => {
    const result = await archiveAPI.deleteBundle(target.id)
    await Promise.all([loadStatus(), loadBundles()])
    notice.value = result.local
      ? `${target.file_name} 已删除，正在中止上传并清理本地数据。`
      : `${target.file_name} 已标记删除，节点 ${result.node_id} 会在 15 秒内中止上传并清理本地数据。`
  }, '删除失败')
}

// The owner node handles a delete within seconds; after this long it is gone
// or stuck and the index may be removed from here (the server checks again).
const FORGET_AFTER_MIN = 10
const forgetting = ref<Bundle | null>(null)
function staleDelete(b: Bundle) {
  if (!b.delete_requested_at || b.node_id === status.value?.node_id) return false
  const at = Date.parse(b.delete_requested_at)
  return Number.isFinite(at) && Date.now() - at >= FORGET_AFTER_MIN * 60_000
}
async function confirmForget() {
  const target = forgetting.value
  if (!target) return
  forgetting.value = null
  await run(async () => {
    await archiveAPI.forgetBundle(target.id)
    await Promise.all([loadStatus(), loadBundles()])
    notice.value = `已移除 ${target.file_name} 的索引。`
  }, '移除索引失败')
}

const prettyContent = computed(() => {
  const p = previewing.value
  if (!p) return ''
  if (p.truncated) return p.content
  try {
    return JSON.stringify(JSON.parse(p.content), null, 2)
  } catch {
    return p.content
  }
})

function bucketLabel(b: Bundle) {
  const match = buckets.value.find(item => (b.bucket_id ? item.id === b.bucket_id : item.bucket === b.bucket))
  return match ? match.name || match.bucket : b.bucket_id ? '已删除的存储桶' : b.bucket
}

function statusBadge(s: string) {
  return { uploaded: 'badge-success', failed: 'badge-danger', uploading: 'badge-primary', sealed: 'badge-warning', open: 'badge-primary' }[s] || 'badge-gray'
}

type StatusIcon = 'checkCircle' | 'xCircle' | 'clock' | 'upload' | 'edit'
const statusIcons: Record<string, StatusIcon> = { uploaded: 'checkCircle', failed: 'xCircle', sealed: 'clock', uploading: 'upload', open: 'edit' }
function statusIcon(s: string): StatusIcon {
  return statusIcons[s] || 'clock'
}

function deliveryBadge(s: Delivery['status']) {
  return s === 'uploaded' ? 'badge-success' : s === 'failed' ? 'badge-warning' : 'badge-gray'
}

async function run(action: () => Promise<void>, fallback: string) {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
  } catch (e) {
    error.value = errorMessage(e, fallback)
  } finally {
    busy.value = false
  }
}

function applyConfig(cfg: ArchiveConfig) {
  savedExclusions = cfg.excluded_user_ids
  form.value = {
    ...cfg,
    rules: (cfg.rules || []).map(r => ({ ...r })),
    excluded_user_ids: savedExclusions?.slice(),
    detector: cfg.detector ? { ...cfg.detector, kinds: [...(cfg.detector.kinds || [])] } : undefined,
  }
}

async function loadStatus() {
  try {
    const next = await archiveAPI.status()
    trackRate(next)
    status.value = next
  } catch (e) {
    error.value = errorMessage(e, '加载运行状态失败')
  }
}

async function loadBuckets() {
  try {
    buckets.value = (await archiveAPI.buckets()).items
  } catch (e) {
    error.value = errorMessage(e, '加载存储桶失败')
  }
}

async function saveConfig() {
  await run(async () => {
    const input = { ...form.value! }
    delete input.detector_api_key_set
    // Leave a concurrently edited list alone when only other settings changed.
    const ids = input.excluded_user_ids
    if (ids && ids.length === savedExclusions?.length && ids.every((id, i) => id === savedExclusions?.[i])) delete input.excluded_user_ids
    const saved = await archiveAPI.saveConfig(input)
    if (input.excluded_user_ids && !saved.excluded_user_ids) throw new Error('该节点不支持保存排除名单，请升级所有网关节点后重试。')
    applyConfig(saved)
    notice.value = '采集配置已保存，几秒内生效。'
    setTimeout(loadStatus, 2500)
  }, '保存失败')
}

async function flush() {
  await run(async () => {
    status.value = await archiveAPI.flush()
    notice.value = '已结束当前会话与文件写入，归档文件已加入上传队列。'
    if (tab.value === 'bundles') await loadBundles(1)
  }, '操作失败')
}

async function loadBundles(page = bundles.value.page) {
  await run(async () => {
    bundles.value = await archiveAPI.bundles({
      page,
      page_size: 20,
      day: bundleFilter.day || undefined,
      model: bundleFilter.model.trim() || undefined,
      status: bundleFilter.status || undefined,
    })
  }, '加载归档文件失败')
}

async function loadEntries(page = entries.value.page) {
  await run(async () => {
    entries.value = await archiveAPI.entries({
      page,
      page_size: 20,
      bundle_id: entryFilter.bundle_id || undefined,
      day: entryFilter.day || undefined,
      model: entryFilter.model.trim() || undefined,
      session_id: entryFilter.session_id.trim() || undefined,
      user_id: entryFilter.user_id || undefined,
    })
  }, '加载会话数据失败')
}

function viewModelBundles(model: string) {
  Object.assign(bundleFilter, { day: '', model, status: 'uploaded' })
  tab.value = 'bundles'
  void loadBundles(1)
}

function openBundle(b: Bundle) {
  Object.assign(entryFilter, { bundle_id: b.id, day: '', model: '', session_id: '', user_id: '' })
  tab.value = 'entries'
  void loadEntries(1)
}

function clearBundleFilter() {
  entryFilter.bundle_id = 0
  void loadEntries(1)
}

async function onBucketsChanged() {
  await loadBuckets()
  setTimeout(loadStatus, 2500)
}

async function retry(b: Bundle) {
  await run(async () => {
    await archiveAPI.retry(b.id)
    notice.value = `${b.file_name} 已重新加入上传队列。`
    await loadBundles()
  }, '重试失败')
}

async function download(b: Bundle) {
  await run(async () => {
    const url = await archiveAPI.downloadURL(b.id)
    window.open(url, '_blank', 'noopener')
  }, '获取下载地址失败')
}

async function preview(e: Entry) {
  await run(async () => {
    previewing.value = await archiveAPI.entryContent(e.id)
  }, '读取数据失败')
}

async function downloadEntry(e: Entry) {
  await run(async () => {
    const blob = await archiveAPI.downloadEntry(e.id)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${e.file_name.replace(/\.(?:jsonl|zip)$/, '')}-${e.entry_name}`
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }, '下载失败')
}

async function exportSession(e: Entry) {
  await run(async () => {
    let blob: Blob
    try {
      blob = await archiveAPI.exportSession(e.id)
    } catch (error) {
      const data = (error as { response?: { data?: unknown } }).response?.data
      if (data instanceof Blob) {
        const payload = JSON.parse(await data.text()) as { message?: string }
        throw new Error(payload.message || '会话片段尚未全部上传或无法读取')
      }
      throw error
    }
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `session-${e.id}.json`
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
    notice.value = '已导出当前可检索的已上传会话片段；请查看文件中的 summary 与 analysis 完整性诊断。'
  }, '合并会话导出失败')
}

async function refreshAll() {
  await Promise.all([loadStatus(), loadBuckets()])
  if (tab.value === 'bundles') await loadBundles()
  if (tab.value === 'entries') await loadEntries()
}

watch(tab, value => {
  if (value === 'bundles' && !bundles.value.items.length) void loadBundles(1)
  if (value === 'entries' && !entries.value.items.length) void loadEntries(1)
})

// Poll every 3 s while a file is uploading so its progress moves, else 10 s.
let timer: ReturnType<typeof setTimeout> | undefined
let unmounted = false
function schedulePoll() {
  if (unmounted) return
  timer = setTimeout(async () => {
    const wasUploading = status.value?.uploading?.bundle_id
    await loadStatus()
    // Refresh the list when an upload finishes or moves to the next file.
    if (tab.value === 'bundles') {
      if (wasUploading !== status.value?.uploading?.bundle_id) void loadBundles()
      await refreshPendingDeliveries()
    }
    schedulePoll()
  }, upload.value || uploadingCount.value ? 3000 : 10000)
}
onMounted(async () => {
  await run(async () => {
    const [cfg] = await Promise.all([archiveAPI.getConfig(), loadStatus(), loadBuckets()])
    applyConfig(cfg)
  }, '加载配置失败')
  schedulePoll()
})
onUnmounted(() => {
  unmounted = true
  clearTimeout(timer)
})

function addRule() {
  form.value?.rules.push({ pattern: '', alias: '' })
}
</script>

<style scoped>
.progress-indeterminate {
  width: 35%;
  animation: transfer-progress 1.6s ease-in-out infinite alternate;
}
@keyframes transfer-progress {
  to { transform: translateX(185%); }
}
@media (prefers-reduced-motion: reduce) {
  .progress-indeterminate { animation: none; }
}

.setting-row {
  @apply flex items-center justify-between gap-4 py-3;
}

.retention-row {
  @apply flex items-center justify-between gap-4 py-2.5;
}

.unit-input {
  @apply relative w-40 shrink-0;
}

.unit-input .input {
  @apply py-2 pr-12 text-right tabular-nums;
}

.unit-input > span {
  @apply pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-gray-400 dark:text-dark-400;
}

.setting-title {
  @apply text-sm font-medium text-gray-900 dark:text-white;
}

.setting-desc {
  @apply text-xs leading-5 text-gray-500 dark:text-dark-400;
}
</style>
