<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useAnnouncementStore } from '@/stores/announcements'
import { useOrganizationStore } from '@/stores/organizations'
import { DEFAULT_SITE_NAME, DEFAULT_SITE_SUBTITLE } from '@/constants/branding'
import { errorMessage, money } from '@/utils/format'
import { tradingApi, userApi } from '@/api'
import { useTheme } from '@/composables/useTheme'
import AppIcon from './AppIcon.vue'
import WorkspaceSwitcher from './WorkspaceSwitcher.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const announcementStore = useAnnouncementStore()
const organizationStore = useOrganizationStore()
const { isDark, setThemePreference, syncThemeFromUser } = useTheme()
const themeSaving = ref(false)
const themeNotice = ref('')
let themeNoticeTimer: ReturnType<typeof setTimeout> | undefined
const props = withDefaults(defineProps<{ topTitle?: string }>(), {
  topTitle: ''
})
const sidebarOpen = ref(false)
const sidebarCollapsed = ref(false)
const avatarMenuOpen = ref(false)
const avatarMenuRef = ref<HTMLElement | null>(null)
const tradingEnabled = ref(false)
let viewportQuery: MediaQueryList | undefined

const activeOrganizationId = computed(() => Number(route.params.organizationId) || null)
const activeOrganization = computed(() => organizationStore.items.find((item) => item.id === activeOrganizationId.value) || null)
type NavIcon = 'home' | 'key' | 'usage' | 'user' | 'wallet' | 'currency' | 'shield' | 'book'
type NavItem = { path: string; label: string; icon: NavIcon; badge?: number }
const nav = computed<NavItem[]>(() => {
  const id = activeOrganizationId.value
  if (!id) {
    const items: NavItem[] = [
      { path: '/dashboard', label: '仪表盘', icon: 'home' },
      { path: '/keys', label: 'API 密钥', icon: 'key' },
      { path: '/usage', label: '使用记录', icon: 'usage' }
    ]
    if (organizationStore.enabled) items.push({ path: '/organizations', label: '企业空间', icon: 'user', badge: organizationStore.pendingInvitationCount })
    items.push(
      { path: '/plans', label: '套餐中心', icon: 'book' },
      { path: '/wallet', label: '资金钱包', icon: 'currency' }
    )
    if (tradingEnabled.value) items.push({ path: '/trading', label: '交易市场', icon: 'wallet' })
    items.push({ path: '/profile', label: '个人资料', icon: 'user' })
    return items
  }
  const items: NavItem[] = [
    { path: `/organizations/${id}/dashboard`, label: '企业概览', icon: 'home' },
    { path: `/organizations/${id}/keys`, label: '企业密钥', icon: 'key' },
    { path: `/organizations/${id}/usage`, label: '企业用量', icon: 'usage' }
  ]
  if (activeOrganization.value?.role !== 'member') items.push({ path: `/organizations/${id}/members`, label: '成员管理', icon: 'user' })
  if (activeOrganization.value?.role === 'owner') items.push({ path: `/organizations/${id}/recharge`, label: '企业充值', icon: 'currency' })
  if (activeOrganization.value?.role === 'owner' || activeOrganization.value?.role === 'admin') items.push({ path: `/organizations/${id}/billing`, label: '企业财务', icon: 'wallet' })
  if (activeOrganization.value?.role === 'owner' || activeOrganization.value?.role === 'admin') items.push({ path: `/organizations/${id}/audit`, label: '操作审计', icon: 'shield' })
  items.push({ path: `/organizations/${id}/settings`, label: '企业设置', icon: 'user' })
  return items
})

const siteName = computed(() => {
  const injected = window.__APP_CONFIG__?.site_name
  return typeof injected === 'string' && injected ? injected : DEFAULT_SITE_NAME
})

const siteSubtitle = computed(() => {
  const injected = window.__APP_CONFIG__?.site_subtitle
  return typeof injected === 'string' && injected ? injected : DEFAULT_SITE_SUBTITLE
})

const menuButtonLabel = computed(() => {
  return sidebarOpen.value ? '关闭导航' : '打开导航'
})

const topbarTitle = computed(() => {
  const title = props.topTitle || String(route.meta.title || '')
  return title.trim()
})

