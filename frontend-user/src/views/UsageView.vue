<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { LineChart, PieChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import * as echarts from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import UserShell from '@/components/UserShell.vue'
import StateBlock from '@/components/StateBlock.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import AppIcon from '@/components/AppIcon.vue'
import { keysApi, usageApi } from '@/api'
import { useTheme } from '@/composables/useTheme'
import type {
  ApiKey,
  ModelStat,
  TrendDataPoint,
  UsageErrorDetail,
  UsageErrorRequest,
  UsageLog,
  UsageRecord,
  UsageSnapshotResponse,
  UsageStatsResponse
} from '@/types'
import { dateTime, errorMessage, numberCompact } from '@/utils/format'

echarts.use([LineChart, PieChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

type RangeMode = 'today' | '7d' | '30d' | 'custom'
type RowStatus = 'all' | 'success' | 'failed'

type UsageRow = {
  kind: 'usage'
  rowKey: string
  id: number
  requestId: string
  apiKeyName: string
  model: string
  status: 'success'
  tokens: number
  cost: number
  durationMs: number | null
  errorText: string
  createdAt: string
  sortTime: number
  source: UsageLog
}

type ErrorRow = {
  kind: 'error'
  rowKey: string
  id: number
  requestId: string
  apiKeyName: string
  model: string
  status: 'failed'
  tokens: number
  cost: number
  durationMs: number | null
  errorText: string
  createdAt: string
  sortTime: number
  source: UsageErrorRequest
}

type TableRow = UsageRow | ErrorRow

type DetailItem = {
  label: string
  value: string | number
  tone?: 'ok' | 'bad'
  copy?: boolean
}

const usageLogs = ref<UsageLog[]>([])
const errorLogs = ref<UsageErrorRequest[]>([])
const records = ref<UsageRecord[]>([])
const apiKeys = ref<ApiKey[]>([])
const stats = ref<UsageStatsResponse | null>(null)
const snapshot = ref<UsageSnapshotResponse | null>(null)
const usageTotal = ref(0)
const errorTotal = ref(0)
const page = ref(1)
const pageSize = ref(8)
const loading = ref(true)
const error = ref('')
const errorLogsUnavailable = ref('')
const detailDialogOpen = ref(false)
const detailRow = ref<TableRow | null>(null)
const usageDetail = ref<UsageLog | null>(null)
const errorDetail = ref<UsageErrorDetail | null>(null)
const detailLoading = ref(false)
const rangeMode = ref<RangeMode>('today')
const exporting = ref(false)
const exportProgress = ref('')
const trendChartEl = ref<HTMLDivElement | null>(null)
const modelChartEl = ref<HTMLDivElement | null>(null)
const { isDark } = useTheme()
let trendChart: ReturnType<typeof echarts.init> | null = null
let trendResizeObserver: ResizeObserver | null = null
let modelChart: ReturnType<typeof echarts.init> | null = null
let modelResizeObserver: ResizeObserver | null = null

const filters = reactive({
  model: '',
  api_key_id: '',
  status: 'all' as RowStatus,
  start_date: todayInput(),
  end_date: todayInput(),
  search: ''
})

const modelColors = ['#0968ff', '#13a6ad', '#536dfe', '#ff9138', '#7059ff', '#91a3bd']

const trendPoints = computed(() => snapshot.value?.trend || [])
const modelStats = computed(() => snapshot.value?.models || [])

const apiKeyNameByID = computed(() => {
  const out = new Map<number, string>()
  for (const key of apiKeys.value) {
    out.set(key.id, key.name || `#${key.id}`)
  }
  return out
})

const modelOptions = computed(() => {
  const names = new Set<string>()
  for (const model of modelStats.value) {
    if (model.model) {
      names.add(model.model)
    }
  }
  for (const log of usageLogs.value) {
    const name = log.requested_model || log.model
    if (name) {
      names.add(name)
    }
  }
  for (const item of errorLogs.value) {
    if (item.model) {
      names.add(item.model)
    }
  }
  return Array.from(names).sort((a, b) => a.localeCompare(b))
})

const tableRows = computed<TableRow[]>(() => {
  return records.value.map((item): TableRow => {
    const common = {
    rowKey: `${item.kind}-${item.id}`,
    id: item.id,
    requestId: item.request_id || `#${item.id}`,
    apiKeyName: item.api_key_name || '-',
    model: item.model || '-',
    status: item.status,
    tokens: item.tokens || 0,
    cost: item.cost || 0,
    durationMs: item.duration_ms,
    errorText: item.error_text || '-',
    createdAt: item.created_at,
    sortTime: timestamp(item.created_at)
    }
    return item.kind === 'success'
      ? { ...common, kind: 'usage', status: 'success', source: { id: item.id } as UsageLog }
      : { ...common, kind: 'error', status: 'failed', source: { id: item.id } as UsageErrorRequest }
  })
})

const filteredRows = computed(() => tableRows.value)

const displayTotal = computed(() => {
  return usageTotal.value
})

const totalPages = computed(() => Math.max(1, Math.ceil(displayTotal.value / pageSize.value)))

const visibleRows = computed(() => filteredRows.value)

const requestCount = computed(() => Number(stats.value?.total_requests || 0))
const totalCost = computed(() => Number(stats.value?.total_actual_cost || 0))
const averageLatency = computed(() => Number(stats.value?.average_duration_ms || 0))
const failedCount = computed(() => errorTotal.value)

const rangeLabel = computed(() => {
  switch (rangeMode.value) {
    case 'today':
      return '今日'
    case '7d':
      return '7 天'
    case '30d':
      return '30 天'
    default:
      return '筛选'
  }
})

const trendChartLabels = computed(() => trendPoints.value.map((item) => compactTrendLabel(item.date)))

const failureSeries = computed(() => {
  const labels = trendPoints.value.map((item) => item.date)
  if (!labels.length) {
    return errorLogs.value.length ? [errorLogs.value.length] : []
  }
  const counts = new Map<string, number>()
  for (const item of errorLogs.value) {
    const key = bucketFor(item.created_at || '', snapshot.value?.granularity)
    counts.set(key, (counts.get(key) || 0) + 1)
  }
  return labels.map((label, index) => {
    const failed = counts.get(label) || 0
    const success = Number(trendPoints.value[index]?.requests || 0)
    const total = success + failed
    return total > 0 ? (failed / total) * 100 : 0
  })
})

const trendChartOption = computed(() => {
  const dark = isDark.value
  const labelColor = dark ? '#9db0ca' : '#526b90'
  const gridColor = dark ? '#2b4059' : '#dce8f6'
  const tooltipBg = dark ? 'rgba(11, 23, 39, .96)' : 'rgba(255, 255, 255, .98)'
  const tooltipBorder = dark ? '#304763' : '#cfe0f8'
  const requestData = trendPoints.value.map((item) => Number(item.requests || 0))
  const costData = trendPoints.value.map((item) => Number(item.actual_cost || 0))
  const failureData = failureSeries.value.map((item) => Number(item || 0))

  return {
    color: ['#0968ff', '#13a6ad', '#ff3d4f'],
    animationDuration: 260,
    tooltip: {
      trigger: 'axis',
      appendToBody: true,
      backgroundColor: tooltipBg,
      borderColor: tooltipBorder,
      borderWidth: 1,
      textStyle: { color: dark ? '#dce8f8' : '#12325c', fontSize: 12 },
      axisPointer: {
        type: 'line',
        lineStyle: { color: dark ? '#47709f' : '#9fc4fb', width: 1 }
      },
      formatter(params: unknown) {
        const rows = Array.isArray(params) ? params : [params]
        const title = String((rows[0] as { axisValueLabel?: string } | undefined)?.axisValueLabel || '')
        const lines = rows.map((row) => {
          const item = row as { marker?: string; seriesName?: string; value?: number }
          const name = item.seriesName || ''
          const value = Number(item.value || 0)
          const formatted = name === '消耗（USD）' ? usd(value, 3) : name === '失败率(%)' ? `${value.toFixed(2)}%` : numberCompact(value)
          return `${item.marker || ''}${name}: ${formatted}`
        })
        return [title, ...lines].filter(Boolean).join('<br/>')
      }
    },
    legend: {
      top: 0,
      left: 'center',
      itemWidth: 22,
      itemHeight: 3,
      icon: 'roundRect',
      textStyle: { color: labelColor, fontSize: 12 },
      data: ['请求量', '消耗（USD）', '失败率(%)']
    },
    grid: {
      top: 44,
      right: 82,
      bottom: 30,
      left: 48,
      containLabel: true
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: trendChartLabels.value,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        color: labelColor,
        fontSize: 12,
        hideOverlap: true
      }
    },
    yAxis: [
      {
        type: 'value',
        min: 0,
        max: requestAxisMax,
        minInterval: 1,
        splitNumber: 3,
        axisLabel: {
          color: '#0968ff',
          formatter: (value: number) => numberCompact(value)
        },
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } }
      },
      {
        type: 'value',
        min: 0,
        max: moneyAxisMax,
        splitNumber: 3,
        axisLabel: {
          color: '#0aa897',
          formatter: (value: number) => usd(value, value >= 10 ? 0 : 2)
        },
        splitLine: { show: false }
      },
      {
        type: 'value',
        min: 0,
        max: 100,
        offset: 44,
        axisLabel: {
          color: '#e54858',
          formatter: '{value}%'
        },
        splitLine: { show: false }
      }
    ],
    series: [
      {
        name: '请求量',
        type: 'line',
        yAxisIndex: 0,
        data: requestData,
        smooth: true,
        showSymbol: false,
        symbol: 'circle',
        symbolSize: 6,
        lineStyle: { width: 3 },
        areaStyle: { color: 'rgba(9, 104, 255, .10)' },
        emphasis: { focus: 'series' }
      },
      {
        name: '消耗（USD）',
        type: 'line',
        yAxisIndex: 1,
        data: costData,
        smooth: true,
        showSymbol: false,
        symbol: 'circle',
        symbolSize: 6,
        lineStyle: { width: 2.5 },
        areaStyle: { color: 'rgba(19, 166, 173, .10)' },
        emphasis: { focus: 'series' }
      },
      {
        name: '失败率(%)',
        type: 'line',
        yAxisIndex: 2,
        data: failureData,
        smooth: true,
        showSymbol: false,
        symbol: 'circle',
        symbolSize: 6,
        lineStyle: { width: 2.5 },
        emphasis: { focus: 'series' }
      }
    ]
  }
})

