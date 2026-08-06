<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import UserShell from '@/components/UserShell.vue'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
auth.restore()

const homeTarget = computed(() => auth.isAuthenticated ? '/dashboard' : '/login')
const homeLabel = computed(() => auth.isAuthenticated ? '返回仪表盘' : '前往登录')
</script>

<template>
  <UserShell v-if="auth.isAuthenticated" top-title="页面不存在">
    <section class="notFoundCard">
      <span class="notFoundIcon"><AppIcon name="alert" :size="34" /></span>
      <strong>404</strong>
      <h2>没有找到这个页面</h2>
      <p>链接可能已失效、地址输入有误，或者页面已经被移动。</p>
      <RouterLink class="primary" :to="homeTarget">{{ homeLabel }}</RouterLink>
    </section>
  </UserShell>

  <main v-else class="notFoundStandalone">
    <section class="notFoundCard">
      <span class="notFoundIcon"><AppIcon name="alert" :size="34" /></span>
      <strong>404</strong>
      <h1>没有找到这个页面</h1>
      <p>链接可能已失效、地址输入有误，或者页面已经被移动。</p>
      <RouterLink class="primary" :to="homeTarget">{{ homeLabel }}</RouterLink>
    </section>
  </main>
</template>

<style scoped>
.notFoundStandalone {
  min-height: 100vh;
  padding: 24px;
  display: grid;
  place-items: center;
  background:
    radial-gradient(circle at 22% 12%, rgba(9, 104, 255, .12), transparent 28%);
}

.notFoundCard {
  width: min(560px, 100%);
  min-height: 390px;
  margin: 60px auto 0;
  padding: 54px 28px;
  border: 1px solid var(--line);
  border-radius: 14px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  background: var(--panel);
  box-shadow: 0 18px 46px rgba(24, 82, 143, .1);
}

.notFoundStandalone .notFoundCard { margin: 0; }
.notFoundIcon {
  width: 70px;
  height: 70px;
  border-radius: 20px;
  display: grid;
  place-items: center;
  color: var(--blue);
  background: rgba(9, 104, 255, .1);
}
.notFoundCard strong { margin-top: 20px; color: var(--blue); font-size: 52px; line-height: 1; }
.notFoundCard h1,
.notFoundCard h2 { margin: 14px 0 0; color: inherit; font-size: 26px; }
.notFoundCard p { max-width: 410px; margin: 14px 0 28px; color: #526b90; line-height: 1.7; }
.notFoundCard .primary { min-width: 140px; }

:global(:root[data-theme="dark"]) .notFoundCard p { color: #a9bdd7; }

@media (max-width: 560px) {
  .notFoundStandalone { padding: 14px; }
  .notFoundCard { min-height: 340px; margin-top: 24px; padding: 38px 20px; }
  .notFoundCard strong { font-size: 44px; }
  .notFoundCard h1,
  .notFoundCard h2 { font-size: 22px; }
}
</style>
