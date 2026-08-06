import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

import usageViewSource from '../UsageView.vue?raw'

const globalStyles = readFileSync(resolve(process.cwd(), 'src/styles.css'), 'utf8')

describe('UsageView styles', () => {
  it('深色筛选下拉框使用深色背景和清晰文字', () => {
    expect(usageViewSource).not.toContain(':global(:root[data-theme="dark"]) .fieldGroup select')
    expect(usageViewSource).toContain(':global(:root[data-theme="dark"] .fieldGroup select)')
    expect(usageViewSource).toContain('background-color: #0d1c30;')
    expect(usageViewSource).toContain('color: #e7effa;')
    expect(usageViewSource).toContain(':global(:root[data-theme="dark"] .fieldGroup select option)')
  })

  it('深色统计卡片覆盖浅色模式的标题和数值颜色', () => {
    expect(globalStyles).toContain(':root[data-theme="dark"] .usageStatCard strong,')
    expect(globalStyles).toContain(':root[data-theme="dark"] .usageStatCard span,')
    expect(globalStyles).toContain(':root[data-theme="dark"] .usageStatCard small,')
  })
})
