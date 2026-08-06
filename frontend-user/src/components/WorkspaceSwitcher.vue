<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { Organization } from '@/types'
import AppIcon from './AppIcon.vue'

const props = defineProps<{
  organizations: Organization[]
  activeOrganizationId: number | null
  collapsed: boolean
  pendingInvitationCount: number
  total?: number
  hasMore?: boolean
  loading?: boolean
}>()

const emit = defineEmits<{
  select: [id: number | null]
  manage: []
  search: [value: string]
  loadMore: []
}>()

const route = useRoute()
const triggerRef = ref<HTMLButtonElement | null>(null)
const popoverRef = ref<HTMLElement | null>(null)
const searchInputRef = ref<HTMLInputElement | null>(null)
const open = ref(false)
const query = ref('')
const compact = ref(false)
const popoverStyle = ref<Record<string, string>>({})
const popoverId = 'workspace-switcher-popover'
let searchTimer: ReturnType<typeof setTimeout> | undefined

const activeOrganization = computed(() => (
  props.organizations.find((organization) => organization.id === props.activeOrganizationId) || null
))
const activeName = computed(() => activeOrganization.value?.name || '个人空间')
const showSearch = computed(() => Number(props.total || props.organizations.length) > 8)
const filteredOrganizations = computed(() => props.organizations)

function handleSearchInput() {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => emit('search', query.value.trim()), 250)
}

function handleListScroll(event: Event) {
  const element = event.currentTarget as HTMLElement
  if (props.hasMore && !props.loading && element.scrollTop + element.clientHeight >= element.scrollHeight - 24) emit('loadMore')
}

function syncCompactMode() {
  compact.value = props.collapsed && window.innerWidth > 860
}

function updatePosition() {
  if (!open.value || !triggerRef.value) return
  const rect = triggerRef.value.getBoundingClientRect()
  const gutter = 12
  const gap = 8
  const width = Math.min(280, window.innerWidth - gutter * 2)
  let left = compact.value ? rect.right + gap : rect.left
  left = Math.max(gutter, Math.min(left, window.innerWidth - width - gutter))

  const style: Record<string, string> = {
    left: `${Math.round(left)}px`,
    width: `${Math.round(width)}px`
  }

  if (compact.value) {
    const top = Math.max(gutter, Math.min(rect.top, window.innerHeight - gutter - 160))
    style.top = `${Math.round(top)}px`
    style.maxHeight = `${Math.max(140, window.innerHeight - top - gutter)}px`
  } else {
    const availableBelow = window.innerHeight - rect.bottom - gap - gutter
    const availableAbove = rect.top - gap - gutter
    if (availableBelow < 240 && availableAbove > availableBelow) {
      style.bottom = `${Math.round(window.innerHeight - rect.top + gap)}px`
      style.maxHeight = `${Math.max(140, Math.min(420, availableAbove))}px`
    } else {
      style.top = `${Math.round(rect.bottom + gap)}px`
      style.maxHeight = `${Math.max(140, Math.min(420, availableBelow))}px`
    }
  }

  popoverStyle.value = style
}

function optionButtons() {
  return Array.from(popoverRef.value?.querySelectorAll<HTMLButtonElement>('[data-menu-action]') || [])
    .filter((button) => !button.disabled)
}

async function focusInitialControl() {
  await nextTick()
  updatePosition()
  if (showSearch.value) {
    searchInputRef.value?.focus()
    return
  }
  const activeValue = props.activeOrganizationId === null ? 'personal' : String(props.activeOrganizationId)
  const activeButton = popoverRef.value?.querySelector<HTMLButtonElement>(`[data-workspace-id="${activeValue}"]`)
  ;(activeButton || optionButtons()[0])?.focus()
}

function openMenu() {
  if (open.value) return
  query.value = ''
  emit('search', '')
  open.value = true
  void focusInitialControl()
}

function closeMenu(restoreFocus = false) {
  if (!open.value) return
  open.value = false
  query.value = ''
  if (restoreFocus) void nextTick(() => triggerRef.value?.focus())
}

function toggleMenu() {
  if (open.value) closeMenu()
  else openMenu()
}

function selectWorkspace(id: number | null) {
  closeMenu()
  emit('select', id)
}

function manageOrganizations() {
  closeMenu()
  emit('manage')
}

function handleDocumentPointerDown(event: PointerEvent) {
  if (!open.value) return
  const target = event.target as Node
  if (triggerRef.value?.contains(target) || popoverRef.value?.contains(target)) return
  closeMenu()
}

function handleDocumentKeydown(event: KeyboardEvent) {
  if (open.value && event.key === 'Escape') {
    event.preventDefault()
    closeMenu(true)
  }
}

function handleTriggerKeydown(event: KeyboardEvent) {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    openMenu()
  }
}