const modelBreakdown = computed(() => {
  const stats = modelStats.value.slice(0, 6)
  const costTotal = stats.reduce((sum, item) => sum + Number(item.actual_cost || 0), 0)
  const requestTotal = stats.reduce((sum, item) => sum + Number(item.requests || 0), 0)
  const basis = costTotal > 0 ? 'cost' : 'requests'
  const total = basis === 'cost' ? costTotal : requestTotal
  return stats.map((item, index) => {
    const value = basis === 'cost' ? Number(item.actual_cost || 0) : Number(item.requests || 0)
    return {
      ...item,
      value,
      color: modelColors[index] || modelColors[modelColors.length - 1],
      percent: total > 0 ? Math.round((value / total) * 100) : 0
    }
  })
})

const modelChartOption = computed(() => {
  const dark = isDark.value
  const usesCost = modelBreakdown.value.some((item) => Number(item.actual_cost || 0) > 0)
  return {
    color: modelBreakdown.value.map((item) => item.color),
    animationDuration: 420,
    tooltip: {
      trigger: 'item',
      appendToBody: true,
      backgroundColor: dark ? 'rgba(11, 23, 39, .96)' : 'rgba(255, 255, 255, .98)',
      borderColor: dark ? '#304763' : '#cfe0f8',
      borderWidth: 1,
      textStyle: { color: dark ? '#dce8f8' : '#12325c', fontSize: 12 },
      formatter(params: unknown) {
        const item = params as { marker?: string; name?: string; value?: number; percent?: number }
        const value = usesCost ? usd(Number(item.value || 0), 4) : `${numberCompact(item.value)} 次`
        return `${item.marker || ''}${item.name || '-'}<br/>${value} · ${Number(item.percent || 0).toFixed(1)}%`
      }
    },
    series: [{
      name: '模型消耗占比',
      type: 'pie',
      radius: '88%',
      center: ['50%', '50%'],
      minAngle: 2,
      avoidLabelOverlap: true,
      itemStyle: {
        borderRadius: 3,
        borderColor: dark ? '#0d1c30' : '#ffffff',
        borderWidth: 3
      },
      label: { show: false },
      labelLine: { show: false },
      emphasis: {
        scale: true,
        scaleSize: 7,
        itemStyle: { shadowBlur: 14, shadowColor: 'rgba(9, 104, 255, .22)' }
      },
      data: modelBreakdown.value.map((item) => ({ name: item.model, value: item.value }))
    }]
  }
})

