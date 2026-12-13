import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getOperationsFinance, type FinanceReport } from './api'

const presets = { today: '今天', yesterday: '昨天', '7d': '近7天', '30d': '近30天', month: '本月' } as const
type Preset = keyof typeof presets

function validDate(value: string) {
  const time = Date.parse(value)
  return Number.isFinite(time) && value >= '0001-01-01' && new Date(time).toISOString().slice(0, 10) === value
}

export function useOperationsReport() {
  const route = useRoute()
  const router = useRouter()
  const timezone = ref('Asia/Shanghai')
  const today = ref('')
  const start = ref(''), end = ref('')
  const activePreset = ref<Preset | ''>('today')
  const report = shallowRef<FinanceReport | null>(null)
  const loading = ref(false), error = ref(''), retryable = ref(false)
  const pendingDates = computed(() => !!report.value && !activePreset.value &&
    (report.value.start_date !== start.value || report.value.end_date !== end.value))
  let controller: AbortController | undefined
  let appliedPreset: Preset | '' = ''

  function setRange(preset: Preset) {
    activePreset.value = preset
    void load()
  }

  async function load() {
    controller?.abort()
    const preset = activePreset.value
    error.value = ''
    retryable.value = false
    if (preset !== appliedPreset || pendingDates.value) report.value = null
    if (!preset && (!validDate(start.value) || !validDate(end.value) || start.value > end.value ||
      Date.parse(end.value) - Date.parse(start.value) >= 90 * 86400000)) {
      loading.value = false
      error.value = '请选择有效日期，单次查询最多 90 天。'
      return
    }

    const request = new AbortController()
    controller = request
    loading.value = true
    const params = preset ? { preset } : { start_date: start.value, end_date: end.value }
    try {
      const result = await getOperationsFinance(params, request.signal)
      if (request.signal.aborted) return
      if (!validDate(result.start_date) || !validDate(result.end_date) || result.start_date > result.end_date ||
        result.rows.some(row => row.dimension === 'day' && (!validDate(row.key) || row.key < result.start_date || row.key > result.end_date))) {
        throw new Error('Invalid reporting period')
      }
      const zone = result.timezone || 'Asia/Shanghai'
      today.value = new Intl.DateTimeFormat('sv-SE', { timeZone: zone }).format(new Date(result.generated_at))
      timezone.value = zone
      start.value = result.start_date
      end.value = result.end_date
      appliedPreset = preset
      report.value = result
      const query = { ...route.query }
      delete query.preset
      delete query.start_date
      delete query.end_date
      void router.replace({ query: { ...query, ...params } })
    } catch (failure) {
      if (request.signal.aborted) return
      const invalidRange = (failure as { status?: number })?.status === 400
      retryable.value = !invalidRange
      error.value = invalidRange ? '请检查统计日期，结束日期不能晚于业务时区的今天。'
        : report.value ? '刷新失败，当前仍显示上次成功查询的数据。' : '经营数据加载失败，请重试。'
    } finally {
      if (controller === request) {
        loading.value = false
        controller = undefined
      }
    }
  }

  watch([() => route.query.preset, () => route.query.start_date, () => route.query.end_date], ([preset, from, to]) => {
    const custom = from !== undefined || to !== undefined
    if (report.value && (custom ? !appliedPreset && from === report.value.start_date && to === report.value.end_date
      : preset === appliedPreset)) return
    if (custom) {
      start.value = typeof from === 'string' ? from : ''
      end.value = typeof to === 'string' ? to : ''
      activePreset.value = ''
    } else {
      activePreset.value = typeof preset === 'string' && Object.prototype.hasOwnProperty.call(presets, preset)
        ? preset as Preset : 'today'
    }
    void load()
  }, { immediate: true })

  onBeforeUnmount(() => controller?.abort())
  return { timezone, today, start, end, activePreset, presets, pendingDates, report, loading, error, retryable, setRange, load }
}
