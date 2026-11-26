<template>
  <AppLayout><div class="mx-auto max-w-6xl space-y-5">
    <section class="card p-5">
      <h2 class="text-lg font-semibold">大户余额提醒</h2>
      <p class="mt-1 text-sm text-gray-500">每 20 秒检查一次。余额低于阈值时提醒一次，恢复到阈值后再次跌破才会重新提醒。</p>
      <div class="mt-4 flex flex-wrap items-center gap-3"><button class="btn btn-primary" @click="start()">添加大户</button><button class="btn btn-secondary" :disabled="busy" @click="refresh">刷新</button><button class="btn btn-secondary" :disabled="busy" @click="pair">配对提醒客户端</button></div>
      <div v-if="token" class="mt-4 space-y-2 text-sm"><p>在 Windows 客户端填写下列地址和令牌。令牌仅显示本次，重新配对会让旧令牌失效。</p><code class="block break-all">{{ endpoint }}</code><input readonly aria-label="只读配对令牌" class="input font-mono" :value="token" @focus="($event.target as HTMLInputElement).select()" /><button class="btn btn-secondary" @click="token=''">隐藏令牌</button></div>
      <p v-if="message" role="status" class="mt-3 text-sm">{{ message }}</p>
    </section>
    <form v-if="draft" class="card space-y-4 p-5" @submit.prevent="save">
      <h3 class="font-semibold">{{ draft.id ? '编辑规则' : '添加监控规则' }}</h3>
      <div v-if="!draft.id"><label for="customer-search" class="input-label">搜索用户邮箱</label><input id="customer-search" v-model="query" class="input" placeholder="输入邮箱关键词" /><div v-if="matches.length" class="mt-2 flex flex-wrap gap-2"><button v-for="m in matches" :key="m.id" type="button" class="btn btn-secondary" @click="selectUser(m)">{{ m.email }} #{{ m.id }}</button></div></div>
      <p class="text-sm">监控用户：{{ draft.email || '尚未选择' }}</p>
      <label class="block">余额阈值（美元）<input v-model.number="draft.threshold" class="input" type="number" step="0.00000001" min="0" required /></label>
      <div class="flex flex-wrap gap-5"><label><input v-model="draft.enabled" type="checkbox" /> 启用规则</label><label><input v-model="draft.sse_enabled" type="checkbox" /> 推送到 SSE 客户端</label></div>
      <label class="block">Webhook 地址（可选）<input v-model.trim="draft.webhook_url" type="url" class="input" placeholder="https://…" /></label>
      <label class="block">Webhook 签名密钥<input v-model="draft.webhook_secret" class="input" type="password" autocomplete="new-password" :placeholder="draft.has_webhook_secret ? '已设置，留空保留原密钥' : '使用桌面 Webhook 客户端时必填'" /></label>
      <div class="flex gap-3"><button class="btn btn-primary" :disabled="busy || !draft.user_id">保存规则</button><button type="button" class="btn btn-secondary" @click="draft=null">取消</button></div>
    </form>
    <section class="card overflow-x-auto p-5"><h3 class="mb-3 font-semibold">监控名单 · {{ rules.length }}</h3>
      <table class="w-full text-left text-sm"><thead><tr><th>用户</th><th>余额 / 阈值</th><th>状态</th><th>提醒动作</th><th>操作</th></tr></thead><tbody><tr v-for="r in rules" :key="r.id" class="border-t"><td class="py-3">{{ r.email }}</td><td>${{ r.balance }} / ${{ r.threshold }}</td><td>{{ !r.enabled ? '已停用' : r.balance < r.threshold ? '低于阈值' : '正常' }}</td><td>{{ [r.sse_enabled && 'SSE',r.webhook_url && 'Webhook'].filter(Boolean).join(' + ') }}</td><td><button class="btn btn-secondary" @click="start(r)">编辑</button> <button class="btn btn-secondary" :disabled="busy || !r.enabled" @click="test(r)">测试</button> <button class="btn btn-secondary" :disabled="busy" @click="remove(r)">移除</button></td></tr></tbody></table>
      <p v-if="!rules.length" class="py-4 text-sm text-gray-500">尚未添加大户。可为每个用户分别设置阈值。</p></section>
    <section class="card p-5"><h3 class="font-semibold">最近提醒</h3><p v-if="!events.length" class="mt-3 text-sm text-gray-500">暂无提醒记录。</p><ul class="divide-y text-sm"><li v-for="e in events" :key="e.id" class="py-3">{{ new Date(e.created_at).toLocaleString() }} · {{ e.is_test ? '测试' : '低余额' }} · {{ e.email }} · ${{ e.balance }} / ${{ e.threshold }} <span v-if="e.delivered_at"> · Webhook 已送达</span><span v-if="e.last_error"> · {{ e.last_error }}（等待重试）</span></li></ul></section>
  </div></AppLayout>