const selectedDetail = computed<DetailItem[]>(() => {
  if (!detailRow.value) {
    return []
  }
  if (detailRow.value.kind === 'error') {
    const item: UsageErrorDetail = errorDetail.value || { ...detailRow.value.source }
    return [
      { label: '请求 ID', value: item.request_id || item.client_request_id || `ERR-${item.id}`, copy: true },
      { label: '状态', value: '失败', tone: 'bad' },
      { label: '模型', value: item.model || '-' },
      { label: '错误原因', value: item.message || errorCategoryLabel(item.category) || '-' },
      { label: '响应状态', value: item.upstream_status_code || item.status_code || '-' },
      { label: 'API Key', value: item.key_name || '-' },
      { label: '入口', value: item.inbound_endpoint || '-' },
      { label: '客户端 IP', value: item.client_ip || '-' },
      { label: '错误正文', value: item.error_body || '-' }
    ]
  }
  const item = usageDetail.value || detailRow.value.source
  return [
    { label: '请求 ID', value: item.request_id || `#${item.id}`, copy: true },
    { label: '状态', value: '成功', tone: 'ok' },
    { label: '模型', value: item.requested_model || item.model || '-' },
    { label: 'API Key', value: usageApiKeyName(item) },
    { label: 'Token', value: numberCompact(item.total_tokens ?? tokenTotal(item)) },
    { label: '输入 / 输出', value: `${numberCompact(item.input_tokens)} / ${numberCompact(item.output_tokens)}` },
    { label: '缓存写 / 读', value: `${numberCompact(item.cache_creation_tokens)} / ${numberCompact(item.cache_read_tokens)}` },
    { label: '耗时', value: durationLabel(item.duration_ms) },
    { label: '扣费', value: usd(item.actual_cost) },
    { label: '入口', value: item.inbound_endpoint || '-' },
    { label: '请求类型', value: requestTypeLabel(item.request_type) },
    { label: '创建时间', value: dateTime(item.created_at) }
  ]
})

function todayInput() {
  return dateInput(new Date())
}

function dateInput(date: Date) {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function shiftDate(days: number) {
  const date = new Date()
  date.setDate(date.getDate() + days)
  return dateInput(date)
}

function timestamp(value?: string) {
  const next = value ? new Date(value).getTime() : 0
  return Number.isNaN(next) ? 0 : next
}

function tokenTotal(log: UsageLog) {
  return Number(log.input_tokens || 0)
    + Number(log.output_tokens || 0)
    + Number(log.cache_creation_tokens || 0)
    + Number(log.cache_read_tokens || 0)
}

function usageApiKeyName(log: UsageLog) {
  return log.api_key?.name || apiKeyNameByID.value.get(Number(log.api_key_id || 0)) || (log.api_key_id ? `#${log.api_key_id}` : '-')
}

function usd(value?: number | null, digits = 3) {
  return `$${Number(value || 0).toFixed(digits)}`
}

function durationLabel(value?: number | null) {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return '-'
  }
  const seconds = value / 1000
  const digits = seconds >= 10 ? 1 : 2
  return `${seconds.toFixed(digits).replace(/\.?0+$/, '')}s`
}