const balanceText = computed(() => {
  if (activeOrganizationId.value) return ''
  return typeof auth.user?.balance === 'number' ? money(auth.user.balance) : ''
})

async function selectWorkspace(id: number | null) {
  sidebarOpen.value = false
  if (id === null) {
    organizationStore.setActive(null)
    await router.push('/dashboard')
    return
  }
  organizationStore.setActive(id)
  await router.push(`/organizations/${id}/dashboard`)
}

async function manageOrganizations() {
  sidebarOpen.value = false
  await router.push('/organizations')
}

async function logout() {
  avatarMenuOpen.value = false
  await auth.logout()
  announcementStore.reset()
  await router.push('/login')
}

async function toggleTheme() {
  if (themeSaving.value) return
  const next = isDark.value ? 'light' : 'dark'
  setThemePreference(next)
  themeSaving.value = true
  themeNotice.value = ''
  try {
    const updated = await userApi.updateProfile({ ui_theme: next })
    auth.setAuth(updated)
  } catch (error) {
    themeNotice.value = `主题已在本机切换，但账户同步失败：${errorMessage(error)}`
    clearTimeout(themeNoticeTimer)
    themeNoticeTimer = setTimeout(() => { themeNotice.value = '' }, 5000)
  } finally {
    themeSaving.value = false
  }
}

async function toggleThemeFromMenu() {
  closeAvatarMenu()
  await toggleTheme()
}

function closeAvatarMenu() {
  avatarMenuOpen.value = false
}

function handleDocumentClick(event: MouseEvent) {
  if (avatarMenuRef.value && !avatarMenuRef.value.contains(event.target as Node)) {
    closeAvatarMenu()
  }
}

function handleDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    closeAvatarMenu()
  }
}

function openAnnouncements() {
  router.push('/announcements')
}

function syncViewportMode() {
  if (!viewportQuery?.matches) {
    sidebarOpen.value = false
  }
}

onMounted(() => {
  organizationStore.load().then(() => organizationStore.refreshPendingInvitationCount()).catch(() => undefined)
  tradingApi.getConfig().then((config) => {
    tradingEnabled.value = config.enabled
  }).catch(() => {
    tradingEnabled.value = false
  })
  viewportQuery = window.matchMedia('(max-width: 860px)')
  syncViewportMode()
  viewportQuery.addEventListener('change', syncViewportMode)
  document.addEventListener('click', handleDocumentClick)
  document.addEventListener('keydown', handleDocumentKeydown)
  announcementStore.fetchAnnouncements().catch(() => {
    // The bell stays usable even if the badge count cannot be loaded.
  })
})

onBeforeUnmount(() => {
  viewportQuery?.removeEventListener('change', syncViewportMode)
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('keydown', handleDocumentKeydown)
  clearTimeout(themeNoticeTimer)
})

watch(() => route.fullPath, closeAvatarMenu)
watch(() => auth.user, (user) => syncThemeFromUser(user), { immediate: true })
</script>

