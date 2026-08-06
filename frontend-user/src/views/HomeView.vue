<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { authApi } from '@/api'
import ModelIcon from '@/components/ModelIcon.vue'
import PublicHeader from '@/components/PublicHeader.vue'
import { DEFAULT_PUBLIC_SITE_NAME } from '@/constants/branding'
import { useAuthStore } from '@/stores/auth'
import type { PublicSettings } from '@/types'

const auth = useAuthStore()
auth.restore()

const settings = ref<PublicSettings>(injectedSettings())

const models = [
  { label: 'GPT', detail: 'GENERAL', model: 'gpt-5', placement: 'nodeGpt', compact: false },
  { label: 'Claude', detail: 'REASONING', model: 'claude-sonnet', placement: 'nodeClaude', compact: false },
  { label: 'Gemini', detail: 'MULTIMODAL', model: 'gemini-pro', placement: 'nodeGemini', compact: false },
  { label: 'DeepSeek', detail: 'EFFICIENT', model: 'deepseek-chat', placement: 'nodeDeepSeek', compact: false },
  { label: 'Qwen', detail: '', model: 'qwen-max', placement: 'nodeQwen', compact: true },
  { label: 'Grok', detail: '', model: 'grok', placement: 'nodeGrok', compact: true }
]

const siteName = computed(() => settings.value.site_name?.trim() || DEFAULT_PUBLIC_SITE_NAME)
const heroEyebrow = computed(() => siteName.value)
const registrationEnabled = computed(() => settings.value.registration_enabled !== false)
const docsUrl = computed(() => safeHttpUrl(settings.value.doc_url))
const primaryTarget = computed(() => {
  if (auth.isAuthenticated) return '/dashboard'
  return '/login'
})
const primaryLabel = computed(() => {
  if (auth.isAuthenticated) return '进入控制台'
  return registrationEnabled.value ? '免费开始' : '前往登录'
})

function injectedSettings(): PublicSettings {
  const source = window.__APP_CONFIG__ || {}
  return {
    site_name: typeof source.site_name === 'string' ? source.site_name : undefined,
    site_logo: typeof source.site_logo === 'string' ? source.site_logo : undefined,
    doc_url: typeof source.doc_url === 'string' ? source.doc_url : undefined,
    api_base_url: typeof source.api_base_url === 'string' ? source.api_base_url : undefined,
    registration_enabled: typeof source.registration_enabled === 'boolean' ? source.registration_enabled : true
  }
}

function safeHttpUrl(value?: string): string | null {
  const candidate = value?.trim()
  if (!candidate) return null
  try {
    const url = new URL(candidate, window.location.origin)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.toString() : null
  } catch {
    return null
  }
}

async function loadSettings() {
  try {
    const remote = await authApi.publicSettings()
    settings.value = { ...settings.value, ...remote }
  } catch {
    // The injected configuration and local defaults keep the public page usable.
  }
}

function mountHomePage() {
  document.body.classList.add('home-route-active')
  void loadSettings()
}

function unmountHomePage() {
  document.body.classList.remove('home-route-active')
}

onMounted(mountHomePage)
onBeforeUnmount(unmountHomePage)
</script>