function requestTypeLabel(value?: string | number | null) {
  if (value === 1 || value === 'sync') {
    return '同步'
  }
  if (value === 2 || value === 'stream') {
    return '流式'
  }
  if (value === 3 || value === 'ws_v2') {
    return 'WS v2'
  }
  return value ? String(value) : '-'
}

function errorCategoryLabel(value?: string) {
  const labels: Record<string, string> = {
    auth: '认证失败',
    service_unavailable: '服务不可用',
    upstream: '上游错误',
    internal: '内部错误',
    rate_limit: '限流',
    quota: '额度不足',
    invalid_request: '请求无效',
    cyber: '内容安全拦截',
    other: '其他错误'
  }
  return value ? labels[value] || value : ''
}

function filterParams() {
  return {
    model: filters.model || undefined,
    api_key_id: filters.api_key_id || undefined,
    start_date: filters.start_date || undefined,
    end_date: filters.end_date || undefined,
    status: filters.status,
    search: filters.search.trim() || undefined,
    sort_by: 'created_at',
    sort_order: 'desc'
  }
}

function snapshotGranularity() {
  return rangeMode.value === 'today' ? 'hour' : 'day'
}

async function loadKeys() {
  try {
    const res = await keysApi.listKeys({ page: 1, page_size: 100, sort_by: 'created_at', sort_order: 'desc' })
    apiKeys.value = res.items || []
  } catch {
    apiKeys.value = []
  }
}

