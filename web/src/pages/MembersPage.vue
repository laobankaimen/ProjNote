<script setup lang="ts">
import {onMounted,reactive,ref,watch} from 'vue'
import {Plus,Users} from 'lucide-vue-next'
import Modal from '../components/Modal.vue'
import {all,api,messageOf,notify,projectName} from '../api'
import {membersChanged} from '../projectMembers'
import type{LanMember}from '../lan'
const props=defineProps<{revision:number}>(),emit=defineEmits<{changed:[]}>()
const items=ref<LanMember[]>([]),error=ref(''),loading=ref(false),saving=ref(false),open=ref(false),editing=ref<LanMember>(),form=reactive({name:'',enabled:true}),formError=ref('')
async function load(){loading.value=true;error.value='';try{items.value=await all<LanMember>('/api/members')}catch(e){error.value=messageOf(e)}finally{loading.value=false}}
function edit(m?:LanMember){editing.value=m;Object.assign(form,{name:m?.name||'',enabled:m?.enabled??true});formError.value='';open.value=true}
function close(){if(saving.value)return;const changed=form.name!==(editing.value?.name||'')||form.enabled!==(editing.value?.enabled??true);if(!changed||window.confirm('人员修改未保存，确定关闭？'))open.value=false}
async function save(){if(saving.value||!form.name.trim())return;saving.value=true;formError.value='';try{await api(editing.value?`/api/members/${editing.value.id}`:'/api/members',{method:editing.value?'PATCH':'POST',body:JSON.stringify({...form,...(editing.value?{version:editing.value.version}:{})})});open.value=false;membersChanged();emit('changed');notify('共享成员已保存');await load()}catch(e){formError.value=messageOf(e)}finally{saving.value=false}}
onMounted(load);watch(()=>props.revision,load);defineExpose({canLeave:()=>!saving.value&&(!open.value||window.confirm('人员修改未保存，确定离开？'))})
</script>
<template><div class="page-heading"><div><h1>成员</h1><p class="page-description">统一维护姓名，各项目直接选入已有成员。</p></div><button class="button primary" @click="edit()"><Plus :size="17"/>新增成员</button></div><p v-if="error" class="error-banner" role="alert">{{error}}</p><section class="surface"><p v-if="loading" class="loading-message">正在读取共享成员…</p><div v-else-if="!items.length" class="empty-state"><Users :size="32"/><h2>先添加一位成员</h2><p>添加后可加入多个项目，无需重复建人。</p></div><div v-else class="table-scroll"><table><thead><tr><th>成员</th><th>所属项目</th><th>状态</th><th class="right">操作</th></tr></thead><tbody><tr v-for="m in items" :key="m.id"><td><strong>{{m.name}}</strong><small>{{m.id.slice(0,8)}}</small></td><td>{{m.project_ids.map(projectName).join('、')||'尚未加入项目'}}</td><td>{{m.enabled?'启用':'停用'}}</td><td class="right"><button class="text-button" @click="edit(m)">编辑</button></td></tr></tbody></table></div></section><Modal :open="open" :title="editing?'编辑共享成员':'新增共享成员'" @close="close"><form class="modal-body" @submit.prevent="save"><label>姓名<input v-model="form.name" required maxlength="100" autofocus/></label><label class="checkbox-label"><input v-model="form.enabled" type="checkbox"/>启用成员</label><p class="input-hint">姓名在所有项目共用。同名人员以 ID 区分；修改姓名或启用状态后，已有协同会话需重新配对，历史署名保留。</p><p v-if="formError" class="form-error" role="alert">{{formError}}</p><div class="modal-footer"><button class="button primary" :disabled="saving">{{saving?'正在保存…':'保存成员'}}</button></div></form></Modal></template>