<template>
  <div class="app" :class="{ 'sidebar-collapsed': sidebarCollapsed }">
    <button v-if="sidebarOpen" class="scrim" aria-label="关闭导航" @click="sidebarOpen = false" />
    <aside class="sidebar" :class="{ open: sidebarOpen }">
      <button class="navClose" aria-label="关闭导航" @click="sidebarOpen = false">
        <AppIcon name="close" />
      </button>
      <div class="brand">
        <div class="brandLogo"><span /></div>
        <div>
          <strong>{{ siteName }}</strong>
          <em>{{ siteSubtitle }}</em>
        </div>
      </div>
      <WorkspaceSwitcher
        v-if="organizationStore.enabled"
        :organizations="organizationStore.items"
        :active-organization-id="activeOrganizationId"
        :collapsed="sidebarCollapsed"
        :pending-invitation-count="organizationStore.pendingInvitationCount"
        :total="organizationStore.total"
        :has-more="organizationStore.page < organizationStore.pages"
        :loading="organizationStore.searching"
        @select="selectWorkspace"
        @manage="manageOrganizations"
        @search="value => organizationStore.search(value, true)"
        @load-more="organizationStore.search(organizationStore.searchQuery, false)"
      />
      <nav class="navList">
        <RouterLink
          v-for="item in nav"
          :key="item.path"
          :to="item.path"
          :class="{ active: route.path === item.path }"
          :title="sidebarCollapsed ? item.label : undefined"
          @click="sidebarOpen = false"
        >
          <AppIcon :name="item.icon" />
          <span>{{ item.label }}</span>
          <em v-if="item.badge" class="navInvitationBadge">{{ item.badge > 99 ? '99+' : item.badge }}</em>
        </RouterLink>
      </nav>
      <div class="sideGraphic" />
      <div class="sideFooter">
        <button
          class="collapseButton"
          :class="{ collapsed: sidebarCollapsed }"
          :title="sidebarCollapsed ? '展开' : '收起'"
          :aria-label="sidebarCollapsed ? '展开导航' : '收起导航'"
          @click="sidebarCollapsed = !sidebarCollapsed"
        >
          <AppIcon :name="sidebarCollapsed ? 'chevronDoubleRight' : 'chevronDoubleLeft'" />
          <span>收起</span>
        </button>
      </div>
    </aside>
    <main class="main">
      <header class="topbar">
        <button
          class="menuButton"
          :aria-label="menuButtonLabel"
          :title="menuButtonLabel"
          @click="sidebarOpen = !sidebarOpen"
        >
          <AppIcon name="menu" />
        </button>
        <div v-if="topbarTitle" class="topbarTitle">
          <h1>{{ topbarTitle }}</h1>
        </div>
        <div class="topSpacer" />
        <div v-if="$slots['topbar-actions']" class="topbarActions">
          <slot name="topbar-actions" />
        </div>
        <span v-if="balanceText" class="balancePill">
          <span>Token 余额</span>
          <strong>{{ balanceText }}</strong>
        </span>
        <button
          class="iconButton announcementButton"
          :class="{ unread: announcementStore.unreadCount > 0, active: route.path === '/announcements' }"
          :title="announcementStore.unreadCount > 0 ? `${announcementStore.unreadCount} 条未读公告` : '公告'"
          :aria-label="announcementStore.unreadCount > 0 ? `${announcementStore.unreadCount} 条未读公告` : '公告'"
          @click="openAnnouncements"
        >
          <AppIcon name="bell" />
          <span v-if="announcementStore.unreadCount > 0" class="announcementCount">
            {{ announcementStore.unreadCount > 99 ? '99+' : announcementStore.unreadCount }}
          </span>
        </button>
        <button
          class="iconButton themeButton"
          type="button"
          :disabled="themeSaving"
          :title="isDark ? '切换到浅色模式' : '切换到深色模式'"
          :aria-label="isDark ? '切换到浅色模式' : '切换到深色模式'"
          @click="toggleTheme"
        >
          <AppIcon :name="isDark ? 'sun' : 'moon'" />
        </button>
        <div ref="avatarMenuRef" class="avatarMenu">
          <button
            class="avatarButton"
            type="button"
            title="账户菜单"
            aria-label="账户菜单"
            aria-haspopup="menu"
            :aria-expanded="avatarMenuOpen"
            @click="avatarMenuOpen = !avatarMenuOpen"
          >
            <img v-if="auth.user?.avatar_url" class="avatar compact" :src="auth.user.avatar_url" alt="" />
            <div v-else class="avatar compact initials">{{ (auth.user?.username || auth.user?.email || 'U').slice(0, 1).toUpperCase() }}</div>
          </button>
          <div v-if="avatarMenuOpen" class="avatarDropdown" role="menu">
            <RouterLink class="avatarMenuItem" to="/profile" role="menuitem" @click="closeAvatarMenu">
              <AppIcon name="user" />
              <span>个人资料</span>
            </RouterLink>
            <button class="avatarMenuItem mobileMenuOnly" type="button" role="menuitem" @click="toggleThemeFromMenu">
              <AppIcon :name="isDark ? 'sun' : 'moon'" />
              <span>{{ isDark ? '切换到浅色模式' : '切换到深色模式' }}</span>
            </button>
            <button class="avatarMenuItem logoutMenuItem" type="button" role="menuitem" @click="logout">
              <AppIcon name="logout" />
              <span>退出登录</span>
            </button>
          </div>
        </div>
      </header>
      <div v-if="themeNotice" class="themeNotice" role="status">{{ themeNotice }}</div>
      <slot />
    </main>
  </div>
