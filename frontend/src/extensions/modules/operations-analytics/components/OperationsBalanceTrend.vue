<template>
  <section class="finance-panel balance-trend min-w-0">
    <div class="chart-heading flex-wrap">
      <div class="min-w-0"><h3>{{ tr('title') }}</h3><p>{{ tr('basis') }}</p></div>
      <div class="date-presets" role="group" :aria-label="tr('granularity')">
        <button v-for="item in views" :key="item" type="button" :class="{ selected: view === item }" :aria-pressed="view === item" @click="selectView(item)">{{ tr(item) }}</button>
      </div>
    </div>

    <div v-if="view !== 'range'" class="mb-4 flex flex-wrap items-center gap-2" data-testid="balance-period-nav">
      <button type="button" class="btn btn-secondary btn-sm" :aria-label="tr('previous')" :title="tr('previous')" @click="shift(-1)"><Icon name="chevronLeft" size="sm" /></button>
      <input v-if="view === 'month'" v-model="monthValue" type="month" class="input w-auto" :max="today.slice(0, 7)" :aria-label="tr('pickMonth')">
      <input v-else v-model="dayValue" type="date" class="input w-auto" :max="today" :aria-label="view === 'week' ? tr('pickWeek') : tr('pickDay')">
      <button type="button" class="btn btn-secondary btn-sm" :aria-label="tr('next')" :title="tr('next')" :disabled="!canGoNext" @click="shift(1)"><Icon name="chevronRight" size="sm" /></button>
      <button v-if="!isCurrent" type="button" class="btn btn-secondary btn-sm" @click="anchor = today">{{ tr('current') }}</button>
      <span class="text-xs text-gray-500 dark:text-gray-400" data-testid="balance-period-caption">{{ periodCaption }} · {{ tr('resolution_' + query.granularity) }}</span>
    </div>
    <form v-else class="mb-4 flex flex-wrap items-end gap-3" @submit.prevent="applyRange">
      <div class="date-presets" role="group" :aria-label="tr('presets')">
        <button v-for="preset in rangePresets" :key="preset.key" type="button" :class="{ selected: activePreset === preset.key }" :aria-pressed="activePreset === preset.key" @click="applyPreset(preset)">{{ preset.label }}</button>
      </div>
      <label class="text-xs text-gray-500">{{ tr('startDate') }}<input v-model="rangeStart" type="date" required class="input mt-1" :max="rangeEnd || today"></label>
      <label class="text-xs text-gray-500">{{ tr('endDate') }}<input v-model="rangeEnd" type="date" required class="input mt-1" :min="rangeStart" :max="today"></label>
      <button type="submit" class="btn btn-secondary">{{ tr('apply') }}</button>
      <span class="pb-2 text-xs text-gray-500 dark:text-gray-400">{{ tr('resolution_' + query.granularity) }}</span>
    </form>

    <div v-if="loading" role="status" class="flex h-72 flex-col items-center justify-center text-sm text-gray-500 dark:text-gray-400">
      <Icon name="refresh" class="mb-3 animate-spin text-indigo-500" />{{ tr('loading') }}
    </div>
    <div v-else-if="error" role="alert" class="flex h-72 flex-col items-center justify-center gap-3 text-sm text-red-600 dark:text-red-400">
      <p>{{ tr('loadFailed') }}</p>
      <button type="button" class="btn btn-secondary" @click="load">{{ tr('retry') }}</button>
    </div>
    <div v-else-if="!hasValues" role="status" class="flex min-h-28 items-center justify-center px-4 py-6 text-center text-sm leading-6 text-gray-500 dark:text-gray-400">{{ tr('noData') }}</div>
    <template v-else>
      <dl class="mb-4 grid gap-2 sm:grid-cols-3 sm:gap-3" data-testid="balance-summary">
        <div v-for="item in summary" :key="item.key" class="trend-stat grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 sm:block">
          <dt class="flex min-w-0 items-center gap-2 text-xs text-gray-500 dark:text-gray-400"><span aria-hidden="true" class="h-2.5 w-2.5 shrink-0 rounded-full" :style="{ background: item.color }" />{{ item.label }}</dt>
          <dd class="text-right text-base font-semibold tabular-nums text-gray-900 dark:text-white sm:mt-1 sm:text-left sm:text-lg">{{ item.latest == null ? '—' : money(item.latest) }}</dd>
          <dd v-if="item.change" class="col-span-2 mt-0.5 text-xs tabular-nums text-gray-500 dark:text-gray-400">{{ item.change }}</dd>
        </div>
      </dl>
      <div class="relative h-80"><canvas ref="canvas" role="img" :aria-label="tr('title')" /></div>
      <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ tr('legendHint') }}</p>
      <p v-if="points.some(point => point.realtime)" class="mt-1 flex items-start gap-2 text-xs leading-5 text-gray-500 dark:text-gray-400"><span aria-hidden="true" class="mt-1.5 h-2 w-2 shrink-0 rotate-45 border border-gray-500 dark:border-gray-400" />{{ tr('realtimeNote') }}</p>
    </template>

    <div v-if="!loading && !error && points.length" class="mt-4 max-h-80 overflow-auto">
      <table class="w-full whitespace-nowrap text-sm tabular-nums">
        <caption class="pb-2 text-left font-medium">{{ tr('details') }} · USD</caption>
        <thead class="sticky top-0 bg-gray-50 text-xs text-gray-500 dark:bg-dark-900"><tr>
          <th scope="col" class="p-2 text-left">{{ tr('period') }}</th>
          <th scope="col" class="p-2 text-right">{{ tr('totalBalance') }}</th>
          <th scope="col" class="p-2 text-right">{{ tr('totalSubscriptionRemaining') }}</th>
          <th scope="col" class="p-2 text-right">{{ tr('combined') }}</th>
          <th scope="col" class="p-2 text-left">{{ tr('observed') }}</th>
        </tr></thead>
        <tbody><tr v-for="point in newestFirst" :key="point.period" class="border-t border-gray-100 dark:border-dark-700">
          <th scope="row" class="p-2 text-left font-normal">{{ point.period }}</th>
          <td class="p-2 text-right">{{ point.total_balance == null ? '—' : money(point.total_balance) }}</td>
          <td class="p-2 text-right">{{ point.total_subscription_remaining == null ? '—' : money(point.total_subscription_remaining) }}</td>
          <td class="p-2 text-right">{{ combinedOf(point) == null ? '—' : money(combinedOf(point)!) }}</td>
          <td class="p-2 text-xs text-gray-500">{{ observationLabel(point) }}</td>
        </tr></tbody>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Chart } from 'chart.js/auto'
