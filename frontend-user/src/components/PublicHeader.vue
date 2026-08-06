<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { userApi } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import { useTheme } from '@/composables/useTheme'
import { useAuthStore } from '@/stores/auth'
import { errorMessage } from '@/utils/format'

const props = defineProps<{
  siteName: string
  siteLogo?: string | null
  primaryTarget: RouteLocationRaw
  primaryLabel: string
}>()

const auth = useAuthStore()
const { isDark, setThemePreference } = useTheme()
const logoFailed = ref(false)
const themeSaving = ref(false)
const themeNotice = ref('')
let themeNoticeTimer: ReturnType<typeof setTimeout> | undefined

const safeSiteLogo = computed(() => {
  if (logoFailed.value) return null
  const candidate = props.siteLogo?.trim()
  if (!candidate) return null
  try {
    const url = new URL(candidate, window.location.origin)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.toString() : null
  } catch {
    return null
  }
})

async function toggleTheme() {
  if (themeSaving.value) return
  const next = isDark.value ? 'light' : 'dark'
  setThemePreference(next)
  themeNotice.value = ''

  if (!auth.isAuthenticated) return

  themeSaving.value = true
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

watch(() => props.siteLogo, () => { logoFailed.value = false })
onBeforeUnmount(() => { clearTimeout(themeNoticeTimer) })
</script>

<template>
  <header class="homeHeader">
    <div class="homeContainer headerInner">
      <RouterLink class="homeBrand" to="/home" aria-label="返回首页">
        <img v-if="safeSiteLogo" class="homeBrandImage" :src="safeSiteLogo" alt="" @error="logoFailed = true" />
        <span v-else class="homeBrandLogo" aria-hidden="true" />
        <span class="homeBrandCopy">
          <strong :title="siteName">{{ siteName }}</strong>
        </span>
      </RouterLink>

      <div class="headerActions">
        <button
          class="themeToggle"
          type="button"
          :disabled="themeSaving"
          :title="isDark ? '切换到浅色模式' : '切换到深色模式'"
          :aria-label="isDark ? '切换到浅色模式' : '切换到深色模式'"
          @click="toggleTheme"
        >
          <AppIcon :name="isDark ? 'sun' : 'moon'" :size="19" />
        </button>
        <RouterLink class="headerPrimary" :to="primaryTarget">{{ primaryLabel }}</RouterLink>
      </div>
    </div>
  </header>

  <div v-if="themeNotice" class="homeThemeNotice" role="status">{{ themeNotice }}</div>
</template>

<style scoped>
.homeHeader {
  --public-title: #071b3d;
  --public-line: #dbe7f5;
  --public-panel: rgba(255, 255, 255, .9);
  position: relative;
  z-index: 30;
  width: 100%;
  border-bottom: 1px solid var(--public-line);
  background: rgba(255, 255, 255, .82);
  backdrop-filter: blur(18px);
}

.homeContainer {
  width: min(1456px, calc(100% - 48px));
  margin: 0 auto;
}

.headerInner {
  min-height: 68px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
}

.homeBrand {
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 14px;
}

.homeBrandImage,
.homeBrandLogo {
  width: 38px;
  height: 38px;
  flex: none;
  border-radius: 11px;
}

.homeBrandImage { object-fit: cover; }
.homeBrandLogo {
  background: #fff url('/logo.png') center / contain no-repeat;
  box-shadow: 0 10px 24px rgba(25, 96, 226, .2);
}

.homeBrandCopy { min-width: 0; }
.homeBrandCopy strong {
  display: block;
  color: var(--public-title);
  font-size: 20px;
  line-height: 1.3;
  white-space: nowrap;
}

.headerActions { display: flex; align-items: center; justify-content: flex-end; gap: 12px; }
.themeToggle,
.headerPrimary {
  min-height: 40px;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: transform .15s ease, box-shadow .15s ease, background .15s ease, border-color .15s ease, color .15s ease;
}
.themeToggle {
  width: 40px;
  border: 1px solid var(--public-line);
  color: #17345c;
  background: var(--public-panel);
  box-shadow: 0 8px 20px rgba(30, 72, 132, .06);
}
.themeToggle:hover { border-color: #b9d0ee; color: var(--blue); background: #f5f9ff; }
.themeToggle:disabled { cursor: wait; opacity: .55; }
.headerPrimary {
  min-width: 108px;
  padding: 0 18px;
  color: white;
  background: linear-gradient(90deg, #246dff, #1557e8);
  box-shadow: 0 12px 26px rgba(27, 96, 231, .23);
  font-size: 14px;
  font-weight: 700;
}
.headerPrimary:hover { transform: translateY(-1px); box-shadow: 0 16px 30px rgba(27, 96, 231, .3); }
.homeBrand:focus-visible,
.themeToggle:focus-visible,
.headerPrimary:focus-visible { outline: 3px solid rgba(9, 104, 255, .28); outline-offset: 3px; }

.homeThemeNotice {
  position: fixed;
  z-index: 40;
  top: 80px;
  right: 24px;
  max-width: min(420px, calc(100% - 48px));
  border: 1px solid #f1c896;
  border-radius: 10px;
  padding: 11px 14px;
  color: #a34f05;
  background: #fffaf4;
  box-shadow: 0 16px 36px rgba(83, 61, 28, .12);
}

:global(:root[data-theme="dark"] .homeHeader) {
  --public-title: #f7faff;
  --public-line: #314a68;
  --public-panel: rgba(15, 29, 49, .96);
  background: rgba(8, 17, 31, .94);
}
:global(:root[data-theme="dark"] .themeToggle) { color: #c7d8ed; background: rgba(15, 28, 46, .9); }
:global(:root[data-theme="dark"] .themeToggle:hover) { border-color: #466386; color: #8dbdff; background: #142a44; }
:global(:root[data-theme="dark"] .homeThemeNotice) { color: #ffd18a; background: #3a2b13; border-color: #805c23; }

@media (max-width: 900px) {
  .homeContainer { width: min(100% - 32px, 1456px); }
}

@media (max-width: 720px) {
  .headerInner { min-height: 64px; gap: 12px; }
  .homeBrandImage,
  .homeBrandLogo { width: 36px; height: 36px; border-radius: 10px; }
  .homeBrandCopy strong {
    max-width: min(40vw, 260px);
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: 18px;
  }
  .themeToggle { width: 40px; min-height: 40px; }
  .headerPrimary { min-width: 0; min-height: 40px; padding: 0 13px; font-size: 12px; }
}

@media (max-width: 480px) {
  .homeContainer { width: calc(100% - 24px); }
  .homeBrand { gap: 9px; }
  .homeBrandCopy strong { font-size: 16px; }
  .headerActions { gap: 8px; }
}

@media (max-width: 350px) {
  .homeBrand { gap: 7px; }
  .homeBrandCopy strong { font-size: 14px; }
  .headerActions { gap: 6px; }
  .headerPrimary { padding-inline: 10px; }
}

@media (prefers-reduced-motion: reduce) {
  .themeToggle,
  .headerPrimary { transition: none; }
}
</style>