</template>
<script setup lang="ts">
import { ref,onMounted,onBeforeUnmount,watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { apiClient } from '@/api/client'
import { searchUsers,type SimpleUser } from '@/api/admin/usage'
type Rule={ id:number; user_id:number; email:string; balance:number; threshold:number; enabled:boolean; sse_enabled:boolean; webhook_url:string; webhook_secret?:string; has_webhook_secret?:boolean }
type Notice={id:number;email:string;balance:number;threshold:number;is_test:boolean;created_at:string;delivered_at?:string;last_error:string}
const path='/admin/large-customer-balances'
const rules=ref<Rule[]>([]),events=ref<Notice[]>([]),draft=ref<Rule|null>(null),query=ref(''),matches=ref<SimpleUser[]>([]),token=ref(''),endpoint=ref(''),message=ref(''),busy=ref(false)
let timer:ReturnType<typeof setTimeout>|undefined, generation=0
watch(query,(q)=>{clearTimeout(timer);const n=++generation;matches.value=[];if(q.trim())timer=setTimeout(async()=>{try{const v=await searchUsers(q.trim());if(n===generation)matches.value=v.filter(x=>!x.deleted)}catch{if(n===generation)message.value='用户搜索失败，请重试。'}},250)})
onBeforeUnmount(()=>{clearTimeout(timer);generation++})
async function load(){const [r,h]=await Promise.all([apiClient.get<Rule[]>(path),apiClient.get<Notice[]>(path+'/history')]);rules.value=r.data;events.value=h.data}
async function run(f:()=>Promise<void>){if(busy.value)return;busy.value=true;message.value='';try{await f()}catch(e:any){message.value=e?.response?.data?.message || e?.message || '操作失败'}finally{busy.value=false}}
function refresh(){return run(load)}
function start(r?:Rule){message.value='';query.value='';matches.value=[];draft.value=r?{...r,webhook_secret:''}:{id:0,user_id:0,email:'',balance:0,threshold:100,enabled:true,sse_enabled:true,webhook_url:''}}
function selectUser(m:SimpleUser){if(draft.value){draft.value.user_id=m.id;draft.value.email=m.email};query.value='';matches.value=[]}
function save(){return run(async()=>{await apiClient.post(path,draft.value);draft.value=null;await load();message.value='规则已保存。'})}
function test(r:Rule){return run(async()=>{await apiClient.post(path+'/'+r.id+'/test');await load();message.value='测试提醒已入队，不改变余额和告警状态。'})}
function remove(r:Rule){if(window.confirm('移除 '+r.email+' 的监控规则？'))return run(async()=>{await apiClient.delete(path+'/'+r.id);await load()})}
function pair(){if(window.confirm('生成新令牌并使全部旧客户端令牌失效？'))return run(async()=>{const {data}=await apiClient.post(path+'/pair');token.value=data.token;endpoint.value=location.origin+data.path})}
onMounted(refresh)
</script>