import type { Plugin, ScriptableLineSegmentContext } from 'chart.js'
import Icon from '@/components/icons/Icon.vue'
import { getOperationsBalanceHistory, type BalanceHistoryPoint } from '@/extensions/modules/operations-analytics/api'
import { addDays, addMonths, periodBounds, periodQuery, shiftAnchor, type BalanceView } from '../balanceTrendPeriods'

const props = defineProps<{ today: string; timezone: string }>()
const { t, locale } = useI18n()
const tr = (key: string, named?: Record<string, unknown>) => named ? t('admin.operations.balanceTrend.' + key, named) : t('admin.operations.balanceTrend.' + key)
const money = (value: number) => '$' + value.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 4 })
// Axis ticks stay in plain dollars ("$11,450") so close values remain distinguishable.
const axisMoney = (value: number) => '$' + value.toLocaleString(undefined, Math.abs(value) >= 1e6
  ? { notation: 'compact', maximumFractionDigits: 2 }
  : { maximumFractionDigits: Math.abs(value) >= 100 ? 0 : 2 })

const views = ['day', 'week', 'month', 'range'] as const
const view = ref<BalanceView>('day')
const anchor = ref(props.today)

type RangePreset = { key: string; label: string; days?: number; months?: number }
const rangePresets = computed<RangePreset[]>(() => [
  ...[7, 30].map(days => ({ key: `${days}d`, label: tr('days', { days }), days })),
  ...[3, 6, 12].map(months => ({ key: `${months}m`, label: tr('months', { months }), months }))
])
const activePreset = ref('30d')
const rangeStart = ref(addDays(props.today, -29)), rangeEnd = ref(props.today)
const appliedRange = ref({ start: rangeStart.value, end: rangeEnd.value })
function applyPreset(preset: RangePreset) {
  rangeStart.value = preset.days ? addDays(props.today, 1 - preset.days) : addDays(addMonths(props.today, -(preset.months ?? 1)), 1)
  rangeEnd.value = props.today
  activePreset.value = preset.key
  appliedRange.value = { start: rangeStart.value, end: rangeEnd.value }
}
function applyRange() {
  if (!rangeStart.value || !rangeEnd.value || rangeStart.value > rangeEnd.value || rangeEnd.value > props.today) return
  activePreset.value = ''
  appliedRange.value = { start: rangeStart.value, end: rangeEnd.value }
}
function selectView(next: BalanceView) { view.value = next }