async function load() {
  loading.value = true
  error.value = ''
  errorLogsUnavailable.value = ''
  const baseParams = filterParams()
  try {
    const [list, statData, snap] = await Promise.all([
      usageApi.listRecords({ ...baseParams, page: page.value, page_size: pageSize.value }),
      usageApi.usageStats(baseParams),
      usageApi.usageSnapshot({
        ...baseParams,
        include_trend: true,
        include_model_stats: true,
        granularity: snapshotGranularity()
      })
    ])
    records.value = list.items || []
    usageTotal.value = list.total || 0
    stats.value = statData
    snapshot.value = snap
    if (filters.status === 'failed') {
      errorTotal.value = list.total || 0
    } else if (filters.status === 'success') {
      errorTotal.value = 0
    } else {
      const failed = await usageApi.listRecords({ ...baseParams, status: 'failed', page: 1, page_size: 1 }).catch(() => null)
      errorTotal.value = failed?.total || 0
    }
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

function softErrorMessage(err: unknown) {
  const status = typeof err === 'object' && err && 'status' in err ? Number((err as { status?: unknown }).status) : 0
  if (status === 403) {
    return '错误日志查看未开启'
  }
  if (status === 404 || status === 503) {
    return '错误日志暂不可用'
  }
  return errorMessage(err)
}

function applyRange(mode: RangeMode) {
  rangeMode.value = mode
  page.value = 1
  if (mode === 'today') {
    filters.start_date = todayInput()
    filters.end_date = todayInput()
    load()
    return
  }
  if (mode === '7d') {
    filters.start_date = shiftDate(-6)
    filters.end_date = todayInput()
    load()
    return
  }
  if (mode === '30d') {
    filters.start_date = shiftDate(-29)
    filters.end_date = todayInput()
    load()
  }
}

function query() {
  page.value = 1
  load()
}

function resetFilters() {
  filters.model = ''
  filters.api_key_id = ''
  filters.status = 'all'
  filters.search = ''
  rangeMode.value = 'today'
  filters.start_date = todayInput()
  filters.end_date = todayInput()
  page.value = 1
  load()
}

function prevPage() {
  if (page.value > 1) {
    page.value -= 1
    load()
  }
}

function nextPage() {
  if (page.value < totalPages.value) {
    page.value += 1
    load()
  }
}

async function openDetail(row: TableRow) {
  detailDialogOpen.value = true
  detailRow.value = row
  usageDetail.value = null
  errorDetail.value = null
  detailLoading.value = true
  try {
    if (row.kind === 'usage') {
      usageDetail.value = await usageApi.usageDetail(row.id)
    } else {
      errorDetail.value = await usageApi.usageErrorDetail(row.id)
    }
  } catch {
    if (row.kind === 'usage') {
      usageDetail.value = row.source
    } else {
      errorDetail.value = row.source
    }
  } finally {
    detailLoading.value = false
  }
}

function closeDetail() {
  detailDialogOpen.value = false
}

async function copyText(value: unknown) {
  const text = String(value || '')
  if (!text || text === '-') {
    return
  }
  await navigator.clipboard?.writeText(text)
}

async function exportRows() {
  if (exporting.value) return
  exporting.value = true
  exportProgress.value = '准备导出...'
  error.value = ''
  const all: UsageRecord[] = []
  try {
    let exportPage = 1
    let total = 0
    do {
      const result = await usageApi.listRecords({ ...filterParams(), page: exportPage, page_size: 100 })
      all.push(...(result.items || []))
      total = result.total || 0
      exportProgress.value = `已获取 ${Math.min(all.length, total)} / ${total}`
      exportPage += 1
    } while (all.length < total)
  } catch (errValue) {
    error.value = `导出失败：${errorMessage(errValue)}`
    return
  } finally {
    exporting.value = false
  }
  const header = ['时间', '请求 ID', 'API Key', '模型', '状态', 'Token', '扣费', '耗时', '错误信息']
  const lines = all.map((row) => [
    dateTime(row.created_at), row.request_id, row.api_key_name, row.model,
    row.status === 'success' ? '成功' : '失败', String(row.tokens), usd(row.cost),
    durationLabel(row.duration_ms), row.error_text
  ])
  const csv = [header, ...lines].map((line) => line.map(csvCell).join(',')).join('\n')
  const blob = new Blob([`\uFEFF${csv}`], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = `usage-${filters.start_date || 'all'}-${filters.end_date || 'now'}.csv`
  anchor.click()
  URL.revokeObjectURL(url)
}

function csvCell(value: string) {
  return `"${String(value).replace(/"/g, '""')}"`
}

function requestAxisMax(extent: { max: number }) {
  return Math.max(1, Math.ceil(extent.max * 1.2))
}

function moneyAxisMax(extent: { max: number }) {
  if (extent.max <= 0) {
    return 1
  }
  const padded = extent.max * 1.2
  if (padded < 0.1) {
    return Number(padded.toFixed(3))
  }
  if (padded < 10) {
    return Number(padded.toFixed(2))
  }
  return Math.ceil(padded)
}

function compactTrendLabel(value: string) {
  if (!value) {
    return ''
  }
  if (value.includes(' ')) {
    return value.split(' ')[1]?.slice(0, 5) || value
  }
  return value.slice(5) || value
}

function bucketFor(value: string, granularity?: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  const day = dateInput(date)
  if (granularity === 'hour') {
    return `${day} ${String(date.getHours()).padStart(2, '0')}:00`
  }
  return day
}

function renderTrendChart() {
  void nextTick(() => {
    const el = trendChartEl.value
    if (loading.value || !el || !trendPoints.value.length) {
      return
    }
    if (!trendChart) {
      trendChart = echarts.init(el)
      trendResizeObserver = new ResizeObserver(() => trendChart?.resize())
      trendResizeObserver.observe(el)
    }
    trendChart.setOption(trendChartOption.value, true)
    trendChart.resize()
  })
}

function disposeTrendChart() {
  trendResizeObserver?.disconnect()
  trendResizeObserver = null
  trendChart?.dispose()
  trendChart = null
}

function renderModelChart() {
  void nextTick(() => {
    const el = modelChartEl.value
    if (loading.value || !el || !modelBreakdown.value.length) {
      return
    }
    if (!modelChart) {
      modelChart = echarts.init(el)
      modelResizeObserver = new ResizeObserver(() => modelChart?.resize())
      modelResizeObserver.observe(el)
    }
    modelChart.setOption(modelChartOption.value, true)
    modelChart.resize()
  })
}

function disposeModelChart() {
  modelResizeObserver?.disconnect()
  modelResizeObserver = null
  modelChart?.dispose()
  modelChart = null
}

watch(trendChartOption, () => renderTrendChart(), { flush: 'post' })
watch(modelChartOption, () => renderModelChart(), { flush: 'post' })
watch(
  loading,
  (isLoading) => {
    if (!isLoading) {
      renderTrendChart()
      renderModelChart()
    }
  },
  { flush: 'post' }
)
watch(
  () => trendPoints.value.length,
  (length) => {
    if (!length) {
      disposeTrendChart()
      return
    }
    if (!loading.value) {
      renderTrendChart()
    }
  },
  { flush: 'post' }
)
watch(
  () => modelBreakdown.value.length,
  (length) => {
    if (!length) {
      disposeModelChart()
      return
    }
    if (!loading.value) {
      renderModelChart()
    }
  },
  { flush: 'post' }
)

onMounted(() => {
  loadKeys()
  load()
  renderTrendChart()
  renderModelChart()
})

onBeforeUnmount(() => {
  disposeTrendChart()
  disposeModelChart()
})
</script>

<template>
  <UserShell>
    <div class="usagePage">
      <div class="usageStatsGrid">
        <article class="usageStatCard blue">
          <div class="usageStatIcon"><AppIcon name="usage" :size="28" /></div>
          <div>
            <span>{{ rangeLabel }}请求</span>
            <strong>{{ numberCompact(requestCount) }}</strong>
          </div>
        </article>
        <article class="usageStatCard teal">
          <div class="usageStatIcon"><AppIcon name="wallet" :size="28" /></div>
          <div>
            <span>{{ rangeLabel }}消耗</span>
            <strong>{{ usd(totalCost, 2) }}</strong>
          </div>
        </article>
        <article class="usageStatCard indigo">
          <div class="usageStatIcon"><AppIcon name="dashboard" :size="28" /></div>
          <div>
            <span>平均响应</span>
            <strong>{{ durationLabel(averageLatency) }}</strong>
          </div>
        </article>
        <article class="usageStatCard red">
          <div class="usageStatIcon"><AppIcon name="alert" :size="28" /></div>
          <div>
            <span>失败请求</span>
            <strong>{{ numberCompact(failedCount) }}</strong>
            <small v-if="errorLogsUnavailable">{{ errorLogsUnavailable }}</small>
          </div>
        </article>
      </div>

      <section class="usageFilterPanel">
        <h2>筛选记录</h2>
        <div class="filterGrid">
          <div class="fieldGroup">
            <span>时间范围</span>
            <div class="rangeTabs">
              <button :class="{ active: rangeMode === 'today' }" @click="applyRange('today')">今天</button>
              <button :class="{ active: rangeMode === '7d' }" @click="applyRange('7d')">7 天</button>
              <button :class="{ active: rangeMode === '30d' }" @click="applyRange('30d')">30 天</button>
              <button :class="{ active: rangeMode === 'custom' }" @click="rangeMode = 'custom'">自定义</button>
            </div>
          </div>
          <label class="fieldGroup">
            <span>API Key</span>
            <select v-model="filters.api_key_id">
              <option value="">全部密钥</option>
              <option v-for="key in apiKeys" :key="key.id" :value="String(key.id)">{{ key.name || `#${key.id}` }}</option>
            </select>
          </label>
          <label class="fieldGroup">
            <span>模型</span>
            <select v-model="filters.model">
              <option value="">全部模型</option>
              <option v-for="model in modelOptions" :key="model" :value="model">{{ model }}</option>
            </select>
          </label>
          <label class="fieldGroup">
            <span>状态</span>
            <select v-model="filters.status" @change="page = 1">
              <option value="all">全部状态</option>
              <option value="success">成功</option>
              <option value="failed">失败</option>
            </select>
          </label>
        </div>
        <div v-if="rangeMode === 'custom'" class="customDates">
          <input v-model="filters.start_date" type="date" />
          <input v-model="filters.end_date" type="date" />
        </div>
        <div class="filterActions">
          <label class="searchField">
            <AppIcon name="search" />
            <input v-model="filters.search" placeholder="搜索请求 ID 或密钥名称" @keyup.enter="query" />
          </label>
          <button class="secondary" @click="resetFilters">重置</button>
          <button class="primary" @click="query">查询</button>
        </div>
      </section>

      <div class="analyticsGrid">
        <section class="usagePanel trendPanel">
          <div class="panelTitleRow">
            <div>
              <h2>调用趋势</h2>
              <p>请求量、消耗与失败率趋势</p>
            </div>
          </div>
          <StateBlock v-if="loading" type="loading" title="正在加载趋势" />
          <StateBlock v-else-if="!trendPoints.length" title="暂无趋势数据" />
          <div v-show="!loading && trendPoints.length" class="trendChart">
            <div ref="trendChartEl" class="usageEchartsTrend" role="img" aria-label="调用趋势" />
          </div>
        </section>

        <section class="usagePanel modelPanel">
          <div class="panelTitleRow">
            <div>
              <h2>模型消耗占比</h2>
              <p>按实际扣费优先统计</p>
            </div>
          </div>
          <StateBlock v-if="loading" type="loading" title="正在加载模型统计" />
          <StateBlock v-else-if="!modelBreakdown.length" title="暂无模型统计" />
          <div v-show="!loading && modelBreakdown.length" class="modelChartWrap">
            <div ref="modelChartEl" class="modelEchartsDonut" role="img" aria-label="模型消耗占比饼图" />
            <div class="modelLegend">
              <div v-for="item in modelBreakdown" :key="item.model" class="modelLegendRow">
                <span><i :style="{ backgroundColor: item.color }" />{{ item.model }}</span>
                <b>{{ item.percent }}%</b>
              </div>
            </div>
          </div>
        </section>
      </div>

      <section class="usagePanel detailTablePanel">
        <div class="panelTitleRow tableTitleRow">
          <div>
            <h2>调用明细</h2>
          </div>
          <div class="tableTitleActions">
            <span class="tableCount">共 {{ numberCompact(displayTotal) }} 条</span>
            <button class="secondary detailExportButton" :disabled="exporting" @click="exportRows">
              <AppIcon name="download" />
              <span>{{ exporting ? exportProgress : '导出记录' }}</span>
            </button>
          </div>
        </div>

        <StateBlock v-if="loading" type="loading" title="正在加载使用记录" />
        <StateBlock v-else-if="error" type="error" :message="error" @retry="load" />
        <StateBlock v-else-if="!visibleRows.length" title="暂无使用记录" message="命中筛选条件的调用记录为空。" />
        <template v-else>
          <div class="usageTableWrap">
            <table class="usageTable">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>请求 ID</th>
                  <th>API Key</th>
                  <th>模型</th>
                  <th>状态</th>
                  <th>Token</th>
                  <th>消耗</th>
                  <th>延迟</th>
                  <th>错误信息</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in visibleRows"
                  :key="row.rowKey"
                  :class="{ selected: detailRow?.rowKey === row.rowKey }"
                  @click="openDetail(row)"
                >
                  <td>{{ dateTime(row.createdAt) }}</td>
                  <td class="linkCell">{{ row.requestId }}</td>
                  <td>{{ row.apiKeyName }}</td>
                  <td>{{ row.model }}</td>
                  <td>
                    <span class="statusBadge" :class="row.status">{{ row.status === 'success' ? '成功' : '失败' }}</span>
                  </td>
                  <td>{{ numberCompact(row.tokens) }}</td>
                  <td>{{ usd(row.cost) }}</td>
                  <td :class="{ warnText: row.status === 'failed' }">{{ durationLabel(row.durationMs) }}</td>
                  <td>{{ row.errorText }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="pager">
            <button class="secondary" :disabled="page <= 1" @click="prevPage">上一页</button>
            <span>{{ page }} / {{ totalPages }}</span>
            <button class="secondary" :disabled="page >= totalPages" @click="nextPage">下一页</button>
          </div>
        </template>
      </section>

      <BaseDialog :open="detailDialogOpen" title="请求详情" size="xl" close-on-backdrop @close="closeDetail">
        <StateBlock v-if="detailLoading" type="loading" title="正在加载详情" />
        <div v-else-if="detailRow" class="requestDetail">
          <div v-for="item in selectedDetail" :key="item.label" class="detailItem">
            <div class="detailLabel">
              <AppIcon :name="item.tone === 'bad' ? 'alert' : item.tone === 'ok' ? 'check' : 'usage'" :size="18" />
              <span>{{ item.label }}</span>
            </div>
            <div class="detailValue" :class="{ ok: item.tone === 'ok', bad: item.tone === 'bad' }">
              <span>{{ item.value }}</span>
              <button v-if="item.copy" class="copyDetail" title="复制" @click="copyText(item.value)">
                <AppIcon name="copy" :size="16" />
              </button>
            </div>
          </div>
        </div>
      </BaseDialog>
    </div>
  </UserShell>
</template>

<style scoped>
.usagePage {
  display: grid;
  gap: 16px;
}

.usageStatsGrid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.usageStatCard {
  min-height: 132px;
  border: 1px solid #d7e7f8;
  border-radius: 8px;
  background: rgba(255, 255, 255, .94);
  box-shadow: 0 10px 24px rgba(24, 82, 143, .06);
  display: grid;
  grid-template-columns: 54px minmax(0, 1fr);
  gap: 14px;
  align-items: center;
  padding: 18px 20px;
  position: relative;
  overflow: hidden;
}

.usageStatIcon {
  width: 52px;
  height: 52px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: currentColor;
  background: color-mix(in srgb, currentColor 12%, white);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, currentColor 28%, white);
}

.usageStatCard span {
  display: block;
  color: #526b90;
  font-size: 14px;
}

.usageStatCard strong {
  display: block;
  margin-top: 7px;
  color: #0a1633;
  font-size: 30px;
  line-height: 1.1;
  white-space: nowrap;
}

.usageStatCard small {
  display: block;
  margin-top: 5px;
  color: #7186a6;
}

.usageStatCard.blue { color: #0968ff; }
.usageStatCard.teal { color: #13a6ad; }
.usageStatCard.indigo { color: #536dfe; }
.usageStatCard.red { color: #ff3d4f; }

.usageFilterPanel,
.usagePanel {
  border: 1px solid #d7e7f8;
  border-radius: 8px;
  background: rgba(255, 255, 255, .94);
  box-shadow: 0 10px 24px rgba(24, 82, 143, .055);
}

.usageFilterPanel {
  padding: 16px 20px;
}

.usageFilterPanel h2,
.usagePanel h2 {
  margin: 0;
  color: #0a1633;
  font-size: 18px;
}

.filterGrid {
  display: grid;
  grid-template-columns: minmax(280px, 1.4fr) repeat(3, minmax(150px, 1fr));
  gap: 14px;
  margin-top: 12px;
}

.fieldGroup {
  display: grid;
  min-width: 0;
  gap: 8px;
  color: #526b90;
  font-size: 14px;
}

.fieldGroup select,
.customDates input,
.searchField {
  height: 40px;
  border: 1px solid #cfdef2;
  border-radius: 6px;
  background-color: white;
}

.fieldGroup select {
  width: 100%;
  padding: 0 36px 0 12px;
  color: #203c66;
}

.customDates input {
  width: 100%;
  padding: 0 12px;
  color: #203c66;
}

.rangeTabs {
  height: 40px;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border: 1px solid #cfdef2;
  border-radius: 6px;
  overflow: hidden;
  background: white;
}

.rangeTabs button {
  border: 0;
  border-right: 1px solid #e0e9f6;
  color: #48658d;
  background: transparent;
  font-weight: 700;
}

.rangeTabs button:last-child {
  border-right: 0;
}

.rangeTabs button.active {
  color: white;
  background: linear-gradient(180deg, #2d89ff, #0865f5);
}

.customDates {
  display: grid;
  grid-template-columns: repeat(2, minmax(170px, 220px));
  gap: 12px;
  margin-top: 14px;
}

.filterActions {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) 88px 88px;
  gap: 12px;
  margin-top: 14px;
}

.searchField {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  color: #8aa0bd;
}

.searchField input {
  width: 100%;
  min-width: 0;
  border: 0;
  outline: 0;
  color: #203c66;
}

.analyticsGrid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(420px, .85fr);
  gap: 16px;
}

.usagePanel {
  overflow: hidden;
}

.panelTitleRow {
  min-height: 56px;
  padding: 14px 20px 10px;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.panelTitleRow p {
  margin: 3px 0 0;
  color: #647b9d;
  font-size: 13px;
}

.modelLegendRow span {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.modelLegendRow i {
  width: 18px;
  height: 3px;
  border-radius: 999px;
  display: inline-block;
}

.trendChart {
  height: 286px;
  padding: 4px 8px 12px;
}

.usageEchartsTrend {
  width: 100%;
  height: 100%;
  min-height: 266px;
}

.modelChartWrap {
  min-height: 274px;
  display: grid;
  grid-template-columns: minmax(180px, 220px) minmax(0, 1fr);
  gap: 12px;
  align-items: center;
  padding: 0 20px 16px;
}

.modelEchartsDonut {
  width: 210px;
  height: 210px;
  max-width: 100%;
  justify-self: center;
}

.modelLegend {
  display: grid;
  gap: 10px;
  width: min(100%, 200px);
}

.modelLegendRow {
  display: grid;
  grid-template-columns: minmax(0, 150px) 42px;
  align-items: center;
  gap: 8px;
  color: #294670;
}

.modelLegendRow span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.modelLegendRow b {
  color: #0a1633;
  text-align: right;
}

.tableTitleRow {
  align-items: center;
  min-height: 56px;
  padding-bottom: 8px;
}

.tableCount {
  color: #647b9d;
}

.tableTitleActions {
  display: flex;
  align-items: center;
  gap: 14px;
}

.detailExportButton {
  min-width: 160px;
  min-height: 40px;
  white-space: nowrap;
}

.usageTableWrap {
  overflow-x: auto;
  margin: 0 20px;
  border: 1px solid #dfe9f6;
  border-radius: 8px;
}

.usageTable {
  width: 100%;
  min-width: 1020px;
  border-collapse: collapse;
}

.usageTable th,
.usageTable td {
  height: 44px;
  padding: 0 12px;
  border-bottom: 1px solid #e5eef8;
  text-align: left;
  white-space: nowrap;
}

.usageTable th {
  color: #557094;
  font-weight: 700;
  background: #f7fbff;
}

.usageTable tbody tr {
  cursor: pointer;
  transition: background .15s ease, box-shadow .15s ease;
}

.usageTable tbody tr:hover,
.usageTable tbody tr.selected {
  background: #edf6ff;
  box-shadow: inset 3px 0 0 #0968ff;
}

.linkCell {
  color: #315b86;
  font-weight: 700;
}

.statusBadge {
  min-width: 44px;
  min-height: 26px;
  border-radius: 6px;
  display: inline-grid;
  place-items: center;
  padding: 0 9px;
  font-size: 13px;
  font-weight: 800;
}

.statusBadge.success {
  color: #098a77;
  background: #e8faf5;
}

.statusBadge.failed {
  color: #e53939;
  background: #fff0f0;
}

.warnText {
  color: #ef6c00;
  font-weight: 700;
}

.pager {
  min-height: 62px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
}

.requestDetail {
  border: 1px solid #dfe9f6;
  border-radius: 8px;
  overflow: hidden;
}

.detailItem {
  display: grid;
  grid-template-columns: 128px minmax(0, 1fr);
  min-height: 70px;
  border-bottom: 1px solid #e9f0f8;
}

.detailItem:last-child {
  border-bottom: 0;
}

.detailLabel,
.detailValue {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px;
  min-width: 0;
}

.detailLabel {
  color: #526b90;
  background: #f7fbff;
}

.detailValue {
  justify-content: space-between;
  color: #14294d;
  font-weight: 700;
}

.detailValue span {
  min-width: 0;
  overflow-wrap: anywhere;
}

.detailValue.ok span {
  color: #098a77;
}

.detailValue.bad span {
  color: #e53939;
}

.copyDetail {
  width: 32px;
  height: 32px;
  border: 0;
  border-radius: 6px;
  color: #48658d;
  background: transparent;
  display: grid;
  place-items: center;
  flex: none;
}

.copyDetail:hover {
  color: #0968ff;
  background: #edf6ff;
}

:global(:root[data-theme="dark"] .fieldGroup select) {
  color: #e7effa;
  background-color: #0d1c30;
  border-color: #304763;
  background-image:
    linear-gradient(45deg, transparent 50%, #9db0ca 50%),
    linear-gradient(135deg, #9db0ca 50%, transparent 50%);
  background-position:
    calc(100% - 16px) calc(50% - 2px),
    calc(100% - 11px) calc(50% - 2px);
  background-repeat: no-repeat;
  background-size: 5px 5px;
}

:global(:root[data-theme="dark"] .fieldGroup select:hover) {
  background-color: #10233a;
  border-color: #47709f;
}

:global(:root[data-theme="dark"] .fieldGroup select:focus) {
  border-color: #69a7ff;
  box-shadow: 0 0 0 3px rgba(105, 167, 255, .16);
}

:global(:root[data-theme="dark"] .fieldGroup select option) {
  color: #e7effa;
  background: #0d1c30;
}

@media (max-width: 1160px) {
  .usageStatsGrid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .filterGrid,
  .analyticsGrid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .usageStatsGrid,
  .filterActions,
  .customDates {
    grid-template-columns: 1fr;
  }

  .modelChartWrap {
    grid-template-columns: 1fr;
    gap: 8px;
  }

  .modelLegend {
    justify-self: center;
  }

  .usageStatCard {
    grid-template-columns: 54px minmax(0, 1fr);
    padding: 18px;
  }

  .usageStatIcon {
    width: 52px;
    height: 52px;
  }

  .usageStatCard strong {
    font-size: 24px;
  }

  .panelTitleRow {
    flex-direction: column;
  }

  .tableTitleActions {
    width: 100%;
    justify-content: space-between;
  }

  .detailItem {
    grid-template-columns: 1fr;
  }
}
</style>
