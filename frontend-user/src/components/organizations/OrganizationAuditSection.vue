<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import BaseDialog from '@/components/BaseDialog.vue'
import OrganizationPagination from '@/components/OrganizationPagination.vue'
import StateBlock from '@/components/StateBlock.vue'
import OrganizationRemoteSelect from './OrganizationRemoteSelect.vue'
import { organizationsApi } from '@/api'
import type { Organization, OrganizationAuditLog, PaginatedResponse } from '@/types'
import { dateTime, errorMessage } from '@/utils/format'
import { localEndExclusive, localStartOfDay } from '@/utils/organization'

const props=defineProps<{organization:Organization}>(),route=useRoute(),router=useRouter()
const result=ref<PaginatedResponse<OrganizationAuditLog>>({items:[],total:0,page:1,page_size:20,pages:1}),loading=ref(false),error=ref(''),selected=ref<OrganizationAuditLog|null>(null)
const filters=reactive({category:'',action:'',actorId:0,startDate:'',endDate:'',page:1,pageSize:20})
const categories=computed(()=>[{value:'organization',label:'企业设置'},{value:'member',label:'成员'},{value:'invitation',label:'邀请'},{value:'api_key',label:'密钥'},{value:'quota',label:'配额'},...(props.organization.role==='owner'?[{value:'billing',label:'财务'}]:[])])
const enabledFilters=computed(()=>[filters.category&&categories.value.find(item=>item.value===filters.category)?.label,filters.action&&`动作：${filters.action}`,filters.actorId&&`操作者 #${filters.actorId}`,filters.startDate&&`开始：${filters.startDate}`,filters.endDate&&`结束：${filters.endDate}`].filter(Boolean))
function readQuery(){filters.category=String(route.query.category||'');filters.action=String(route.query.action||'');filters.actorId=Number(route.query.actor_user_id)||0;filters.startDate=String(route.query.start_date||'');filters.endDate=String(route.query.end_date||'');filters.page=Math.max(1,Number(route.query.page)||1);filters.pageSize=[10,20,50].includes(Number(route.query.page_size))?Number(route.query.page_size):20}
async function load(){readQuery();loading.value=true;error.value='';try{result.value=await organizationsApi.auditLogs(props.organization.id,{page:filters.page,page_size:filters.pageSize,category:filters.category||undefined,action:filters.action||undefined,actor_user_id:filters.actorId||undefined,start:localStartOfDay(filters.startDate),end:localEndExclusive(filters.endDate)})}catch(e){error.value=errorMessage(e)}finally{loading.value=false}}
function apply(reset=true){router.push({query:{...(filters.category?{category:filters.category}:{}),...(filters.action?{action:filters.action}:{}),...(filters.actorId?{actor_user_id:filters.actorId}:{}),...(filters.startDate?{start_date:filters.startDate}:{}),...(filters.endDate?{end_date:filters.endDate}:{}),page:reset?1:filters.page,page_size:filters.pageSize}})}
function reset(){filters.category='';filters.action='';filters.actorId=0;filters.startDate='';filters.endDate='';apply()}
function categoryLabel(value:string){return categories.value.find(item=>item.value===value)?.label||value}
const loadMembers=(params:{page:number;page_size:number;search?:string})=>organizationsApi.memberOptions(props.organization.id,params)
watch(()=>route.fullPath,load,{immediate:true})
</script>

