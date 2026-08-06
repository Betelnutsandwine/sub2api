<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import * as echarts from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import AppIcon from '@/components/AppIcon.vue'
import ModelIcon from '@/components/ModelIcon.vue'
import { userConsoleApi } from '@/api'
import type { UserConsoleRange } from '@/api/userConsole'
import { useTheme } from '@/composables/useTheme'
import { useAuthStore } from '@/stores/auth'
import type { SubscriptionProgress, SubscriptionUsageWindowProgress, UserConsoleOverview } from '@/types'
import { dateTime, errorMessage } from '@/utils/format'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

type MetricTone = 'blue' | 'teal' | 'orange' | 'purple'
type MetricIcon = 'wallet' | 'usage' | 'currency'

const auth = useAuthStore()
const { isDark } = useTheme()
const overview = ref<UserConsoleOverview | null>(null)
const loading = ref(true)
const error = ref('')
const noticeDismissed = ref(false)
const activeRange = ref<UserConsoleRange>('24h')
const trendChartEl = ref<HTMLDivElement | null>(null)
let trendChart: ReturnType<typeof echarts.init> | null = null
let trendResizeObserver: ResizeObserver | null = null

const rangeOptions: Array<{ label: string; value: UserConsoleRange }> = [
  { label: '1小时', value: '1h' },
  { label: '24小时', value: '24h' },
  { label: '7天', value: '7d' },
  { label: '30天', value: '30d' }
]

const stats = computed(() => overview.value?.stats)
const periodStats = computed(() => overview.value?.period_stats)
const previousPeriodStats = computed(() => overview.value?.previous_period_stats)
const recentRecords = computed(() => overview.value?.recent_records || [])
const trend = computed(() => overview.value?.trend || [])
const announcements = computed(() => overview.value?.announcements?.items || [])
const warnings = computed(() => overview.value?.warnings || [])
const subscriptions = computed(() => overview.value?.subscription_summary?.items || [])
const apiKeyRanking = computed(() => overview.value?.api_key_ranking || [])
const topModels = computed(() => [...(overview.value?.models || [])]
  .sort((a, b) => Number(b.actual_cost || 0) - Number(a.actual_cost || 0))
  .slice(0, 5))

const rangeLabel = computed(() => rangeOptions.find((item) => item.value === activeRange.value)?.label || '24小时')

const metricCards = computed(() => {
  const currentStats = stats.value
  const currentPeriod = periodStats.value
  const previousPeriod = previousPeriodStats.value
  const balance = Number(overview.value?.user.balance || 0)
  const activeSubscriptions = Number(overview.value?.subscription_summary?.active_count || 0)

  return [
    {
      label: '当前余额',
      value: formatMoney(balance),
      icon: 'wallet' as MetricIcon,
      tone: 'blue' as MetricTone,
      detail: activeSubscriptions ? `${activeSubscriptions} 个有效订阅` : '余额账户'
    },
    {
      label: `${rangeLabel.value}请求`,
      value: formatInteger(currentPeriod?.total_requests),
      icon: 'usage' as MetricIcon,
      tone: 'blue' as MetricTone,
      detail: comparisonText(currentPeriod?.total_requests, previousPeriod?.total_requests)
    },
    {
      label: `${rangeLabel.value}消耗`,
      value: formatMoney(currentPeriod?.actual_cost),
      icon: 'currency' as MetricIcon,
      tone: 'teal' as MetricTone,
      detail: comparisonText(currentPeriod?.actual_cost, previousPeriod?.actual_cost)
    },
    {
      label: `${rangeLabel.value} Token`,
      value: formatInteger(currentPeriod?.total_tokens),
      icon: 'usage' as MetricIcon,
      tone: 'purple' as MetricTone,
      detail: `输入 ${formatCompact(currentPeriod?.input_tokens)} / 输出 ${formatCompact(currentPeriod?.output_tokens)}`
    }
  ]
})

