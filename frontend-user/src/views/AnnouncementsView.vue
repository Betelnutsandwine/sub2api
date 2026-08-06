<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import UserShell from '@/components/UserShell.vue'
import Panel from '@/components/Panel.vue'
import StateBlock from '@/components/StateBlock.vue'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import { useAnnouncementStore } from '@/stores/announcements'
import { useNotificationStore } from '@/stores/notifications'
import type { UserAnnouncement } from '@/types'
import { dateTime, errorMessage } from '@/utils/format'

const announcementStore = useAnnouncementStore()
const notification = useNotificationStore()
const { announcements, error, loading, unreadCount } = storeToRefs(announcementStore)
const selectedId = ref<number | null>(null)
const unreadOnly = ref(false)
const actionError = ref('')

const visibleAnnouncements = computed(() => {
  return unreadOnly.value ? announcements.value.filter((item) => !item.read_at) : announcements.value
})

const selectedAnnouncement = computed(() => {
  return selectedId.value ? announcements.value.find((item) => item.id === selectedId.value) || null : null
})

async function load(force = false) {
  actionError.value = ''
  try {
    await announcementStore.fetchAnnouncements(force)
  } catch (err) {
    actionError.value = errorMessage(err)
  }
}

async function selectAnnouncement(item: UserAnnouncement) {
  selectedId.value = item.id
  if (!item.read_at) {
    await markRead(item)
  }
}

async function markRead(item: UserAnnouncement) {
  actionError.value = ''
  try {
    await announcementStore.markAsRead(item.id)
  } catch (err) {
    notification.error(errorMessage(err))
  }
}

async function markAllRead() {
  actionError.value = ''
  try {
    await announcementStore.markAllAsRead()
    notification.success('全部公告已标记为已读')
  } catch (err) {
    notification.error(errorMessage(err))
  }
}

onMounted(() => load())
</script>

<template>
  <UserShell>
    <template #topbar-actions>
      <button class="secondary topbarActionButton" :disabled="loading" @click="load(true)">
        <AppIcon name="refresh" />
        <span class="topbarActionText">刷新</span>
      </button>
      <button class="primary topbarActionButton" :disabled="loading || unreadCount === 0" @click="markAllRead">
        <AppIcon name="check" />
        <span class="topbarActionText">全部已读</span>
      </button>
    </template>

    <Panel v-if="loading && !announcements.length">
      <StateBlock type="loading" title="正在加载公告" />
    </Panel>
    <Panel v-else-if="(error || actionError) && !announcements.length">
      <StateBlock type="error" :message="error || actionError" @retry="load(true)" />
    </Panel>

    <template v-else>
      <p v-if="actionError" class="inlineError">{{ actionError }}</p>
      <div class="announcementsLayout">
        <Panel>
          <template #title>
            <span class="panelTitleLine">
              公告列表
              <span v-if="unreadCount" class="unreadPill">{{ unreadCount }} 未读</span>
            </span>
          </template>
          <template #actions>
            <label class="filterToggle">
              <input v-model="unreadOnly" type="checkbox" />
              <span>仅未读</span>
            </label>
          </template>

          <div v-if="visibleAnnouncements.length" class="announcementList">
            <button
              v-for="item in visibleAnnouncements"
              :key="item.id"
              class="announcementListItem"
              :class="{ selected: selectedAnnouncement?.id === item.id, unread: !item.read_at }"
              @click="selectAnnouncement(item)"
            >
              <span class="statusDot" />
              <span class="listText">
                <strong>{{ item.title }}</strong>
                <small>{{ dateTime(item.created_at) }}</small>
              </span>
              <span v-if="!item.read_at" class="miniBadge">未读</span>
            </button>
          </div>
          <StateBlock
            v-else
            :title="unreadOnly ? '暂无未读公告' : '暂无公告'"
            :message="unreadOnly ? '所有公告都已经阅读。' : '当前没有需要展示的用户公告。'"
          />
        </Panel>

      </div>

      <BaseDialog
        :open="!!selectedAnnouncement"
        :title="selectedAnnouncement?.title || '公告详情'"
        size="lg"
        close-on-backdrop
        @close="selectedId = null"
      >
        <article v-if="selectedAnnouncement" class="announcementDetail">
          <header>
            <span class="miniBadge" :class="{ read: selectedAnnouncement.read_at }">
              {{ selectedAnnouncement.read_at ? '已读' : '未读' }}
            </span>
            <div class="detailMeta">
              <span>发布时间 {{ dateTime(selectedAnnouncement.created_at) }}</span>
              <span v-if="selectedAnnouncement.starts_at">开始 {{ dateTime(selectedAnnouncement.starts_at) }}</span>
              <span v-if="selectedAnnouncement.ends_at">结束 {{ dateTime(selectedAnnouncement.ends_at) }}</span>
            </div>
          </header>
          <p>{{ selectedAnnouncement.content }}</p>
        </article>
        <template #footer>
          <button class="secondary" type="button" @click="selectedId = null">关闭</button>
        </template>
      </BaseDialog>
    </template>
  </UserShell>
</template>

<style scoped>
.announcementsLayout {
  max-width: 920px;
}

.panelTitleLine {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.filterToggle {
  min-height: 34px;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: #526b90;
  font-size: 14px;
  white-space: nowrap;
}

.filterToggle input {
  width: 16px;
  height: 16px;
  accent-color: var(--blue);
}

.announcementList {
  display: grid;
  margin: 0 22px 20px;
  border-top: 1px solid #e3edf8;
}

.announcementListItem {
  width: 100%;
  min-height: 74px;
  border: 0;
  border-bottom: 1px solid #e3edf8;
  background: transparent;
  color: #10244a;
  display: grid;
  grid-template-columns: 10px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 12px 4px;
  text-align: left;
}

.announcementListItem:hover,
.announcementListItem.selected {
  background: #f3f8ff;
}

.announcementListItem.selected {
  box-shadow: inset 3px 0 0 var(--blue);
}

.announcementListItem.unread strong {
  color: #095fdc;
}

.announcementListItem .statusDot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #c8d5e8;
}

.announcementListItem.unread .statusDot {
  background: var(--blue);
}

.listText {
  min-width: 0;
  display: grid;
  gap: 5px;
}

.listText strong,
.listText small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.listText small {
  color: #7186a6;
  font-size: 13px;
}

.unreadPill,
.miniBadge {
  border-radius: 6px;
  padding: 4px 8px;
  color: var(--blue);
  background: #eef5ff;
  font-size: 12px;
  font-weight: 800;
  white-space: nowrap;
}

.miniBadge.read {
  color: #536476;
  background: #eef2f7;
}

.announcementDetail {
  margin: 0;
}

.detailMeta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
  margin-top: 10px;
  color: #7186a6;
  font-size: 13px;
}

.announcementDetail p {
  margin: 20px 0 0;
  color: #314f7d;
  line-height: 1.78;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.inlineError {
  margin: 0 0 14px;
  color: var(--red);
  font-weight: 700;
}

@media (max-width: 1180px) {
  .announcementsLayout { max-width: none; }
}

@media (max-width: 560px) {
  .announcementListItem {
    grid-template-columns: 10px minmax(0, 1fr);
  }

  .announcementListItem .miniBadge {
    grid-column: 2;
    justify-self: start;
  }
}
</style>
