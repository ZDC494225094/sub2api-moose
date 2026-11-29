<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { BarElement, CategoryScale, Chart as ChartJS, Legend, LinearScale, Tooltip, type ChartOptions, type TooltipItem } from 'chart.js'
import { Bar } from 'vue-chartjs'
import Icon from '@/components/icons/Icon.vue'
import { archiveAPI, type DayStat, type DayStats } from './api'
import { errorMessage, formatBytes } from './format'
import './archive.css'

ChartJS.register(CategoryScale, LinearScale, BarElement, Tooltip, Legend)

/** Index retention in days; older uploaded files may be pruned from the index. */
const props = defineProps<{ retentionDays?: number }>()

const ranges = [7, 30, 90] as const
const days = ref<number>(30)
const view = ref<'chart' | 'table'>('chart')
const stats = ref<DayStats | null>(null)
const loading = ref(false)
const error = ref('')

const DAY_MS = 86_400_000
const blank = (day: string): DayStat => ({ day, uploaded_bytes: 0, pending_bytes: 0, open_bytes: 0, bundle_count: 0, entry_count: 0 })

// Every day of the range, days without bundles as zero.
const series = computed<DayStat[]>(() => {
  const s = stats.value
  if (!s) return []
  const byDay = new Map(s.items.map(d => [d.day, d]))
  const out: DayStat[] = []
  const end = Date.parse(`${s.to}T00:00:00Z`)
  for (let t = Date.parse(`${s.from}T00:00:00Z`); t <= end && out.length < 400; t += DAY_MS) {
    const day = new Date(t).toISOString().slice(0, 10)
    out.push(byDay.get(day) || blank(day))
  }
  return out
})

const total = (d: DayStat) => d.uploaded_bytes + d.pending_bytes + d.open_bytes
const summary = computed(() => {
  const list = series.value
  const sum = list.reduce((a, d) => a + total(d), 0)
  const peak = list.reduce<DayStat | null>((best, d) => (!best || total(d) > total(best) ? d : best), null)
  return {
    sum,
    uploaded: list.reduce((a, d) => a + d.uploaded_bytes, 0),
    avg: list.length ? sum / list.length : 0,
    peak: peak && total(peak) > 0 ? peak : null,
    bundles: list.reduce((a, d) => a + d.bundle_count, 0),
  }
})
const hasData = computed(() => summary.value.sum > 0)
const pruneHint = computed(() => !!props.retentionDays && props.retentionDays < days.value)

// Colors follow the site theme and the light / dark switch.
const dark = ref(false)
let observer: MutationObserver | undefined
function readTheme() {
  dark.value = document.documentElement.classList.contains('dark')
}
function primary(shade: number, fallback: string) {
  const v = getComputedStyle(document.documentElement).getPropertyValue(`--sa-primary-${shade}`).trim()
  return v ? `rgb(${v})` : fallback
}
const palette = computed(() => {
  void dark.value
  return dark.value
    ? { uploaded: primary(400, 'rgb(45 212 191)'), pending: '#fbbf24', open: '#64748b', surface: '#1e293b', text: '#94a3b8', grid: 'rgba(148,163,184,0.12)' }
    : { uploaded: primary(600, 'rgb(13 148 136)'), pending: '#f59e0b', open: '#cbd5e1', surface: '#ffffff', text: '#6b7280', grid: 'rgba(107,114,128,0.12)' }
})

// A round tick step in the unit of the tallest bar (1, 2, 2.5 or 5 × 10^n).
const yStep = computed(() => {
  const max = series.value.reduce((m, d) => Math.max(m, total(d)), 0)
  if (max <= 0) return undefined
  let unit = 1
  while (max / unit >= 1024 && unit < 1024 ** 5) unit *= 1024
  const raw = max / unit / 4
  const pow = 10 ** Math.floor(Math.log10(raw))
  const nice = [1, 2, 2.5, 5, 10].find(n => n * pow >= raw) ?? 10
  return nice * pow * unit
})
function tickLabel(v: number) {
  if (v === 0) return '0'
  // Drop trailing decimal zeros: "20.00 GB" → "20 GB", "2.50 GB" → "2.5 GB".
  return formatBytes(v).replace(/\.(\d*?)0+ /, (_, kept: string) => (kept ? `.${kept} ` : ' '))
}

const shortDay = (day: string) => day.slice(5).replace('-', '/')

const chartData = computed(() => {
  const c = palette.value
  const list = series.value
  const bar = (label: string, color: string, pick: (d: DayStat) => number) => ({
    label,
    data: list.map(pick),
    backgroundColor: color,
    hoverBackgroundColor: color,
    borderColor: c.surface,
    borderWidth: { top: 2, right: 0, bottom: 0, left: 0 },
    borderRadius: 4,
    borderSkipped: 'bottom' as const,
    maxBarThickness: 28,
    stack: 'size',
  })
  return {
    labels: list.map(d => shortDay(d.day)),
    datasets: [
      bar('已上传', c.uploaded, d => d.uploaded_bytes),
      bar('待上传', c.pending, d => d.pending_bytes),
      bar('写入中', c.open, d => d.open_bytes),
    ],
  }
})