const healthMetrics = computed(() => {
  const currentStats = stats.value
  const currentPeriod = periodStats.value
  const rpmLimit = Number(overview.value?.user.rpm_limit || 0)
  const rpm = Number(currentStats?.rpm || 0)
  return [
    {
      label: '请求成功率',
      value: currentPeriod?.quality_available && Number(currentPeriod.total_requests || 0) > 0 ? `${Number(currentPeriod.success_rate || 0).toFixed(1)}%` : '--',
      detail: currentPeriod?.quality_available ? `${formatInteger(currentPeriod.failed_requests)} 次失败` : '错误统计暂不可用',
      tone: successTone(currentPeriod?.success_rate, Boolean(currentPeriod?.quality_available && currentPeriod.total_requests > 0))
    },
    {
      label: 'P95 延迟',
      value: currentPeriod?.successful_requests ? formatLatency(currentPeriod.p95_duration_ms) : '--',
      detail: `平均 ${currentPeriod?.successful_requests ? formatLatency(currentPeriod.average_duration_ms) : '--'}`,
      tone: 'blue'
    },
    {
      label: '实时负载',
      value: `${formatCompact(rpm)} RPM`,
      detail: `${formatCompact(currentStats?.tpm)} TPM${rpmLimit > 0 ? ` · ${Math.round((rpm / rpmLimit) * 100)}% 限额` : ''}`,
      tone: rpmLimit > 0 && rpm / rpmLimit >= .8 ? 'orange' : 'teal'
    },
    {
      label: 'API Key',
      value: `${formatInteger(currentStats?.active_api_keys)} / ${formatInteger(currentStats?.total_api_keys)}`,
      detail: '活跃 / 全部',
      tone: 'purple'
    }
  ]
})

const recentRows = computed(() => recentRecords.value.slice(0, 5))

const modelCostTotal = computed(() => topModels.value.reduce((sum, item) => sum + Number(item.actual_cost || 0), 0))
const keyCostTotal = computed(() => apiKeyRanking.value.reduce((sum, item) => sum + Number(item.actual_cost || 0), 0))

const channelHealth = computed(() => {
  const monitors = overview.value?.monitors || []
  const normal = monitors.filter((item) => monitorHealthy(item.primary_status)).length
  const abnormal = Math.max(0, monitors.length - normal)
  const availability = monitors.length
    ? monitors.reduce((sum, item) => sum + Number(item.availability_7d || 0), 0) / monitors.length
    : 0
  const latencies = monitors.map((item) => Number(item.primary_latency_ms || 0)).filter((value) => value > 0)
  const latency = latencies.length ? latencies.reduce((sum, value) => sum + value, 0) / latencies.length : null
  return { total: monitors.length, normal, abnormal, availability, latency }
})

const trendChartLabels = computed(() => {
  const points = trend.value
  return points.map((item) => compactTrendLabel(item.date))
})
const trendChartOption = computed(() => {
  const dark = isDark.value
  const labelColor = dark ? '#9db0ca' : '#526b90'
  const gridColor = dark ? '#2b4059' : '#dce8f6'
  const tooltipBg = dark ? 'rgba(11, 23, 39, .96)' : 'rgba(255, 255, 255, .98)'
  const tooltipBorder = dark ? '#304763' : '#cfe0f8'
  const requestData = trend.value.map((item) => Number(item.requests || 0))
  const costData = trend.value.map((item) => Number(item.actual_cost || 0))

  return {
    color: ['#1469ff', '#13a6ad'],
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
          const formatted = name === '消耗（USD）' ? formatMoney(value) : formatInteger(value)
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
      data: ['请求量', '消耗（USD）']
    },
    grid: {
      top: 48,
      right: 58,
      bottom: 34,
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
        name: '',
        min: 0,
        max: requestAxisMax,
        minInterval: 1,
        splitNumber: 3,
        axisLabel: {
          color: '#0968ff',
          formatter: (value: number) => formatAxisNumber(value)
        },
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } }
      },
      {
        type: 'value',
        name: '',
        min: 0,
        max: costAxisMax,
        splitNumber: 3,
        axisLabel: {
          color: '#0aa897',
          formatter: (value: number) => formatAxisMoney(value)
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
        areaStyle: { color: 'rgba(20, 105, 255, .10)' },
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
      }
    ]
  }
})

const noticeMessage = computed(() => {
  if (warnings.value.length) {
    return warnings.value.join(' / ')
  }
  const first = announcements.value[0]
  if (!first) {
    return ''
  }
  return first.content ? `${first.title}：${first.content}` : first.title
})

