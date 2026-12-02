<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {all,messageOf} from '../api'
import type {LanMember} from '../lan'
const props=defineProps<{modelValue:string[];disabled?:boolean}>(),emit=defineEmits<{'update:modelValue':[value:string[]]}>()
const members=ref<LanMember[]>([]),error=ref('')
async function load(){error.value='';try{members.value=(await all<LanMember>('/api/members')).filter(m=>m.enabled)}catch(e){error.value=messageOf(e)}}
function toggle(id:string,checked:boolean){emit('update:modelValue',checked?[...props.modelValue,id]:props.modelValue.filter(x=>x!==id))}
onMounted(load)
</script>
<template><fieldset class="shared-member-picker" :disabled="disabled"><legend>项目初始成员</legend><p v-if="error" class="form-error">{{error}} <button type="button" class="text-button" @click="load">重试</button></p><div class="shared-member-options"><label v-for="m in members" :key="m.id" class="checkbox-label"><input type="checkbox" :checked="modelValue.includes(m.id)" @change="toggle(m.id,($event.target as HTMLInputElement).checked)"/>{{m.name}} <small>{{m.id.slice(0,8)}}</small></label></div><p v-if="!members.length" class="input-hint">暂无可用成员。可先在“成员”中维护，也可保存项目后再加入。</p><p v-else class="input-hint">已选 {{modelValue.length}} 人，点击保存项目后加入；所有项目共用同一人员库。</p></fieldset></template>
<style scoped>.shared-member-picker{margin:18px 0}.shared-member-picker legend{font-weight:600;font-size:13px;margin-bottom:10px}.shared-member-options{display:flex;flex-wrap:wrap;gap:12px;max-height:180px;overflow:auto}.shared-member-options label{margin:0}.shared-member-options small{color:var(--muted)}</style>