const query = computed(() => periodQuery(view.value, anchor.value, props.today, appliedRange.value))
const queryKey = computed(() => `${query.value.start_date}|${query.value.end_date}|${query.value.granularity}`)
const fixedView = computed(() => view.value === 'range' ? 'day' : view.value)
const canGoNext = computed(() => periodBounds(fixedView.value, shiftAnchor(fixedView.value, anchor.value, 1))[0] <= props.today)
const isCurrent = computed(() => periodBounds(fixedView.value, anchor.value)[0] === periodBounds(fixedView.value, props.today)[0])
function shift(step: number) {
  const next = shiftAnchor(fixedView.value, anchor.value, step)
  if (periodBounds(fixedView.value, next)[0] > props.today) return
  anchor.value = next > props.today ? props.today : next
}
const dayValue = computed({
  get: () => anchor.value,
  set: (value: string) => { if (value && value <= props.today) anchor.value = value }
})
const monthValue = computed({
  get: () => anchor.value.slice(0, 7),
  set: (value: string) => { if (value && `${value}-01` <= props.today) anchor.value = `${value}-01` }
})
const periodCaption = computed(() => {
  if (view.value === 'month') return anchor.value.slice(0, 7)
  if (view.value === 'week') {
    const [start, end] = periodBounds('week', anchor.value)
    return tr('weekRange', { start, end })
  }
  return anchor.value
})

const points = ref<BalanceHistoryPoint[]>([])
const loading = ref(false), error = ref(false)
let controller: AbortController | undefined
async function load() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  destroyChart()
  points.value = []
  loading.value = true
  error.value = false
  try {
    const result = await getOperationsBalanceHistory({ ...query.value }, request.signal)
    if (controller === request && !request.signal.aborted) points.value = result
  } catch {
    if (controller === request && !request.signal.aborted) error.value = true
  } finally {
    if (controller === request) {
      loading.value = false
      controller = undefined
    }
  }
}

function combinedOf(point: BalanceHistoryPoint): number | null {
  if (point.total_balance == null || point.total_subscription_remaining == null) return null
  return Math.round((point.total_balance + point.total_subscription_remaining) * 1e8) / 1e8
}
const hasValues = computed(() => points.value.some(p => p.total_balance != null || p.total_subscription_remaining != null))
const newestFirst = computed(() => [...points.value].reverse())
function observationLabel(point: BalanceHistoryPoint) {
  const label = tr(point.source)
  if (point.as_of) return label + ' · ' + new Date(point.as_of).toLocaleString(locale.value, { timeZone: props.timezone })
  return point.observed_on ? label + ' · ' + point.observed_on : label
}