async function load(range: UserConsoleRange = activeRange.value) {
  loading.value = true
  error.value = ''
  try {
    const data = await userConsoleApi.getOverview(range)
    overview.value = data
    activeRange.value = normalizeRange(data.range || range)
    auth.setAuth(data.user)
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

async function selectRange(range: UserConsoleRange) {
  if (activeRange.value === range && overview.value) {
    return
  }
  activeRange.value = range
  await load(range)
}

function normalizeRange(value: string): UserConsoleRange {
  return value === '1h' || value === '7d' || value === '30d' ? value : '24h'
}

function formatInteger(value?: number | null): string {
  return Number(value || 0).toLocaleString('zh-CN')
}

function formatMoney(value?: number | null): string {
  return `$${Number(value || 0).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  })}`
}

function formatCompact(value?: number | null): string {
  const number = Number(value || 0)
  return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(number)
}

function comparisonText(current?: number | null, previous?: number | null): string {
  const currentValue = Number(current || 0)
  const previousValue = Number(previous || 0)
  if (previousValue === 0) {
    return currentValue > 0 ? '较上期新增' : '与上期持平'
  }
  const delta = ((currentValue - previousValue) / previousValue) * 100
  if (Math.abs(delta) < .05) {
    return '与上期持平'
  }
  return `较上期 ${delta > 0 ? '↑' : '↓'} ${Math.abs(delta).toFixed(1)}%`
}

function formatLatency(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) {
    return '--'
  }
  const seconds = value / 1000
  const digits = seconds >= 10 ? 1 : 2
  return `${seconds.toFixed(digits).replace(/\.?0+$/, '')}s`
}

function successTone(rate?: number | null, available?: boolean): MetricTone {
  if (!available) return 'orange'
  if (Number(rate || 0) >= 99) return 'teal'
  if (Number(rate || 0) >= 95) return 'blue'
  return 'orange'
}

function share(value: number, total: number): number {
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, (Number(value || 0) / total) * 100))
}

function monitorHealthy(status?: string): boolean {
  return ['operational', 'healthy', 'ok', 'available', 'normal', 'success', 'up'].includes(String(status || '').toLowerCase())
}

function subscriptionWindows(subscription: SubscriptionProgress): Array<{ label: string; value: SubscriptionUsageWindowProgress }> {
  return [
    { label: '日', value: subscription.daily },
    { label: '周', value: subscription.weekly },
    { label: '月', value: subscription.monthly }
  ].filter((item): item is { label: string; value: SubscriptionUsageWindowProgress } => Boolean(item.value))
}

function subscriptionWarning(subscription: SubscriptionProgress): boolean {
  return subscriptionWindows(subscription).some((item) => Number(item.value.percentage || 0) >= 80)
}

function axisLabels(maxValue: number, money: boolean): string[] {
  return [maxValue, maxValue * 0.66, maxValue * 0.33, 0].map((value) => (money ? formatAxisMoney(value) : formatAxisNumber(value)))
}

function formatAxisNumber(value: number): string {
  if (value >= 1000000) {
    return `${(value / 1000000).toFixed(1)}M`
  }
  if (value >= 1000) {
    return `${Math.round(value / 1000)}K`
  }
  return String(Math.round(value))
}

function formatAxisMoney(value: number): string {
  if (value >= 1000) {
    return `$${(value / 1000).toFixed(1)}K`
  }
  return `$${value >= 10 ? Math.round(value) : value.toFixed(2)}`
}

function requestAxisMax(extent: { max: number }): number {
  return Math.max(1, Math.ceil(extent.max * 1.2))
}

function costAxisMax(extent: { max: number }): number {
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

function compactTrendLabel(value?: string): string {
  if (!value) {
    return ''
  }
  if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}/.test(value)) {
    return `${value.slice(5, 10)} ${value.slice(11, 16)}`
  }
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return value.slice(5, 10)
  }
  return value
}