</template>

<style scoped>
.announcementButton {
  border: 1px solid transparent;
}

.navInvitationBadge {
  min-width: 20px;
  height: 20px;
  margin-left: auto;
  padding: 0 6px;
  border-radius: 999px;
  display: inline-grid;
  place-items: center;
  color: white;
  background: #ef4444;
  font-size: 11px;
  font-style: normal;
  font-weight: 800;
  line-height: 1;
}

.sidebar-collapsed .navInvitationBadge {
  position: absolute;
  top: 3px;
  right: 3px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  font-size: 9px;
}

.themeButton:disabled {
  cursor: wait;
  opacity: .55;
}

.themeButton:focus-visible {
  outline: 3px solid rgba(9, 104, 255, .28);
  outline-offset: 2px;
}

.themeNotice {
  position: fixed;
  z-index: 100;
  top: 92px;
  right: 34px;
  max-width: min(420px, calc(100vw - 32px));
  padding: 12px 16px;
  border: 1px solid #f3c26b;
  border-radius: 8px;
  color: #8a4b08;
  background: #fff8e8;
  box-shadow: 0 12px 28px rgba(30, 57, 91, .16);
  font-size: 14px;
}

.topbarTitle {
  min-width: 0;
  display: flex;
  align-items: center;
}

.topbarTitle h1 {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  color: #071832;
  font-size: 22px;
  font-weight: 800;
  line-height: 1.25;
  letter-spacing: .02em;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.topbarActions {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  flex: none;
}

.announcementButton.unread,
.announcementButton.active {
  color: var(--blue);
  background: #edf6ff;
  border-color: #c8dcfb;
}

.announcementCount {
  position: absolute;
  top: -5px;
  right: -6px;
  min-width: 18px;
  height: 18px;
  border-radius: 999px;
  padding: 0 5px;
  display: inline-grid;
  place-items: center;
  color: white;
  background: #ef4444;
  font-size: 11px;
  font-weight: 800;
  line-height: 1;
  box-shadow: 0 0 0 2px white;
}

.avatarMenu {
  position: relative;
  display: inline-flex;
}

.avatarButton {
  display: inline-flex;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
}

.avatarButton:hover .avatar,
.avatarButton[aria-expanded="true"] .avatar {
  box-shadow: inset 0 0 0 2px #8dbbfb, 0 8px 18px rgba(9, 104, 255, .12);
}

.avatarButton:focus-visible {
  outline: 3px solid rgba(9, 104, 255, .25);
  outline-offset: 3px;
}

.avatarDropdown {
  position: absolute;
  z-index: 40;
  top: calc(100% + 10px);
  right: 0;
  width: 168px;
  padding: 6px;
  border: 1px solid #d7e7f8;
  border-radius: 10px;
  background: rgba(255, 255, 255, .98);
  box-shadow: 0 14px 34px rgba(24, 82, 143, .16);
}

.avatarMenuItem {
  width: 100%;
  min-height: 44px;
  padding: 0 12px;
  border: 0;
  border-radius: 7px;
  display: flex;
  align-items: center;
  gap: 10px;
  color: #294670;
  background: transparent;
  font-size: 15px;
  text-align: left;
}

.avatarMenuItem:hover,
.avatarMenuItem:focus-visible {
  outline: none;
  background: #edf6ff;
}

.logoutMenuItem {
  color: #dc2626;
}

.mobileMenuOnly { display: none; }

@media (max-width: 860px) {
  .topbarTitle h1 {
    font-size: 20px;
  }
}

@media (max-width: 560px) {
  .themeNotice { top: 76px; right: 16px; }
  .topbar {
    height: auto;
    min-height: 48px;
    flex-wrap: wrap;
  }
  .topbarTitle {
    order: 10;
    width: 100%;
    flex-basis: 100%;
    padding-top: 4px;
  }
  .topbarTitle h1 {
    font-size: 18px;
    white-space: normal;
  }
  .themeButton { display: none; }
  .mobileMenuOnly { display: flex; }
}
</style>