function handlePopoverKeydown(event: KeyboardEvent) {
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  const target = event.target as HTMLElement
  const buttons = optionButtons()
  if (!buttons.length) return

  if (target === searchInputRef.value) {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
    event.preventDefault()
    ;(event.key === 'ArrowDown' ? buttons[0] : buttons[buttons.length - 1])?.focus()
    return
  }

  const currentIndex = buttons.indexOf(target as HTMLButtonElement)
  if (currentIndex < 0) return
  event.preventDefault()
  if (event.key === 'Home') buttons[0]?.focus()
  else if (event.key === 'End') buttons[buttons.length - 1]?.focus()
  else if (event.key === 'ArrowDown') buttons[(currentIndex + 1) % buttons.length]?.focus()
  else buttons[(currentIndex - 1 + buttons.length) % buttons.length]?.focus()
}

function handleViewportChange() {
  syncCompactMode()
  updatePosition()
}

onMounted(() => {
  syncCompactMode()
  document.addEventListener('pointerdown', handleDocumentPointerDown)
  document.addEventListener('keydown', handleDocumentKeydown)
  window.addEventListener('resize', handleViewportChange)
  window.addEventListener('scroll', updatePosition, true)
})

onBeforeUnmount(() => {
  clearTimeout(searchTimer)
  document.removeEventListener('pointerdown', handleDocumentPointerDown)
  document.removeEventListener('keydown', handleDocumentKeydown)
  window.removeEventListener('resize', handleViewportChange)
  window.removeEventListener('scroll', updatePosition, true)
})

watch(() => props.collapsed, () => {
  syncCompactMode()
  if (open.value) void nextTick(updatePosition)
})
watch(() => route.fullPath, () => closeMenu())
</script>

<template>
  <div class="workspaceSwitcher" :class="{ compact }">
    <button
      ref="triggerRef"
      class="workspaceTrigger"
      type="button"
      :title="compact ? `当前工作空间：${activeName}` : undefined"
      :aria-label="`切换工作空间，当前为${activeName}`"
      aria-haspopup="dialog"
      :aria-expanded="open"
      :aria-controls="open ? popoverId : undefined"
      @click="toggleMenu"
      @keydown="handleTriggerKeydown"
    >
      <span class="workspaceTriggerIcon" aria-hidden="true">
        <AppIcon :name="activeOrganization ? 'building' : 'user'" :size="18" />
        <span v-if="pendingInvitationCount" class="workspaceInvitationBadge">{{ pendingInvitationCount > 99 ? '99+' : pendingInvitationCount }}</span>
      </span>
      <span class="workspaceTriggerText">{{ activeName }}</span>
      <AppIcon class="workspaceChevron" name="chevronDown" :size="17" />
    </button>

    <Teleport to="body">
      <section
        v-if="open"
        :id="popoverId"
        ref="popoverRef"
        class="workspacePopover"
        :style="popoverStyle"
        role="dialog"
        aria-label="切换工作空间"
        @keydown="handlePopoverKeydown"
      >
        <header class="workspacePopoverHead">
          <strong>切换工作空间</strong>
          <span>{{ total ?? organizations.length }} 个企业空间</span>
        </header>

        <label v-if="showSearch" class="workspaceSearch">
          <AppIcon name="search" :size="17" />
          <span class="visuallyHidden">搜索企业空间</span>
          <input ref="searchInputRef" v-model="query" type="search" placeholder="搜索企业空间" autocomplete="off" @input="handleSearchInput" />
        </label>

        <div class="workspaceMenuBody">
          <button
            class="workspaceOption"
            :class="{ active: activeOrganizationId === null }"
            type="button"
            data-menu-action
            data-workspace-id="personal"
            :aria-current="activeOrganizationId === null ? 'true' : undefined"
            @click="selectWorkspace(null)"
          >
            <span class="workspaceOptionIcon personal"><AppIcon name="user" :size="17" /></span>
            <span class="workspaceOptionName">个人空间</span>
            <AppIcon v-if="activeOrganizationId === null" class="workspaceCheck" name="check" :size="17" />
          </button>

          <div class="workspaceGroupLabel">
            <span>企业空间</span>
            <span>{{ filteredOrganizations.length }}</span>
          </div>

          <div class="workspaceOrganizationList" @scroll="handleListScroll">
            <button
              v-for="organization in filteredOrganizations"
              :key="organization.id"
              class="workspaceOption"
              :class="{ active: organization.id === activeOrganizationId }"
              type="button"
              data-menu-action
              :data-workspace-id="organization.id"
              :aria-current="organization.id === activeOrganizationId ? 'true' : undefined"
              @click="selectWorkspace(organization.id)"
            >
              <span class="workspaceOptionIcon"><AppIcon name="building" :size="17" /></span>
              <span class="workspaceOptionName" :title="organization.name">{{ organization.name }}</span>
              <AppIcon v-if="organization.id === activeOrganizationId" class="workspaceCheck" name="check" :size="17" />
            </button>
            <p v-if="!filteredOrganizations.length" class="workspaceEmpty">
              {{ organizations.length ? '未找到匹配的企业空间' : '暂无企业空间' }}
            </p>
            <p v-if="loading" class="workspaceEmpty">正在加载…</p>
          </div>
        </div>

        <footer class="workspacePopoverFoot">
          <button class="workspaceManage" type="button" data-menu-action @click="manageOrganizations">
            <AppIcon name="building" :size="18" />
            <span>管理企业空间</span>
            <span v-if="pendingInvitationCount" class="workspaceManageBadge">{{ pendingInvitationCount }} 个待处理</span>
            <AppIcon name="chevronRight" :size="17" />
          </button>
        </footer>
      </section>
    </Teleport>
  </div>