function renderTrendChart() {
  void nextTick(() => {
    const el = trendChartEl.value
    if (!el || !trend.value.length) {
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

watch(trendChartOption, () => renderTrendChart(), { flush: 'post' })
watch(
  () => trend.value.length,
  (length) => {
    if (!length) {
      disposeTrendChart()
    }
  },
  { flush: 'post' }
)

onMounted(() => {
  void load()
  renderTrendChart()
})

onBeforeUnmount(() => disposeTrendChart())
</script>

<template>
  <UserShell>
    <template #topbar-actions>
      <div class="topbarControls">
        <div class="rangeTabs" aria-label="仪表盘统计时间范围">
          <button
            v-for="option in rangeOptions"
            :key="option.value"
            :class="{ active: activeRange === option.value }"
            :disabled="loading"
            @click="selectRange(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
        <button class="iconRefresh" title="刷新" aria-label="刷新" :disabled="loading" @click="load()">
          <AppIcon name="refresh" />
        </button>
      </div>
    </template>
    <div class="dashboardPage">
      <Panel v-if="loading && !overview">
        <StateBlock type="loading" title="正在获取仪表盘数据" />
      </Panel>
      <Panel v-else-if="error">
        <StateBlock type="error" :message="error" @retry="load()" />
      </Panel>

      <template v-else-if="overview && stats">
        <div v-if="noticeMessage && !noticeDismissed" class="noticeBar">
          <AppIcon name="alert" />
          <span>{{ noticeMessage }}</span>
          <button title="关闭" aria-label="关闭提醒" @click="noticeDismissed = true">
            <AppIcon name="close" />
          </button>
        </div>

        <section class="metricGrid" aria-label="核心统计">
          <article v-for="card in metricCards" :key="card.label" class="metricCard" :class="card.tone">
            <div class="metricHead">
              <span class="metricIcon">
                <AppIcon :name="card.icon" />
              </span>
              <span>{{ card.label }}</span>
            </div>
            <strong>{{ card.value }}</strong>
            <small>{{ card.detail }}</small>
          </article>
        </section>

        <section class="healthStrip" aria-label="运行健康指标">
          <article v-for="item in healthMetrics" :key="item.label" class="metricCard healthItem" :class="item.tone">
            <div class="metricHead">{{ item.label }}</div>
            <strong>{{ item.value }}</strong>
            <small>{{ item.detail }}</small>
          </article>
        </section>

        <Panel class="trendPanel">
          <template #title>调用趋势</template>

          <div v-if="trend.length" class="chartBox">
            <div ref="trendChartEl" class="echartsTrend" role="img" aria-label="调用趋势" />
          </div>
          <StateBlock v-else title="暂无趋势数据" message="当前时间范围内还没有调用记录。" />
        </Panel>

        <section class="analysisGrid">
          <Panel title="模型消耗 TOP 5" class="analysisPanel">
            <div v-if="topModels.length" class="rankingList">
              <article v-for="(model, index) in topModels" :key="model.model" class="rankingRow">
                <div class="rankingIdentity">
                  <span class="rankingIndex">{{ index + 1 }}</span>
                  <ModelIcon :model="model.model" />
                  <div><strong>{{ model.model }}</strong><small>{{ formatInteger(model.requests) }} 次 · {{ formatCompact(model.total_tokens) }} Token</small></div>
                </div>
                <div class="rankingValue"><strong>{{ formatMoney(model.actual_cost) }}</strong><small>{{ share(model.actual_cost, modelCostTotal).toFixed(1) }}%</small></div>
                <div class="shareTrack"><span :style="{ width: `${share(model.actual_cost, modelCostTotal)}%` }" /></div>
              </article>
            </div>
            <StateBlock v-else title="暂无模型消耗" message="选定时间范围内还没有模型调用。" />
          </Panel>

          <Panel title="API Key 消耗 TOP 5" class="analysisPanel">
            <div v-if="apiKeyRanking.length" class="rankingList">
              <article v-for="(item, index) in apiKeyRanking" :key="item.api_key_id" class="rankingRow">
                <div class="rankingIdentity">
                  <span class="rankingIndex">{{ index + 1 }}</span>
                  <AppIcon name="key" :size="20" />
                  <div><strong>{{ item.api_key_name || `Key #${item.api_key_id}` }}</strong><small>{{ formatInteger(item.requests) }} 次 · {{ formatCompact(item.total_tokens) }} Token</small></div>
                </div>
                <div class="rankingValue"><strong>{{ formatMoney(item.actual_cost) }}</strong><small>{{ item.quality_available ? `${formatInteger(item.failed_requests)} 次失败` : '失败数 --' }}</small></div>
                <div class="shareTrack teal"><span :style="{ width: `${share(item.actual_cost, keyCostTotal)}%` }" /></div>
              </article>
            </div>
            <StateBlock v-else title="暂无密钥消耗" message="选定时间范围内还没有 API Key 用量。" />
          </Panel>

          <Panel title="订阅额度" class="analysisPanel">
            <div v-if="subscriptions.length" class="subscriptionList">
              <article v-for="subscription in subscriptions" :key="subscription.id" class="subscriptionCard" :class="{ warning: subscriptionWarning(subscription) }">
                <header><div><strong>{{ subscription.group_name }}</strong><small>{{ subscription.expires_in_days }} 天后到期</small></div><span v-if="subscriptionWarning(subscription)">额度预警</span></header>
                <div v-for="window in subscriptionWindows(subscription)" :key="window.label" class="quotaRow">
                  <div><span>{{ window.label }}额度</span><small>{{ formatMoney(window.value.used_usd) }} / {{ formatMoney(window.value.limit_usd) }}</small></div>
                  <div class="quotaTrack"><span :class="{ warning: window.value.percentage >= 80 }" :style="{ width: `${Math.min(100, window.value.percentage)}%` }" /></div>
                </div>
              </article>
            </div>
            <StateBlock v-else title="暂无有效订阅" message="当前调用将按余额账户规则计费。" />
          </Panel>

          <Panel title="渠道健康" class="analysisPanel channelPanel">
            <div v-if="channelHealth.total" class="channelSummary">
              <div class="healthDonut" :style="{ '--health-rate': `${channelHealth.availability * 3.6}deg` }"><strong>{{ channelHealth.availability.toFixed(1) }}%</strong><small>7 天可用率</small></div>
              <dl>
                <div><dt>正常渠道</dt><dd class="okText">{{ channelHealth.normal }}</dd></div>
                <div><dt>异常渠道</dt><dd :class="channelHealth.abnormal ? 'warnText' : ''">{{ channelHealth.abnormal }}</dd></div>
                <div><dt>平均延迟</dt><dd>{{ formatLatency(channelHealth.latency) }}</dd></div>
              </dl>
            </div>
            <StateBlock v-else title="暂无渠道监控" message="渠道监控未启用或暂未配置。" />
          </Panel>
        </section>

        <Panel title="最近调用记录" class="recentPanel">
          <div v-if="recentRows.length" class="recentTableWrap">
            <table class="recentTable">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>API Key</th>
                  <th>模型</th>
                  <th>状态</th>
                  <th>消耗</th>
                  <th>延迟</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in recentRows" :key="`${row.kind}-${row.id}`">
                  <td>{{ dateTime(row.created_at) }}</td>
                  <td>{{ row.api_key_name || '-' }}</td>
                  <td>
                    <span class="tableModel">
                      <ModelIcon :model="row.model || 'unknown'" />
                      {{ row.model || 'unknown' }}
                    </span>
                  </td>
                  <td>
                    <span class="statusBadge" :class="row.status === 'success' ? 'ok' : 'bad'">
                      {{ row.status === 'success' ? '成功' : '失败' }}
                    </span>
                  </td>
                  <td>{{ formatMoney(row.cost) }}</td>
                  <td>{{ formatLatency(row.duration_ms) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <StateBlock v-else title="暂无调用记录" message="最近调用会在这里展示。" />
        </Panel>

      </template>
    </div>
  </UserShell>
</template>

<style scoped>
.dashboardPage {
  display: grid;
  gap: 16px;
}

.iconRefresh {
  width: 40px;
  height: 40px;
  border: 1px solid #d4e2f5;
  border-radius: 8px;
  color: #173866;
  background: rgba(255, 255, 255, .92);
  display: inline-grid;
  place-items: center;
}

.iconRefresh:disabled {
  opacity: .55;
}

.topbarControls {
  display: flex;
  align-items: center;
  gap: 10px;
}

.metricGrid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.metricCard {
  min-height: 132px;
  border: 1px solid #d7e7f8;
  border-radius: 8px;
  background: rgba(255, 255, 255, .92);
  box-shadow: 0 8px 22px rgba(24, 82, 143, .055);
  padding: 18px 20px 16px;
  position: relative;
  overflow: hidden;
}

.metricHead {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #213b64;
  font-weight: 700;
}

.metricIcon {
  width: 24px;
  height: 24px;
  display: inline-grid;
  place-items: center;
  color: #4267a5;
}

.metricCard strong {
  display: block;
  margin-top: 10px;
  color: #0968ff;
  font-size: 30px;
  line-height: 1.05;
  letter-spacing: 0;
  white-space: nowrap;
}

.metricCard.teal strong {
  color: #0aa897;
}

.metricCard.purple strong {
  color: #7255d9;
}

.metricCard > small {
  display: block;
  margin-top: 9px;
  color: #6a7f9d;
  font-size: 12px;
}

.healthStrip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.healthItem.teal > strong { color: #0a9c8b; }
.healthItem.orange > strong { color: #e36a0a; }
.healthItem.purple > strong { color: #7255d9; }

.trendPanel,
.recentPanel {
  min-height: 100%;
}

.analysisGrid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.analysisPanel {
  min-height: 330px;
}

.rankingList,
.subscriptionList {
  display: grid;
  gap: 11px;
}

.rankingRow {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 7px 16px;
}

.rankingIdentity {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 9px;
}

.rankingIdentity > div {
  min-width: 0;
}

.rankingIdentity strong,
.rankingIdentity small,
.rankingValue strong,
.rankingValue small {
  display: block;
}

.rankingIdentity strong {
  overflow: hidden;
  color: #24446f;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rankingIdentity small,
.rankingValue small {
  margin-top: 3px;
  color: #7488a3;
  font-size: 11px;
}

.rankingIndex {
  width: 22px;
  height: 22px;
  flex: 0 0 auto;
  border-radius: 50%;
  color: #4f6e98;
  background: #edf4fd;
  display: grid;
  place-items: center;
  font-size: 11px;
  font-weight: 700;
}

.rankingValue {
  text-align: right;
}

.rankingValue strong {
  color: #1469ff;
}

.shareTrack,
.quotaTrack {
  height: 5px;
  border-radius: 99px;
  background: #edf2f8;
  overflow: hidden;
}

.shareTrack {
  grid-column: 1 / -1;
  margin-left: 31px;
}

.shareTrack span,
.quotaTrack span {
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, #1469ff, #65a2ff);
  display: block;
}

.shareTrack.teal span,
.quotaTrack span {
  background: linear-gradient(90deg, #0aa897, #65d1c1);
}

.subscriptionCard {
  border: 1px solid #dce8f6;
  border-radius: 8px;
  padding: 13px 14px;
}

.subscriptionCard.warning {
  border-color: #f1c896;
  background: #fffaf4;
}

.subscriptionCard header,
.quotaRow > div:first-child {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.subscriptionCard header > div strong,
.subscriptionCard header > div small {
  display: block;
}

.subscriptionCard header > div strong { color: #23436d; }
.subscriptionCard header > div small { margin-top: 3px; color: #7488a3; font-size: 11px; }
.subscriptionCard header > span { color: #c65c09; font-size: 11px; font-weight: 700; }

.quotaRow {
  margin-top: 12px;
}

.quotaRow span,
.quotaRow small {
  color: #58708f;
  font-size: 11px;
}

.quotaTrack {
  margin-top: 6px;
}

.quotaTrack span.warning {
  background: linear-gradient(90deg, #f08a24, #f6b55f);
}

.channelSummary {
  min-height: 240px;
  display: grid;
  grid-template-columns: minmax(150px, .8fr) minmax(180px, 1.2fr);
  align-items: center;
  gap: 28px;
}

.healthDonut {
  width: 150px;
  height: 150px;
  margin: auto;
  border-radius: 50%;
  background: conic-gradient(#12aa8f var(--health-rate), #e8eff7 0);
  position: relative;
  display: grid;
  place-content: center;
  text-align: center;
}

.healthDonut::before {
  content: '';
  position: absolute;
  inset: 13px;
  border-radius: 50%;
  background: white;
}

.healthDonut strong,
.healthDonut small {
  position: relative;
  z-index: 1;
}

.healthDonut strong { color: #0b967f; font-size: 25px; }
.healthDonut small { margin-top: 4px; color: #71859f; font-size: 11px; }

.channelSummary dl {
  margin: 0;
  display: grid;
  gap: 13px;
}

.channelSummary dl div {
  min-height: 42px;
  border-bottom: 1px solid #e5edf7;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.channelSummary dt { color: #657c9c; }
.channelSummary dd { margin: 0; color: #24446f; font-size: 18px; font-weight: 700; }
.channelSummary dd.okText { color: #0a9c8b; }
.channelSummary dd.warnText { color: #df6810; }

.rangeTabs {
  height: 34px;
  display: inline-flex;
  border: 1px solid #cfe0f8;
  border-radius: 6px;
  overflow: hidden;
  background: #f7fbff;
}

.rangeTabs button {
  min-width: 62px;
  border: 0;
  border-left: 1px solid #d9e7f7;
  color: #38567f;
  background: transparent;
}

.rangeTabs button:first-child {
  border-left: 0;
}

.rangeTabs button.active {
  color: #0968ff;
  background: #edf5ff;
  box-shadow: inset 0 0 0 1px #9fc4fb;
}

.chartBox {
  height: 286px;
  padding-top: 4px;
}

.echartsTrend {
  width: 100%;
  height: 100%;
  min-height: 276px;
}

.tableModel {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.statusBadge {
  min-width: 48px;
  min-height: 26px;
  border-radius: 6px;
  display: inline-grid;
  place-items: center;
  padding: 0 10px;
  font-size: 13px;
  font-weight: 700;
  white-space: nowrap;
}

.statusBadge.ok {
  color: #098a77;
  background: #e8faf5;
}

.statusBadge.warn {
  color: #e36a0a;
  background: #fff3e8;
}

.statusBadge.bad {
  color: #536476;
  background: #eef2f7;
}

.statusBadge.neutral {
  color: #536476;
  background: #eef2f7;
}

.recentTableWrap {
  overflow-x: auto;
  border: 1px solid #dce8f6;
  border-radius: 8px;
}

.recentTable {
  width: 100%;
  min-width: 720px;
  border-collapse: collapse;
}

.recentTable th,
.recentTable td {
  height: 44px;
  padding: 0 14px;
  border-top: 1px solid #e3edf8;
  color: #27446f;
  text-align: left;
  white-space: nowrap;
}

.recentTable th {
  height: 40px;
  border-top: 0;
  color: #557094;
  font-weight: 700;
  background: #f7fbff;
}

.tableModel {
  max-width: 220px;
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.noticeBar {
  min-height: 50px;
  border: 1px solid #a9c8fb;
  border-radius: 8px;
  background: rgba(255, 255, 255, .9);
  color: #2a4770;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 14px;
  padding: 0 18px;
}

.noticeBar > svg {
  color: #0968ff;
}

.noticeBar span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.noticeBar button {
  width: 34px;
  height: 34px;
  border: 0;
  border-radius: 8px;
  color: #526b90;
  background: transparent;
  display: inline-grid;
  place-items: center;
}

.noticeBar button:hover {
  background: #edf6ff;
}

.noticeBar button:focus-visible {
  outline: 3px solid rgba(9, 104, 255, .24);
  outline-offset: 2px;
}

:global(:root[data-theme="dark"] .noticeBar) {
  color: #c7d8ec;
  background: rgba(15, 28, 46, .94);
  border-color: #304763;
}

:global(:root[data-theme="dark"] .noticeBar > svg) {
  color: #80b5ff;
}

:global(:root[data-theme="dark"] .noticeBar button) {
  color: #9db0ca;
}

:global(:root[data-theme="dark"] .noticeBar button:hover),
:global(:root[data-theme="dark"] .noticeBar button:focus-visible) {
  color: #dce8f8;
  background: #172b45;
}

@media (max-width: 1320px) {
  .metricGrid,
  .healthStrip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 980px) {
  .analysisGrid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .topbarControls {
    align-items: flex-end;
    flex-direction: column-reverse;
  }

  .rangeTabs button {
    min-width: 48px;
    padding: 0 7px;
  }

  .metricGrid,
  .healthStrip,
  .analysisGrid {
    grid-template-columns: 1fr;
  }

  .metricCard strong {
    font-size: 34px;
  }

  .analysisPanel {
    min-height: 280px;
  }

  .channelSummary {
    grid-template-columns: 1fr;
  }

  .chartBox {
    height: 280px;
  }

}
</style>
