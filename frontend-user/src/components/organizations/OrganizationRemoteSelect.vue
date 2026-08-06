<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import type { OrganizationOption, PaginatedResponse } from '@/types'

const props = withDefaults(defineProps<{ modelValue: number; loader: (params: {page:number;page_size:number;search?:string}) => Promise<PaginatedResponse<OrganizationOption>>; placeholder?: string; allLabel?: string }>(), { placeholder: '搜索选项', allLabel: '全部' })
const emit = defineEmits<{ 'update:modelValue':[value:number]; change:[value:number] }>()
const open = ref(false), query = ref(''), options = ref<OrganizationOption[]>([]), page = ref(1), pages = ref(1), loading = ref(false)
const root = ref<HTMLElement|null>(null), searchEl = ref<HTMLInputElement|null>(null)
let timer: ReturnType<typeof setTimeout>|undefined
let sequence = 0
const selected = computed(()=>options.value.find(item=>item.id===props.modelValue))

async function load(reset=false){if(loading.value&&!reset)return;const request=++sequence;if(reset){page.value=1;options.value=[]}loading.value=true;try{const result=await props.loader({page:page.value,page_size:20,search:query.value.trim()||undefined});if(request!==sequence)return;const seen=new Set(options.value.map(item=>item.id));options.value=reset?result.items:[...options.value,...result.items.filter(item=>!seen.has(item.id))];pages.value=result.pages}catch{if(request===sequence&&reset)options.value=[]}finally{if(request===sequence)loading.value=false}}
function toggle(){open.value=!open.value;if(open.value){query.value='';void load(true);void nextTick(()=>searchEl.value?.focus())}}
function select(value:number){emit('update:modelValue',value);emit('change',value);open.value=false}
function onSearch(){clearTimeout(timer);timer=setTimeout(()=>load(true),250)}
function onScroll(event:Event){const el=event.currentTarget as HTMLElement;if(el.scrollTop+el.clientHeight>=el.scrollHeight-24&&page.value<pages.value&&!loading.value){page.value++;void load()}}
function outside(event:PointerEvent){if(open.value&&!root.value?.contains(event.target as Node))open.value=false}
document.addEventListener('pointerdown',outside)
onBeforeUnmount(()=>{clearTimeout(timer);sequence++;document.removeEventListener('pointerdown',outside)})
watch(()=>props.modelValue,(value)=>{if(value&&!selected.value&&open.value)void load(true)})
</script>

<template>
  <div ref="root" class="remoteSelect">
    <button type="button" class="remoteSelectTrigger" :aria-expanded="open" @click="toggle"><span>{{ modelValue ? selected?.name || `#${modelValue}` : allLabel }}</span><AppIcon name="chevronDown" :size="16"/></button>
    <div v-if="open" class="remoteSelectPopover">
      <label><AppIcon name="search" :size="16"/><input ref="searchEl" v-model="query" :placeholder="placeholder" @input="onSearch"></label>
      <div class="remoteSelectList" @scroll="onScroll">
        <button type="button" :class="{active:!modelValue}" @click="select(0)">{{ allLabel }}</button>
        <button v-for="option in options" :key="option.id" type="button" :class="{active:modelValue===option.id}" @click="select(option.id)"><span>{{ option.name }}</span><small v-if="option.subtitle">{{ option.subtitle }}</small></button>
        <p v-if="loading">正在加载…</p><p v-else-if="!options.length">暂无匹配项</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.remoteSelect{position:relative;min-width:170px}.remoteSelectTrigger{width:100%;height:var(--control-height);padding:0 11px;display:flex;align-items:center;justify-content:space-between;gap:8px;border:1px solid #cfdef2;border-radius:6px;color:var(--text);background:var(--panel)}.remoteSelectTrigger span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.remoteSelectPopover{position:absolute;z-index:30;top:calc(100% + 6px);left:0;width:min(300px,calc(100vw - 28px));padding:8px;border:1px solid var(--line);border-radius:10px;background:var(--panel);box-shadow:0 14px 36px rgba(22,58,104,.2)}.remoteSelectPopover>label{height:38px;padding:0 9px;display:flex;align-items:center;gap:7px;border:1px solid var(--line);border-radius:7px}.remoteSelectPopover input{min-width:0;flex:1;border:0;outline:0;color:inherit;background:transparent}.remoteSelectList{max-height:260px;margin-top:7px;overflow:auto;display:grid}.remoteSelectList button{min-height:44px;padding:8px 9px;display:grid;gap:2px;text-align:left;border:0;border-radius:7px;color:inherit;background:transparent}.remoteSelectList button:hover,.remoteSelectList button.active{color:#1469ff;background:#edf5ff}.remoteSelectList small,.remoteSelectList p{color:#7186a6}.remoteSelectList p{padding:10px;margin:0;text-align:center}@media(max-width:640px){.remoteSelect{width:100%;min-width:0}.remoteSelectPopover{position:fixed;top:auto;right:14px;bottom:14px;left:14px;width:auto}.remoteSelectList{max-height:45vh}}
</style>
