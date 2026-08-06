import { describe, expect, it } from 'vitest'
import workspaceSwitcherSource from '../WorkspaceSwitcher.vue?raw'

describe('WorkspaceSwitcher theme styles', () => {
  it('keeps dark-theme selectors attached to workspace elements', () => {
    expect(workspaceSwitcherSource).not.toContain(':global(:root[data-theme="dark"])')
    expect(workspaceSwitcherSource).toContain(':global(:root[data-theme="dark"] .workspaceTrigger)')
    expect(workspaceSwitcherSource).toContain(':global(:root[data-theme="dark"] .workspacePopover)')
    expect(workspaceSwitcherSource).toContain(':global(:root[data-theme="dark"] .workspaceOption.active)')
  })
})