const chartOptions = computed<ChartOptions<'bar'>>(() => {
  const c = palette.value
  return {
    responsive: true,
    maintainAspectRatio: false,
    animation: { duration: 250 },
    interaction: { mode: 'index', intersect: false },
    scales: {
      x: {
        stacked: true,
        grid: { display: false },
        border: { color: c.grid },
        ticks: { color: c.text, maxRotation: 0, autoSkip: true, autoSkipPadding: 12, font: { size: 11 } },
      },
      y: {
        stacked: true,
        beginAtZero: true,
        grid: { color: c.grid },
        border: { display: false },
        ticks: { color: c.text, stepSize: yStep.value, font: { size: 11 }, callback: v => tickLabel(Number(v)) },
      },
    },
    plugins: {
      legend: {
        position: 'top',
        align: 'end',
        labels: { color: c.text, boxWidth: 10, boxHeight: 10, useBorderRadius: true, borderRadius: 2, font: { size: 12 } },
      },
      tooltip: {
        filter: (item: TooltipItem<'bar'>) => Number(item.raw) > 0,
        callbacks: {
          title: items => series.value[items[0]?.dataIndex ?? 0]?.day ?? '',
          label: item => ` ${item.dataset.label} ${formatBytes(Number(item.raw))}`,
          footer: items => {
            const d = series.value[items[0]?.dataIndex ?? 0]
            return d ? `合计 ${formatBytes(total(d))} · ${d.bundle_count} 个文件 · ${d.entry_count.toLocaleString()} 个会话` : ''
          },
        },
      },
    },
  }
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    stats.value = await archiveAPI.dayStats(days.value)
  } catch (e) {
    error.value = errorMessage(e, '加载按日期统计失败')
  } finally {
    loading.value = false
  }
}

watch(days, load)
onMounted(() => {
  readTheme()
  observer = new MutationObserver(readTheme)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'style'] })
  void load()
})
onUnmounted(() => observer?.disconnect())
defineExpose({ reload: load })
</script>

<template>
  <section class="card p-5" data-testid="day-stats">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <h2 class="gla-card-title">按日期统计存储大小</h2>
        <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-dark-400">
          按采集日期汇总各节点的归档文件，含已上传、待上传和写入中的数据。
          <template v-if="pruneHint">后台索引保留 {{ retentionDays }} 天，更早且已清理本地副本的文件不计入。</template>
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <div class="gla-segment" role="group" aria-label="统计范围">
          <button v-for="n in ranges" :key="n" type="button" :aria-pressed="days === n" @click="days = n">{{ n }} 天</button>
        </div>
        <div class="gla-segment" role="group" aria-label="展示方式">
          <button type="button" :aria-pressed="view === 'chart'" aria-label="图表" @click="view = 'chart'"><Icon name="chartBar" size="sm" /></button>
          <button type="button" :aria-pressed="view === 'table'" aria-label="表格" @click="view = 'table'"><Icon name="grid" size="sm" /></button>
        </div>
        <button type="button" class="btn btn-secondary btn-sm !px-2.5" :disabled="loading" aria-label="刷新按日期统计" @click="load">
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
    </div>

    <dl class="mt-4 grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-4">
      <div>
        <dt class="text-xs text-gray-500 dark:text-dark-400">{{ days }} 天合计</dt>
        <dd class="mt-0.5 text-lg font-semibold tabular-nums text-gray-900 dark:text-white" data-testid="day-stats-sum">{{ formatBytes(summary.sum) }}</dd>
      </div>
      <div>
        <dt class="text-xs text-gray-500 dark:text-dark-400">其中已上传</dt>
        <dd class="mt-0.5 text-lg font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatBytes(summary.uploaded) }}</dd>
      </div>
      <div>
        <dt class="text-xs text-gray-500 dark:text-dark-400">日均</dt>
        <dd class="mt-0.5 text-lg font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatBytes(summary.avg) }}</dd>
      </div>
      <div>
        <dt class="text-xs text-gray-500 dark:text-dark-400">单日峰值</dt>
        <dd class="mt-0.5 text-lg font-semibold tabular-nums text-gray-900 dark:text-white">
          <template v-if="summary.peak">{{ formatBytes(total(summary.peak)) }} <span class="text-xs font-normal text-gray-500 dark:text-dark-400">{{ summary.peak.day }}</span></template>
          <template v-else>—</template>
        </dd>
      </div>
    </dl>

    <p v-if="error" role="alert" class="mt-4 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>

    <div v-if="view === 'chart'" class="relative mt-4 h-64">
      <Bar v-if="hasData" :data="chartData" :options="chartOptions" aria-label="按日期统计存储大小柱状图" role="img" />
      <div v-else class="flex h-full items-center justify-center rounded-xl border border-dashed border-gray-200 text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
        {{ loading ? '正在加载…' : `最近 ${days} 天没有归档数据` }}
      </div>
    </div>
    <div v-else class="mt-4 max-h-72 overflow-auto rounded-xl border border-gray-100 dark:border-dark-700">
      <table class="table min-w-[560px]">
        <thead class="sticky top-0">
          <tr>
            <th>日期</th>
            <th class="!text-right">已上传</th>
            <th class="!text-right">待上传</th>
            <th class="!text-right">写入中</th>
            <th class="!text-right">合计</th>
            <th class="!text-right">文件 / 会话</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="d in [...series].reverse()" :key="d.day">
            <td class="font-mono text-xs">{{ d.day }}</td>
            <td class="text-right tabular-nums">{{ formatBytes(d.uploaded_bytes) }}</td>
            <td class="text-right tabular-nums">{{ formatBytes(d.pending_bytes) }}</td>
            <td class="text-right tabular-nums">{{ formatBytes(d.open_bytes) }}</td>
            <td class="text-right font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatBytes(total(d)) }}</td>
            <td class="text-right tabular-nums text-gray-500 dark:text-dark-400">{{ d.bundle_count }} / {{ d.entry_count.toLocaleString() }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
