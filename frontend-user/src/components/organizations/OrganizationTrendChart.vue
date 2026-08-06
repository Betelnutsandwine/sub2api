<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import * as echarts from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { useTheme } from '@/composables/useTheme'
import type { OrganizationTrendPoint } from '@/types'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])
const props = withDefaults(defineProps<{ points: OrganizationTrendPoint[]; showFailures?: boolean }>(), { showFailures: true })
const chartEl = ref<HTMLDivElement | null>(null)
const { isDark } = useTheme()
let chart: ReturnType<typeof echarts.init> | null = null
let observer: ResizeObserver | null = null
const option = computed(() => {
  const dark = isDark.value
  const series: Record<string, unknown>[] = [
    { name: '成功请求', type: 'line', smooth: true, showSymbol: false, data: props.points.map(item => item.successful_requests), areaStyle: { opacity: .08 } },
    { name: '消费', type: 'line', smooth: true, showSymbol: false, yAxisIndex: 1, data: props.points.map(item => Number(item.actual_cost_usd || 0).toFixed(4)) }
  ]
  if (props.showFailures) series.splice(1, 0, { name: '失败请求', type: 'line', smooth: true, showSymbol: false, data: props.points.map(item => item.failed_requests), lineStyle: { type: 'dashed' } })
  return {
    color: ['#1469ff', '#df4d57', '#13a6ad'],
    tooltip: { trigger: 'axis', appendToBody: true, backgroundColor: dark ? '#0d1c30' : '#fff', borderColor: dark ? '#355174' : '#cfe0f8', textStyle: { color: dark ? '#dce8f8' : '#173866' } },
    legend: { top: 0, textStyle: { color: dark ? '#9db0ca' : '#526b90' } },
    grid: { left: 12, right: 16, top: 42, bottom: 8, containLabel: true },
    xAxis: { type: 'category', boundaryGap: false, data: props.points.map(item => new Date(item.bucket).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })), axisLabel: { color: dark ? '#9db0ca' : '#7186a6', hideOverlap: true }, axisLine: { lineStyle: { color: dark ? '#304763' : '#dce8f6' } } },
    yAxis: [
      { type: 'value', minInterval: 1, axisLabel: { color: dark ? '#9db0ca' : '#7186a6' }, splitLine: { lineStyle: { color: dark ? '#263d57' : '#edf3fa' } } },
      { type: 'value', axisLabel: { color: dark ? '#9db0ca' : '#7186a6', formatter: '${value}' }, splitLine: { show: false } }
    ],
    series
  }
})
async function render(){await nextTick();if(!chartEl.value)return;if(!chart){chart=echarts.init(chartEl.value);observer=new ResizeObserver(()=>chart?.resize());observer.observe(chartEl.value)}chart.setOption(option.value,true)}
onMounted(render)
watch(option,render,{deep:true})
onBeforeUnmount(()=>{observer?.disconnect();chart?.dispose();chart=null})
</script>

<template><div ref="chartEl" class="organizationTrendChart" role="img" aria-label="企业请求与消费趋势" /></template>
<style scoped>.organizationTrendChart{width:100%;min-height:300px;}@media(max-width:640px){.organizationTrendChart{min-height:260px;}}</style>
