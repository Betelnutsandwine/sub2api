<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import UserShell from '@/components/UserShell.vue'
import StateBlock from '@/components/StateBlock.vue'
import OrganizationDashboardSection from '@/components/organizations/OrganizationDashboardSection.vue'
import OrganizationMembersSection from '@/components/organizations/OrganizationMembersSection.vue'
import OrganizationKeysSection from '@/components/organizations/OrganizationKeysSection.vue'
import OrganizationUsageSection from '@/components/organizations/OrganizationUsageSection.vue'
import OrganizationBillingSection from '@/components/organizations/OrganizationBillingSection.vue'
import OrganizationAuditSection from '@/components/organizations/OrganizationAuditSection.vue'
import OrganizationSettingsSection from '@/components/organizations/OrganizationSettingsSection.vue'
import { useOrganizationStore } from '@/stores/organizations'
import { errorMessage } from '@/utils/format'

const props = defineProps<{ section: string }>()
const route = useRoute(), store = useOrganizationStore()
const organizationId = computed(() => Number(route.params.organizationId))
const organization = computed(() => store.items.find(item => item.id === organizationId.value) || null)
const loading = ref(true), error = ref('')
const sectionNames: Record<string,string> = { dashboard:'概览', members:'成员', keys:'API 密钥', usage:'使用记录', billing:'财务', audit:'操作审计', settings:'设置' }
const title = computed(() => `${organization.value?.name || '企业'} · ${sectionNames[props.section] || props.section}`)

async function load() {
  loading.value = true; error.value = ''
  try {
    await store.load(); store.setActive(organizationId.value); await store.refreshActive()
    if (!organization.value) throw new Error('你已不在该企业中')
  } catch (e) { error.value = errorMessage(e) } finally { loading.value = false }
}
watch(() => [route.params.organizationId, props.section], load, { immediate: true })
</script>

<template>
  <UserShell :top-title="title">
    <div class="organizationPage">
      <StateBlock v-if="loading" type="loading" title="正在加载企业空间" />
      <StateBlock v-else-if="error || !organization" type="error" title="无法访问企业" :message="error" @retry="load" />
      <template v-else>
        <OrganizationDashboardSection v-if="section==='dashboard'" :key="`${organization.id}-dashboard`" :organization="organization" />
        <OrganizationMembersSection v-else-if="section==='members' && organization.role!=='member'" :key="`${organization.id}-members`" :organization="organization" />
        <StateBlock v-else-if="section==='members'" title="你没有成员管理权限" message="成员管理仅对企业所有者和管理员开放。" />
        <OrganizationKeysSection v-else-if="section==='keys'" :key="`${organization.id}-keys`" :organization="organization" />
        <OrganizationUsageSection v-else-if="section==='usage'" :key="`${organization.id}-usage`" :organization="organization" />
        <OrganizationBillingSection v-else-if="section==='billing' && (organization.role==='owner' || organization.role==='admin')" :key="`${organization.id}-billing`" :organization="organization" />
        <StateBlock v-else-if="section==='billing'" title="你没有企业财务权限" message="企业财务仅对企业所有者和管理员开放。" />
        <OrganizationAuditSection v-else-if="section==='audit' && organization.role!=='member'" :key="`${organization.id}-audit`" :organization="organization" />
        <StateBlock v-else-if="section==='audit'" title="你没有审计权限" message="操作审计仅对企业所有者和管理员开放。" />
        <OrganizationSettingsSection v-else-if="section==='settings'" :key="`${organization.id}-settings`" :organization="organization" />
        <StateBlock v-else title="页面不存在" />
      </template>
    </div>
  </UserShell>
</template>