</template>

<style scoped>
.workspaceSwitcher {
  position: relative;
  z-index: 2;
  flex: none;
  padding-bottom: 14px;
}

.workspaceTrigger {
  width: 100%;
  height: 48px;
  padding: 0 12px;
  border: 1px solid #cbdff7;
  border-radius: 10px;
  display: flex;
  align-items: center;
  gap: 10px;
  color: #294670;
  background: rgba(255, 255, 255, .88);
  box-shadow: 0 5px 14px rgba(24, 82, 143, .06);
  text-align: left;
  transition: border-color .16s ease, box-shadow .16s ease, background .16s ease;
}

.workspaceTrigger:hover,
.workspaceTrigger[aria-expanded="true"] {
  border-color: #8dbbfb;
  background: #f7fbff;
  box-shadow: 0 0 0 3px rgba(9, 104, 255, .09), 0 8px 18px rgba(24, 82, 143, .08);
}

.workspaceTrigger:focus-visible {
  outline: 3px solid rgba(9, 104, 255, .24);
  outline-offset: 2px;
}

.workspaceTriggerIcon,
.workspaceOptionIcon {
  flex: none;
  display: inline-grid;
  place-items: center;
  color: #397fd8;
  background: #eaf3ff;
}

.workspaceTriggerIcon { position: relative; }
.workspaceInvitationBadge {
  position: absolute;
  top: -7px;
  right: -8px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  display: inline-grid;
  place-items: center;
  color: white;
  background: #ef4444;
  font-size: 9px;
  font-weight: 800;
  line-height: 1;
}
.workspaceManageBadge {
  margin-left: auto;
  color: #dc2626;
  font-size: 12px;
  font-weight: 700;
}

.workspaceTriggerIcon {
  width: 28px;
  height: 28px;
  border-radius: 8px;
}