// Colors validated for both surfaces (see dataviz palette checks); dark mode
// uses its own steps rather than the light colors.
const isDark = ref(typeof document !== 'undefined' && document.documentElement.classList.contains('dark'))
const palette = computed(() => isDark.value
  ? { combined: '#d95926', balance: '#6366f1', subscription: '#0f9f6e', grid: '#94a3b833', ink: '#94a3b8' }
  : { combined: '#eb6834', balance: '#6366f1', subscription: '#10b981', grid: '#94a3b81a', ink: '#64748b' })
type SeriesKey = 'combined' | 'balance' | 'subscription'
const series = computed(() => [
  { key: 'combined' as SeriesKey, label: tr('combined'), value: combinedOf },
  { key: 'balance' as SeriesKey, label: tr('totalBalance'), value: (p: BalanceHistoryPoint) => p.total_balance },
  { key: 'subscription' as SeriesKey, label: tr('totalSubscriptionRemaining'), value: (p: BalanceHistoryPoint) => p.total_subscription_remaining }
])
function changeText(first: number | null, last: number | null) {
  if (first == null || last == null) return ''
  const diff = last - first
  if (Math.abs(diff) < 0.00005) return `${tr('changeFromStart')} · ${tr('noChange')}`
  const sign = diff > 0 ? '▲ +' : '▼ −'
  const ratio = first === 0 ? '' : ` (${diff > 0 ? '+' : '−'}${Math.abs(diff / first * 100).toFixed(2)}%)`
  return `${tr('changeFromStart')} ${sign}${money(Math.abs(diff))}${ratio}`
}
const summary = computed(() => series.value.map(item => {
  const values = points.value.map(item.value).filter((value): value is number => value != null)
  const first = values.length ? values[0] : null
  const latest = values.length ? values[values.length - 1] : null
  return { key: item.key, label: item.label, color: palette.value[item.key], latest, change: values.length > 1 ? changeText(first, latest) : '' }
}))

function axisLabel(point: BalanceHistoryPoint, multiDay: boolean, multiYear: boolean) {
  if (query.value.granularity === 'hour') return multiDay ? point.period.slice(5) : point.period.slice(11)
  if (query.value.granularity === 'day') return multiYear ? point.period : point.period.slice(5)
  return point.period
}
const crosshair: Plugin<'line'> = {
  id: 'balanceCrosshair',
  afterDatasetsDraw(chart) {
    const active = chart.tooltip?.getActiveElements() ?? []
    if (!active.length) return
    const { ctx, chartArea } = chart
    ctx.save()
    ctx.strokeStyle = palette.value.ink
    ctx.globalAlpha = 0.5
    ctx.lineWidth = 1
    ctx.setLineDash([3, 3])
    ctx.beginPath()
    ctx.moveTo(active[0].element.x, chartArea.top)
    ctx.lineTo(active[0].element.x, chartArea.bottom)
    ctx.stroke()
    ctx.restore()
  }
}