<template>
  <div class="auditHead"><div><h1>操作审计</h1><p>不可修改的企业关键操作记录，帮助追责与治理。</p></div><span>长期保留</span></div>
  <div v-if="error" class="organizationError">{{ error }}</div>
  <section class="organizationPanel">
    <header class="organizationPanelHead"><div><h2>审计日志</h2><p>{{ organization.role==='admin'?'财务分类已由服务端排除。':'所有企业操作与财务事件。' }}</p></div></header>
    <div class="organizationToolbar auditFilters"><select v-model="filters.category"><option value="">全部分类</option><option v-for="item in categories" :key="item.value" :value="item.value">{{ item.label }}</option></select><input v-model="filters.action" class="input" placeholder="动作代码"><OrganizationRemoteSelect v-model="filters.actorId" :loader="loadMembers" all-label="全部操作者" placeholder="搜索操作者"/><input v-model="filters.startDate" class="input" type="date"><input v-model="filters.endDate" class="input" type="date"><button class="secondary" @click="reset">重置</button><button class="primary" @click="apply()">筛选</button></div>
    <div v-if="enabledFilters.length" class="auditTags"><span v-for="item in enabledFilters" :key="String(item)">{{ item }}</span><em>{{ result.total }} 条结果</em></div>
    <StateBlock v-if="loading" type="loading" title="正在加载审计日志"/>
    <StateBlock v-else-if="!result.items.length" title="暂无匹配审计记录"/>
    <template v-else><div class="tableWrap desktopAuditTable"><table class="table organizationTable"><thead><tr><th>时间</th><th>操作者</th><th>分类</th><th>操作</th><th>目标</th><th>摘要</th><th></th></tr></thead><tbody><tr v-for="row in result.items" :key="row.id"><td>{{ dateTime(row.created_at) }}</td><td>{{ row.actor_name||row.actor_type }}</td><td><span class="auditCategory">{{ categoryLabel(row.category) }}</span></td><td><code>{{ row.action }}</code></td><td>{{ row.target_type }} #{{ row.target_id||'-' }}</td><td>{{ row.summary||'-' }}</td><td><button class="iconButton" title="查看变更" @click="selected=row"><AppIcon name="chevronRight" :size="17"/></button></td></tr></tbody></table></div><div class="mobileAuditTimeline"><button v-for="row in result.items" :key="row.id" @click="selected=row"><i/><div><header><span>{{ categoryLabel(row.category) }}</span><time>{{ dateTime(row.created_at) }}</time></header><strong>{{ row.summary||row.action }}</strong><small>{{ row.actor_name||row.actor_type }} · {{ row.target_type }} #{{ row.target_id||'-' }}</small></div></button></div><OrganizationPagination :page="result.page" :page-size="result.page_size" :total="result.total" :pages="result.pages" @page="value=>{filters.page=value;apply(false)}" @page-size="value=>{filters.pageSize=value;apply()}"/></template>
  </section>
  <BaseDialog :open="!!selected" title="审计详情" size="md" @close="selected=null"><dl v-if="selected" class="auditDetail"><div><dt>时间</dt><dd>{{ dateTime(selected.created_at) }}</dd></div><div><dt>操作者</dt><dd>{{ selected.actor_name||selected.actor_type }}</dd></div><div><dt>动作</dt><dd><code>{{ selected.action }}</code></dd></div><div><dt>目标</dt><dd>{{ selected.target_type }} #{{ selected.target_id }}</dd></div><div class="wide"><dt>摘要</dt><dd>{{ selected.summary||'-' }}</dd></div><div class="wide"><dt>脱敏变更</dt><dd><pre>{{ JSON.stringify(selected.changes,null,2) }}</pre></dd></div></dl></BaseDialog>
</template>

<style scoped>
.auditHead{display:flex;align-items:center;justify-content:space-between;gap:14px}.auditHead h1{margin:0 0 4px;font-size:24px}.auditHead p{margin:0;color:#647b9d}.auditHead>span,.auditCategory{padding:5px 9px;border-radius:99px;color:#1469ff;background:#edf5ff;font-size:12px}.auditTags{padding:9px 18px;display:flex;align-items:center;gap:7px;flex-wrap:wrap;border-bottom:1px solid var(--line)}.auditTags span{padding:4px 8px;border-radius:99px;background:#edf5ff;color:#1469ff;font-size:12px}.auditTags em{margin-left:auto;color:#7186a6;font-style:normal}.mobileAuditTimeline{display:none}.auditDetail{margin:0;display:grid;grid-template-columns:1fr 1fr;gap:0 18px}.auditDetail>div{padding:11px 0;display:grid;gap:4px;border-bottom:1px solid var(--line)}.auditDetail .wide{grid-column:1/3}.auditDetail dt{color:#7186a6;font-size:12px}.auditDetail dd{margin:0;overflow-wrap:anywhere}.auditDetail pre{max-height:260px;margin:0;padding:10px;overflow:auto;border-radius:7px;color:#dce8f8;background:#101b2a;white-space:pre-wrap}
@media(max-width:640px){.auditHead{align-items:flex-start;flex-direction:column}.auditFilters{display:grid;grid-template-columns:1fr 1fr}.auditFilters>*{width:100%!important;min-width:0!important;min-height:44px}.desktopAuditTable{display:none}.mobileAuditTimeline{padding:12px;display:grid}.mobileAuditTimeline>button{min-height:112px;padding:0 0 0 17px;position:relative;display:grid;grid-template-columns:13px 1fr;gap:9px;border:0;color:inherit;background:transparent;text-align:left}.mobileAuditTimeline>button:before{content:"";position:absolute;left:22px;top:25px;bottom:-8px;width:1px;background:var(--line)}.mobileAuditTimeline>button:last-child:before{display:none}.mobileAuditTimeline i{width:11px;height:11px;margin-top:18px;z-index:1;border:2px solid var(--panel);border-radius:50%;background:#1469ff;box-shadow:0 0 0 2px #a8cafa}.mobileAuditTimeline>button>div{padding:12px;border:1px solid var(--line);border-radius:9px;background:var(--panel)}.mobileAuditTimeline header{display:flex;align-items:center;justify-content:space-between;gap:8px}.mobileAuditTimeline time,.mobileAuditTimeline small{color:#7186a6}.mobileAuditTimeline strong,.mobileAuditTimeline small{margin-top:6px;display:block}.auditDetail{grid-template-columns:1fr}.auditDetail .wide{grid-column:auto}}
</style>