<template>
  <main class="homePage">
    <PublicHeader
      :site-name="siteName"
      :site-logo="settings.site_logo"
      :primary-target="primaryTarget"
      :primary-label="primaryLabel"
    />

    <section class="homeContainer heroSection" aria-labelledby="home-title">
      <div class="heroCopy">
        <span class="heroEyebrow"><i /> {{ heroEyebrow }}</span>
        <h1 id="home-title">一个接口，连接<span>所有 AI</span></h1>
        <p>统一调用主流模型，自动匹配更快、更稳、更合适的通道。<br />从第一行代码开始，就保持简单。</p>
        <div class="heroActions">
          <RouterLink class="homePrimary" :to="primaryTarget">{{ primaryLabel }} <span aria-hidden="true">→</span></RouterLink>
          <a v-if="docsUrl" class="homeSecondary" :href="docsUrl" target="_blank" rel="noopener noreferrer">查看接入文档</a>
          <RouterLink v-else class="homeSecondary" :to="auth.isAuthenticated ? '/keys' : '/login'">查看接入方式</RouterLink>
        </div>
      </div>

      <section class="routingStage" aria-label="统一 API 动态路由示意">
        <div class="endpointPill" aria-label="统一接口请求示例">
          <strong>POST</strong>
          <code>/v1/chat/completions</code>
          <span>model: "auto"</span>
        </div>
        <i class="requestDrop" aria-hidden="true" />

        <svg class="routingGraphic" viewBox="0 0 1180 360" aria-hidden="true">
          <ellipse class="orbitLine orbitOuter" cx="590" cy="190" rx="488" ry="132" />
          <ellipse class="orbitLine orbitInner" cx="590" cy="190" rx="346" ry="89" />

          <path class="routeLine" d="M542 190 C430 190 342 165 257 128" />
          <path class="routeLine" d="M638 190 C754 190 846 160 928 116" />
          <path class="routeLine" d="M552 218 C469 255 389 268 311 270" />
          <path class="routeLine" d="M628 218 C716 253 795 267 877 264" />

          <circle class="routePacket" r="3">
            <animateMotion dur="2.8s" repeatCount="indefinite" path="M257 128 C342 165 430 190 542 190" />
          </circle>
          <circle class="routePacket" r="3">
            <animateMotion dur="3.2s" begin="-.8s" repeatCount="indefinite" path="M928 116 C846 160 754 190 638 190" />
          </circle>
          <circle class="routePacket" r="3">
            <animateMotion dur="3.4s" begin="-1.4s" repeatCount="indefinite" path="M311 270 C389 268 469 255 552 218" />
          </circle>
          <circle class="routePacket" r="3">
            <animateMotion dur="3s" begin="-1.8s" repeatCount="indefinite" path="M877 264 C795 267 716 253 628 218" />
          </circle>
        </svg>

        <span class="routingCore" aria-hidden="true"><i /><i /></span>
        <span class="coreLabel">
          <strong>{{ siteName }}</strong>
          <small>UNIFIED ROUTE</small>
        </span>

        <ul class="modelNodes" aria-label="支持的主流模型">
          <li
            v-for="item in models"
            :key="item.label"
            class="modelNode"
            :class="[item.placement, { compact: item.compact }]"
          >
            <ModelIcon :model="item.model" :size="item.compact ? 14 : 22" />
            <span>
              <strong>{{ item.label }}</strong>
              <small v-if="item.detail">{{ item.detail }}</small>
            </span>
          </li>
        </ul>

        <p class="routingStatus"><i /> <strong>实时路由</strong> · 请求正在自动匹配可用模型</p>
      </section>
    </section>
  </main>
</template>

<style scoped>
.homePage {
  --home-bg: #f9fbff;
  --home-text: #10244a;
  --home-title: #071b3d;
  --home-muted: #667b99;
  --home-line: #dbe7f5;
  --home-panel: rgba(255, 255, 255, .9);
  --home-soft: rgba(237, 245, 255, .9);
  --home-grid-color: rgba(74, 117, 179, .16);
  --home-grid-opacity: .48;
  position: relative;
  min-height: 100vh;
  overflow: hidden;
  isolation: isolate;
  color: var(--home-text);
  background:
    radial-gradient(52% 38% at 50% 72%, rgba(85, 147, 255, .16), transparent 74%),
    radial-gradient(34% 29% at 12% 82%, rgba(77, 213, 222, .11), transparent 75%),
    radial-gradient(34% 28% at 88% 16%, rgba(92, 137, 255, .1), transparent 75%),
    var(--home-bg);
}

.homePage::before {
  position: absolute;
  z-index: -2;
  inset: 68px 0 0;
  content: '';
  opacity: var(--home-grid-opacity);
  pointer-events: none;
  background-image: radial-gradient(circle, var(--home-grid-color) .7px, transparent .8px);
  background-size: 26px 26px;
  mask-image: linear-gradient(to bottom, transparent 0%, rgba(0, 0, 0, .2) 34%, rgba(0, 0, 0, .76) 100%);
}

