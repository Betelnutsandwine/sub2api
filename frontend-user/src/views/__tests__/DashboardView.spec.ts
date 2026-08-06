import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import dashboardViewSource from '../DashboardView.vue?raw'

const globalStyles = readFileSync(new URL('../../styles.css', import.meta.url), 'utf8')

describe('DashboardView theme styles', () => {
  it('keeps the recent calls table on the dark theme palette', () => {
    expect(globalStyles).toContain(':root[data-theme="dark"] .recentTable th,')
    expect(globalStyles).toContain(':root[data-theme="dark"] .recentTable td,')
    expect(globalStyles).toContain(':root[data-theme="dark"] .recentTable tbody tr:hover,')
    expect(globalStyles).toContain(':root[data-theme="dark"] .recentTableWrap { border-color: #304763; }')
    expect(globalStyles).toContain(':root[data-theme="dark"] .statusBadge.ok { color: #69e2cf; background: #123d3a; }')
  })

  it('keeps the announcement bar on the dark theme palette', () => {
    expect(dashboardViewSource).toContain(':global(:root[data-theme="dark"] .noticeBar)')
    expect(dashboardViewSource).toContain(':global(:root[data-theme="dark"] .noticeBar > svg)')
    expect(dashboardViewSource).toContain(':global(:root[data-theme="dark"] .noticeBar button:hover)')
  })
})