.workspaceTriggerText {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspaceChevron {
  flex: none;
  color: #7890b1;
  transition: transform .16s ease;
}

.workspaceTrigger[aria-expanded="true"] .workspaceChevron {
  transform: rotate(180deg);
}

.workspacePopover {
  position: fixed;
  z-index: 80;
  min-height: 0;
  padding: 8px;
  border: 1px solid #d1e2f5;
  border-radius: 14px;
  display: flex;
  flex-direction: column;
  color: #18365f;
  background: rgba(255, 255, 255, .98);
  box-shadow: 0 18px 44px rgba(22, 71, 125, .2);
  overflow: hidden;
}

.workspacePopoverHead {
  flex: none;
  padding: 8px 10px 9px;
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.workspacePopoverHead strong {
  color: #102c53;
  font-size: 14px;
}

.workspacePopoverHead span,
.workspaceGroupLabel {
  color: #7890ad;
  font-size: 12px;
}

.workspaceSearch {
  height: 38px;
  margin: 0 4px 6px;
  padding: 0 10px;
  border: 1px solid #d7e7f8;
  border-radius: 9px;
  display: flex;
  align-items: center;
  gap: 8px;
  color: #7890ad;
  background: #f7fbff;
}

.workspaceSearch:focus-within {
  border-color: #8dbbfb;
  box-shadow: 0 0 0 3px rgba(9, 104, 255, .1);
}

.workspaceSearch input {
  min-width: 0;
  flex: 1;
  padding: 0;
  border: 0;
  outline: 0;
  color: #18365f;
  background: transparent;
}

.workspaceSearch input::placeholder {
  color: #8ba0bb;
}

.workspaceMenuBody {
  min-height: 0;
  display: flex;
  flex: 1;
  flex-direction: column;
}

.workspaceGroupLabel {
  flex: none;
  padding: 9px 10px 5px;
  display: flex;
  justify-content: space-between;
  border-top: 1px solid #edf3fb;
  font-weight: 700;
}

.workspaceOrganizationList {
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: #bdd2ea transparent;
}

.workspaceOption,
.workspaceManage {
  width: 100%;
  min-height: 44px;
  padding: 5px 10px;
  border: 0;
  border-radius: 9px;
  display: flex;
  align-items: center;
  gap: 10px;
  color: #294670;
  background: transparent;
  text-align: left;
}

.workspaceOption:hover,
.workspaceOption:focus-visible,
.workspaceManage:hover,
.workspaceManage:focus-visible {
  outline: none;
  background: #edf6ff;
}

.workspaceOption.active {
  color: #075fcf;
  background: #e8f2ff;
  font-weight: 700;
}

.workspaceOptionIcon {
  width: 28px;
  height: 28px;
  border-radius: 8px;
}

.workspaceOptionIcon.personal {
  color: #6e59cf;
  background: #f0edff;
}

.workspaceOptionName {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspaceCheck {
  flex: none;
  color: #0968ff;
}

.workspaceEmpty {
  margin: 0;
  padding: 18px 10px 20px;
  color: #7890ad;
  text-align: center;
}

.workspacePopoverFoot {
  flex: none;
  margin-top: 5px;
  padding-top: 6px;
  border-top: 1px solid #e5eef9;
}

.workspaceManage {
  color: #35699f;
  font-weight: 700;
}

.workspaceManage span {
  flex: 1;
}

.visuallyHidden {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (min-width: 861px) {
  .workspaceSwitcher.compact .workspaceTrigger {
    width: 54px;
    height: 54px;
    padding: 0;
    justify-content: center;
  }

  .workspaceSwitcher.compact .workspaceTriggerText,
  .workspaceSwitcher.compact .workspaceChevron {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }

  .workspaceSwitcher.compact .workspaceTriggerIcon {
    width: 32px;
    height: 32px;
  }
}

@media (max-width: 560px) {
  .workspacePopover {
    border-radius: 12px;
  }
}

:global(:root[data-theme="dark"] .workspaceTrigger) {
  color: #c7d8ec;
  background: #10233a;
  border-color: #304966;
  box-shadow: none;
}

:global(:root[data-theme="dark"] .workspaceTrigger:hover),
:global(:root[data-theme="dark"] .workspaceTrigger[aria-expanded="true"]) {
  color: #e4eefb;
  background: #152b47;
  border-color: #5681b3;
  box-shadow: 0 0 0 3px rgba(105, 167, 255, .1);
}

:global(:root[data-theme="dark"] .workspaceTriggerIcon),
:global(:root[data-theme="dark"] .workspaceOptionIcon) {
  color: #86b9ff;
  background: #193553;
}

:global(:root[data-theme="dark"] .workspaceOptionIcon.personal) {
  color: #b7a8ff;
  background: #2d2854;
}

:global(:root[data-theme="dark"] .workspacePopover) {
  color: #dce8f8;
  background: rgba(11, 23, 39, .99);
  border-color: #2a415d;
  box-shadow: 0 20px 46px rgba(0, 0, 0, .42);
}

:global(:root[data-theme="dark"] .workspacePopoverHead strong) {
  color: #f0f6ff;
}

:global(:root[data-theme="dark"] .workspacePopoverHead span),
:global(:root[data-theme="dark"] .workspaceGroupLabel),
:global(:root[data-theme="dark"] .workspaceEmpty) {
  color: #8fa5c0;
}

:global(:root[data-theme="dark"] .workspaceSearch) {
  color: #8fa5c0;
  background: #0d1c30;
  border-color: #304763;
}

:global(:root[data-theme="dark"] .workspaceSearch input) {
  color: #e7effa;
  background: transparent;
}

:global(:root[data-theme="dark"] .workspaceGroupLabel),
:global(:root[data-theme="dark"] .workspacePopoverFoot) {
  border-color: #253a53;
}

:global(:root[data-theme="dark"] .workspaceOption),
:global(:root[data-theme="dark"] .workspaceManage) {
  color: #bfd1e8;
}

:global(:root[data-theme="dark"] .workspaceOption:hover),
:global(:root[data-theme="dark"] .workspaceOption:focus-visible),
:global(:root[data-theme="dark"] .workspaceManage:hover),
:global(:root[data-theme="dark"] .workspaceManage:focus-visible) {
  background: #172b45;
}

:global(:root[data-theme="dark"] .workspaceOption.active) {
  color: #8dbdff;
  background: #193252;
}

:global(:root[data-theme="dark"] .workspaceCheck) {
  color: #80b5ff;
}

@media (prefers-reduced-motion: reduce) {
  .workspaceTrigger,
  .workspaceChevron {
    transition: none;
  }
}
</style>