.homePage::after {
  position: absolute;
  z-index: -1;
  left: 34%;
  bottom: 4%;
  width: 38%;
  height: 25%;
  border-radius: 50%;
  content: '';
  pointer-events: none;
  background: rgba(75, 137, 255, .1);
  filter: blur(64px);
  animation: ambientShift 9s ease-in-out infinite alternate;
}

:global(body.home-route-active) {
  min-width: 0;
  overflow-x: hidden;
}

.homeContainer {
  width: min(1456px, calc(100% - 48px));
  margin: 0 auto;
}

.heroSection {
  min-height: calc(100vh - 68px);
  padding: clamp(48px, 7vh, 76px) 0 28px;
  display: flex;
  flex-direction: column;
  align-items: center;
}

.heroCopy { position: relative; z-index: 6; text-align: center; }
.heroEyebrow {
  min-height: 34px;
  border: 1px solid #d7e6fa;
  border-radius: 999px;
  padding: 0 15px;
  display: inline-flex;
  align-items: center;
  gap: 9px;
  color: #2267ef;
  background: var(--home-soft);
  font-size: 11px;
  font-weight: 800;
  letter-spacing: .07em;
}
.heroEyebrow i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #16b88b;
  box-shadow: 0 0 0 6px rgba(22, 184, 139, .08);
}
.heroCopy h1 {
  margin: 24px 0 18px;
  color: var(--home-title);
  font-size: clamp(50px, 4.3vw, 70px);
  line-height: 1.12;
  letter-spacing: -.055em;
}
.heroCopy h1 span {
  margin-left: .15em;
  color: transparent;
  background: linear-gradient(90deg, #1e67f4 0%, #347dff 50%, #5a68f8 100%);
  background-clip: text;
}
.heroCopy > p { margin: 0; color: var(--home-muted); font-size: 18px; line-height: 1.7; }
.heroActions { margin-top: 26px; display: flex; flex-wrap: wrap; justify-content: center; gap: 12px; }
.homePrimary,
.homeSecondary {
  min-height: 52px;
  border-radius: 14px;
  padding: 0 27px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
  font-size: 15px;
  font-weight: 700;
}
.homePrimary { color: white; background: linear-gradient(90deg, #246dff, #1557e8); box-shadow: 0 15px 28px rgba(27, 96, 231, .22); }
.homeSecondary { border: 1px solid var(--home-line); color: #203754; background: var(--home-panel); }

.routingStage {
  position: relative;
  width: min(1180px, 100%);
  height: 360px;
  flex: none;
  margin-top: clamp(48px, 6vh, 76px);
}

.routingStage::before {
  position: absolute;
  z-index: -1;
  left: 50%;
  top: 30%;
  width: 64%;
  height: 50%;
  border-radius: 50%;
  content: '';
  background: rgba(71, 136, 255, .08);
  filter: blur(48px);
  transform: translateX(-50%);
}

.endpointPill {
  position: absolute;
  z-index: 8;
  left: 50%;
  top: 4px;
  min-height: 42px;
  border: 1px solid var(--home-line);
  border-radius: 13px;
  padding: 0 18px;
  display: flex;
  align-items: center;
  gap: 12px;
  color: #315072;
  background: var(--home-panel);
  box-shadow: 0 10px 28px rgba(40, 84, 150, .09);
  backdrop-filter: blur(12px);
  transform: translateX(-50%);
  font: 600 12px Consolas, monospace;
  white-space: nowrap;
}
.endpointPill::after {
  position: absolute;
  left: 50%;
  top: 41px;
  width: 1px;
  height: 92px;
  content: '';
  background: linear-gradient(to bottom, rgba(56, 123, 255, .48), rgba(56, 123, 255, .04));
}
.endpointPill strong { color: #16a37c; font-size: 12px; }
.endpointPill code { color: #236bff; font: inherit; }
.endpointPill span { color: #315072; }

.requestDrop {
  position: absolute;
  z-index: 9;
  left: calc(50% - 3px);
  top: 58px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #4c8cff;
  box-shadow: 0 0 0 5px rgba(76, 140, 255, .1), 0 0 18px #4c8cff;
  animation: requestDrop 2.2s ease-in-out infinite;
}

.routingGraphic { position: absolute; z-index: 1; inset: 0; width: 100%; height: 100%; overflow: visible; }
.orbitLine { fill: none; stroke: rgba(74, 125, 205, .18); stroke-width: 1.25; }
.orbitInner { stroke: rgba(74, 125, 205, .13); stroke-dasharray: 5 11; animation: orbitDash 14s linear infinite; }
.routeLine { fill: none; stroke: rgba(81, 141, 255, .29); stroke-linecap: round; stroke-width: 1.25; }
.routePacket { fill: #4d8dff; filter: drop-shadow(0 0 6px rgba(77, 141, 255, .8)); }

.routingCore {
  position: absolute;
  z-index: 5;
  left: 50%;
  top: 142px;
  width: 96px;
  height: 96px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: linear-gradient(145deg, #65caff 0%, #2b7dff 48%, #175be9 100%);
  box-shadow: 0 0 0 16px rgba(54, 127, 255, .07), 0 26px 65px rgba(36, 104, 232, .28);
  transform: translateX(-50%);
  animation: coreBreathe 3.6s ease-in-out infinite;
}
.routingCore i:first-child { width: 56px; height: 56px; border: 1px solid rgba(255, 255, 255, .24); border-radius: 50%; }
.routingCore i:last-child {
  position: absolute;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: white;
  box-shadow: 0 0 24px rgba(255, 255, 255, .95);
}
.coreLabel {
  position: absolute;
  z-index: 6;
  left: 50%;
  top: 252px;
  text-align: center;
  transform: translateX(-50%);
}
.coreLabel strong { max-width: 170px; display: block; overflow: hidden; color: #2267ef; font-size: 13px; text-overflow: ellipsis; white-space: nowrap; }
.coreLabel small { margin-top: 5px; display: block; color: #91a0b6; font-size: 9px; font-weight: 700; letter-spacing: .1em; }

.modelNodes { margin: 0; padding: 0; list-style: none; }
.modelNode {
  position: absolute;
  z-index: 7;
  min-width: 146px;
  min-height: 58px;
  border: 1px solid var(--home-line);
  border-radius: 14px;
  padding: 0 15px;
  display: flex;
  align-items: center;
  gap: 11px;
  color: var(--home-title);
  background: var(--home-panel);
  box-shadow: 0 10px 22px rgba(31, 71, 132, .1);
  backdrop-filter: blur(10px);
  animation: nodeFloat 5.6s ease-in-out infinite;
}
.modelNode > span,
.modelNode strong,
.modelNode small { display: block; }
.modelNode strong { font-size: 13px; }
.modelNode small { margin-top: 4px; color: #91a0b6; font-size: 8.5px; font-weight: 700; letter-spacing: .06em; }
.nodeGpt { left: 15%; top: 96px; }
.nodeClaude { right: 14%; top: 84px; animation-delay: -1.4s; }
.nodeGemini { left: 20%; bottom: 30px; animation-delay: -.8s; }
.nodeDeepSeek { right: 17%; bottom: 36px; animation-delay: -2.1s; }
.modelNode.compact {
  min-width: 0;
  min-height: 32px;
  border: 0;
  padding: 0;
  gap: 7px;
  color: #8898ae;
  background: transparent;
  box-shadow: none;
  backdrop-filter: none;
}
.modelNode.compact::before {
  position: absolute;
  left: 3px;
  width: 24px;
  height: 24px;
  border: 1px solid currentColor;
  border-radius: 50%;
  content: '';
  opacity: .18;
}
.modelNode.compact strong { font-size: 9px; letter-spacing: .04em; }
.nodeQwen { left: 6%; top: 177px; animation-delay: -1.8s; }
.nodeGrok { right: 5%; top: 180px; animation-delay: -.3s; }

.routingStatus {
  position: absolute;
  left: 50%;
  bottom: 0;
  margin: 0;
  color: #98a6ba;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: .04em;
  transform: translateX(-50%);
  white-space: nowrap;
}
.routingStatus i { width: 6px; height: 6px; margin-right: 6px; border-radius: 50%; display: inline-block; background: #16b88b; }
.routingStatus strong { color: #6b7d97; }

.homePage a,
.homePage button { transition: transform .15s ease, box-shadow .15s ease, background .15s ease, border-color .15s ease, color .15s ease; }
.homePrimary:hover { transform: translateY(-1px); box-shadow: 0 16px 30px rgba(27, 96, 231, .3); }
.homeSecondary:hover { border-color: #a9c8ef; color: var(--blue); background: #f5f9ff; }
.homePage a:focus-visible,
.homePage button:focus-visible { outline: 3px solid rgba(9, 104, 255, .28); outline-offset: 3px; }

@keyframes requestDrop {
  0% { opacity: 0; transform: translateY(0); }
  14%, 78% { opacity: 1; }
  100% { opacity: 0; transform: translateY(82px); }
}

@keyframes coreBreathe {
  50% { box-shadow: 0 0 0 23px rgba(54, 127, 255, .045), 0 30px 74px rgba(36, 104, 232, .35); transform: translateX(-50%) scale(1.07); }
}

@keyframes nodeFloat {
  50% { transform: translateY(-9px); }
}

@keyframes orbitDash {
  to { stroke-dashoffset: -64; }
}

@keyframes ambientShift {
  to { opacity: .7; transform: translate(110px, -34px) scale(1.12); }
}

:global(:root[data-theme="dark"] .homePage) {
  --home-bg: #08111f;
  --home-text: #e3edf9;
  --home-title: #f7faff;
  --home-muted: #aabbd1;
  --home-line: #314a68;
  --home-panel: rgba(15, 29, 49, .96);
  --home-soft: rgba(19, 42, 70, .96);
  --home-grid-color: rgba(130, 164, 210, .2);
  --home-grid-opacity: .36;
  background:
    radial-gradient(52% 38% at 50% 72%, rgba(52, 113, 230, .2), transparent 74%),
    radial-gradient(34% 29% at 12% 82%, rgba(45, 174, 184, .11), transparent 75%),
    radial-gradient(34% 28% at 88% 16%, rgba(80, 126, 225, .14), transparent 75%),
    var(--home-bg);
}
:global(:root[data-theme="dark"] .heroEyebrow) { color: #8dbdff; border-color: #3b5d86; }
:global(:root[data-theme="dark"] .heroCopy h1 span) { background-image: linear-gradient(90deg, #65a2ff 0%, #7aa8ff 50%, #9a8dff 100%); }
:global(:root[data-theme="dark"] .homeSecondary) { color: #c7d8ed; background: #10233a; }
:global(:root[data-theme="dark"] .homeSecondary:hover) { color: #8dbdff; background: #152d49; }
:global(:root[data-theme="dark"] .endpointPill) { color: #a9bdd7; box-shadow: 0 14px 34px rgba(0, 0, 0, .22); }
:global(:root[data-theme="dark"] .endpointPill span) { color: #a9bdd7; }
:global(:root[data-theme="dark"] .endpointPill strong) { color: #48d6ad; }
:global(:root[data-theme="dark"] .endpointPill code),
:global(:root[data-theme="dark"] .coreLabel strong) { color: #79abff; }
:global(:root[data-theme="dark"] .coreLabel small),
:global(:root[data-theme="dark"] .modelNode small) { color: #a3b3c8; }
:global(:root[data-theme="dark"] .orbitLine) { stroke: rgba(119, 161, 220, .24); }
:global(:root[data-theme="dark"] .routeLine) { stroke: rgba(100, 160, 255, .38); }
:global(:root[data-theme="dark"] .modelNode) { box-shadow: 0 12px 28px rgba(0, 0, 0, .24); }
:global(:root[data-theme="dark"] .modelNode.compact) { color: #9eb0c7; background: transparent; box-shadow: none; }
:global(:root[data-theme="dark"] .routingStatus) { color: #a9b7ca; }
:global(:root[data-theme="dark"] .routingStatus strong) { color: #afbdd0; }

@media (max-height: 820px) and (min-width: 721px) {
  .heroSection { padding-top: 38px; }
  .heroCopy h1 { margin-top: 18px; font-size: clamp(46px, 4vw, 60px); }
  .heroCopy > p { font-size: 16px; }
  .heroActions { margin-top: 20px; }
  .routingStage { height: 330px; margin-top: 34px; }
  .routingGraphic { height: 330px; }
  .routingStatus { bottom: 0; }
}

@media (max-width: 900px) {
  .homeContainer { width: min(100% - 32px, 1456px); }
  .routingStage { width: 100%; }
  .nodeGpt { left: 8%; }
  .nodeClaude { right: 7%; }
  .nodeGemini { left: 12%; }
  .nodeDeepSeek { right: 10%; }
  .nodeQwen { left: 1%; }
  .nodeGrok { right: 1%; }
}

@media (max-width: 720px) {
  .heroSection { min-height: calc(100vh - 64px); padding: 36px 0 22px; }
  .heroEyebrow { min-height: 30px; padding: 0 12px; font-size: 9px; }
  .heroCopy h1 { max-width: 620px; margin: 22px auto 16px; font-size: clamp(42px, 10vw, 58px); }
  .heroCopy h1 span { margin-left: 0; display: block; }
  .heroCopy > p { font-size: 15px; line-height: 1.65; }
  .heroActions { margin-top: 22px; }
  .homePrimary,
  .homeSecondary { min-height: 48px; border-radius: 12px; padding: 0 19px; font-size: 14px; }
  .routingStage { height: 330px; margin-top: 44px; }
  .endpointPill { max-width: calc(100% - 24px); min-height: 38px; padding: 0 12px; gap: 7px; font-size: 10px; }
  .endpointPill strong { font-size: 10px; }
  .endpointPill::after { top: 37px; height: 92px; }
  .requestDrop { top: 54px; }
  .routingGraphic { height: 330px; transform: scaleX(.82); transform-origin: center; }
  .routingCore { top: 142px; width: 82px; height: 82px; }
  .routingCore i:first-child { width: 48px; height: 48px; }
  .coreLabel { top: 235px; }
  .modelNode { min-width: 132px; min-height: 52px; border-radius: 12px; padding: 0 11px; gap: 8px; }
  .modelNode strong { font-size: 12px; }
  .nodeGpt { left: 0; top: 98px; }
  .nodeClaude { right: 0; top: 90px; }
  .nodeGemini { left: 3%; bottom: 40px; }
  .nodeDeepSeek { right: 3%; bottom: 44px; }
  .modelNode.compact { display: none; }
  .routingStatus { bottom: 0; }
}

@media (max-width: 480px) {
  .homeContainer { width: calc(100% - 24px); }
  .heroSection { padding-top: 30px; }
  .heroCopy h1 { font-size: clamp(38px, 12vw, 50px); }
  .heroCopy > p br { display: none; }
  .heroActions { width: 100%; display: grid; }
  .homePrimary,
  .homeSecondary { width: 100%; }
  .routingStage { margin-top: 34px; }
  .endpointPill span { display: none; }
  .modelNode { min-width: 118px; }
  .nodeGemini { left: 0; }
  .nodeDeepSeek { right: 0; }
  .routingStatus { font-size: 9px; }
}

@media (max-width: 350px) {
  .heroCopy h1 { font-size: 37px; }
  .modelNode { min-width: 108px; }
  .modelNode strong { font-size: 11px; }
  .modelNode small { font-size: 7.5px; }
}

@media (prefers-reduced-motion: reduce) {
  .homePage *,
  .homePage *::before,
  .homePage *::after { scroll-behavior: auto !important; animation: none !important; transition: none !important; }
  .routePacket,
  .requestDrop { display: none; }
}
</style>