// All three curves share one USD axis. Hiding a line from the legend rescales
// the axis, which is how small balance changes are inspected next to the much
// smaller subscription total.
const canvas = ref<HTMLCanvasElement | null>(null)
let chart: Chart<'line'> | undefined
function destroyChart() {
  chart?.destroy()
  chart = undefined
}
function renderChart() {
  destroyChart()
  if (!canvas.value || loading.value || error.value || !hasValues.value) return
  const data = points.value
  const colors = palette.value
  const multiDay = data.length > 0 && data[0].start_date !== data[data.length - 1].end_date
  const multiYear = data.length > 0 && data[0].start_date.slice(0, 4) !== data[data.length - 1].end_date.slice(0, 4)
  const labels = data.map(point => axisLabel(point, multiDay, multiYear))
  const dense = data.length > 48
  const live = (index: number) => Boolean(data[index]?.realtime)
  const datasets = series.value.map(item => {
    const color = colors[item.key]
    const values = data.map(item.value)
    const isolated = (index: number) => values[index] != null && values[index - 1] == null && values[index + 1] == null
    return {
      label: item.label,
      data: values,
      borderColor: color,
      backgroundColor: color,
      fill: false,
      borderWidth: 2,
      tension: 0,
      spanGaps: false,
      pointBackgroundColor: color,
      pointBorderColor: color,
      pointStyle: data.map(point => point.realtime ? 'rectRot' as const : 'circle' as const),
      pointRadius: values.map((_value, index) => live(index) ? 5 : isolated(index) ? 3 : dense ? 0 : 2.5),
      pointHoverRadius: values.map((_value, index) => live(index) ? 7 : 4),
      segment: {
        borderDash: (context: ScriptableLineSegmentContext) => live(context.p0DataIndex) || live(context.p1DataIndex) ? [6, 4] : []
      }
    }
  })
  chart = new Chart(canvas.value, {
    type: 'line',
    data: { labels, datasets },
    plugins: [crosshair],
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      interaction: { mode: 'index', intersect: false },
      plugins: {
        legend: { position: 'bottom', labels: { usePointStyle: true, pointStyle: 'circle', boxWidth: 8, boxHeight: 8, padding: 20, color: colors.ink } },
        tooltip: {
          callbacks: {
            title: items => data[items[0]?.dataIndex ?? -1]?.period ?? '',
            label: context => `${context.dataset.label} · ${context.parsed.y == null ? '—' : money(context.parsed.y)}`,
            footer: items => {
              const point = data[items[0]?.dataIndex ?? -1]
              if (!point) return ''
              return point.realtime ? [observationLabel(point), tr('realtimeNote')] : observationLabel(point)
            }
          }
        }
      },
      scales: {
        x: {
          grid: { display: false },
          ticks: multiDay && query.value.granularity === 'hour'
            ? { color: colors.ink, autoSkip: false, maxRotation: 0, callback: (_value, index) => labels[index]?.endsWith(' 00:00') ? labels[index].slice(0, 5) : null }
            : { color: colors.ink, autoSkipPadding: 16, maxRotation: 0 }
        },
        y: {
          beginAtZero: false,
          grace: '5%',
          grid: { color: colors.grid },
          title: { display: true, text: 'USD', color: colors.ink },
          ticks: { color: colors.ink, callback: value => axisMoney(Number(value)) }
        }
      }
    }
  })
}
watch([canvas, points, loading, locale, isDark], renderChart, { flush: 'post' })
watch(queryKey, load, { immediate: true })

const themeObserver = typeof MutationObserver !== 'undefined' && typeof document !== 'undefined'
  ? new MutationObserver(() => { isDark.value = document.documentElement.classList.contains('dark') })
  : undefined
themeObserver?.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })

onBeforeUnmount(() => {
  controller?.abort()
  controller = undefined
  themeObserver?.disconnect()
  destroyChart()
})
</script>

<style scoped>
/* Same look as the finance view's panel controls; scoped parent styles do not reach child markup. */
.chart-heading { display:flex; justify-content:space-between; align-items:flex-start; gap:12px; margin-bottom:20px; }
.chart-heading h3 { font-size:14px; font-weight:600; }
.chart-heading p { margin-top:6px; font-size:11px; color:#6b7280; line-height:1.6; }
.date-presets { display:flex; flex-wrap:wrap; gap:3px; background:#94a3b80d; padding:4px; border-radius:10px; }
.date-presets button { padding:7px 12px; font-size:12px; border-radius:7px; color:#6b7280; }
.date-presets button.selected { background:var(--panel-bg, #fff); color:#6366f1; box-shadow:0 1px 4px #0f172a12; font-weight:600; }
.trend-stat { padding:10px 14px; border:1px solid var(--panel-border, #e5e7eb); border-radius:12px; min-width:0; }
.trend-stat dd { overflow-wrap:anywhere; }
</style>
