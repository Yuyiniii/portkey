<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { api, wsURL } from '../api.js'

const route = useRoute()
const id = route.params.id
const project = ref(null)
const status = ref({ state: 'idle', steps: [] })
const logs = ref('')
const history = ref([])
const recentCommits = ref([])
const error = ref('')
const logBox = ref(null)
const tab = ref('deploy')
let ws = null
let poll = null

async function loadProject() {
  const list = await api.get('/api/projects')
  project.value = list.find(p => p.id === id)
}
async function loadStatus() { status.value = await api.get(`/api/projects/${id}/status`) }
async function loadHistory() {
  const r = await api.get(`/api/projects/${id}/logs`)
  history.value = r.history || []
  recentCommits.value = r.recent_commits || []
}

function connectLogs() {
  if (ws) return
  ws = new WebSocket(wsURL(`/ws/projects/${id}/logs`))
  ws.onmessage = (e) => {
    logs.value += e.data + '\n'
    requestAnimationFrame(() => { if (logBox.value) logBox.value.scrollTop = logBox.value.scrollHeight })
  }
  ws.onclose = () => { ws = null }
}

async function deploy() {
  error.value = ''
  logs.value = ''
  try {
    connectLogs()
    await api.post(`/api/projects/${id}/deploy`)
  } catch (e) { error.value = e.message }
}

async function cancelDeploy() {
  if (!confirm('确定取消当前部署？')) return
  try { await api.post(`/api/projects/${id}/cancel`) } catch (e) { error.value = e.message }
}

async function rollback(h) {
  const label = h.commit_msg ? `${h.commit.slice(0,8)}（${h.commit_msg}）` : h.commit.slice(0,8)
  if (!confirm(`回滚到 ${label} 并重新部署？`)) return
  logs.value = ''
  connectLogs()
  try { await api.post(`/api/projects/${id}/rollback/${h.commit}`) }
  catch (e) { error.value = e.message }
}

async function viewLog(file) {
  const r = await api.get(`/api/projects/${id}/logs/${file}`)
  logs.value = r.content
  tab.value = 'deploy'
}

const webhookURL = () => project.value ? `${location.origin}/webhook/${id}/${project.value.webhook_secret}` : ''
function copyWebhook() { navigator.clipboard.writeText(webhookURL()); alert('已复制') }

const whEvents = ref([])
const whResultText = {
  triggered: '✓ 已触发部署', ignored_branch: '分支不匹配，忽略', ignored_disabled: '自动部署已关闭',
  rejected_secret: '✗ secret 不匹配', rejected_signature: '✗ 签名校验失败', queue_full: '✗ 队列已满',
}
async function loadWhEvents() { whEvents.value = await api.get(`/api/projects/${id}/webhook-events`) || [] }

onMounted(async () => {
  await loadProject(); await loadStatus(); await loadHistory()
  connectLogs()
  poll = setInterval(() => { loadStatus(); if (tab.value === 'history') loadHistory() }, 2000)
})
onUnmounted(() => { if (ws) ws.close(); if (poll) clearInterval(poll) })
</script>

<template>
  <router-link to="/projects" class="muted">← 返回项目列表</router-link>
  <p v-if="error" class="error">{{ error }}</p>
  <div v-if="project">
    <div class="row between">
      <h1 class="page-title">{{ project.name }}</h1>
      <div class="row">
        <button v-if="status.state==='running'" class="btn danger" @click="cancelDeploy">取消部署</button>
        <button class="btn" :disabled="status.state==='running'" @click="deploy">
          {{ status.state==='running' ? '部署中…' : '立即部署' }}
        </button>
      </div>
    </div>

    <div class="row" style="gap:16px;margin-bottom:16px">
      <span :class="['tag', tab==='deploy'&&'']" style="cursor:pointer" @click="tab='deploy'"
            :style="tab==='deploy'?'color:var(--accent)':''">部署流程</span>
      <span style="cursor:pointer" @click="tab='history';loadHistory()" :style="tab==='history'?'color:var(--accent)':'color:var(--muted)'">部署历史</span>
      <span style="cursor:pointer" @click="tab='webhook';loadWhEvents()" :style="tab==='webhook'?'color:var(--accent)':'color:var(--muted)'">Webhook</span>
    </div>

    <!-- 部署流程 -->
    <div v-show="tab==='deploy'" class="grid" style="grid-template-columns:280px 1fr">
      <div class="card">
        <h3 style="margin-top:0">步骤 <span class="badge" :class="status.state">{{ status.state }}</span></h3>
        <div v-for="(s,i) in status.steps" :key="i" class="step" :class="s.status">
          <span class="dot"></span>
          <span style="flex:1">{{ s.name }}</span>
          <span class="muted" style="font-size:12px">{{ s.duration ? s.duration.toFixed(1)+'s' : '' }}</span>
        </div>
        <p v-if="!status.steps.length" class="muted">尚无部署记录</p>
      </div>
      <div class="card">
        <h3 style="margin-top:0">实时日志</h3>
        <div class="console" ref="logBox">{{ logs || '等待部署输出…' }}</div>
      </div>
    </div>

    <!-- 历史 -->
    <div v-show="tab==='history'" class="card">
      <table>
        <thead><tr><th>时间</th><th>触发</th><th>耗时</th><th>提交</th><th>状态</th><th></th></tr></thead>
        <tbody>
          <tr v-for="h in history" :key="h.time">
            <td class="muted">{{ h.time }}</td>
            <td><span class="tag">{{ h.trigger }}</span></td>
            <td class="muted">{{ h.duration.toFixed(1) }}s</td>
            <td class="muted">
              <template v-if="h.commit">
                <code>{{ h.commit.slice(0,8) }}</code>
                <span v-if="h.commit_msg" style="margin-left:6px">{{ h.commit_msg }}</span>
              </template>
              <template v-else>—</template>
            </td>
            <td><span class="badge" :class="h.status">{{ h.status }}</span></td>
            <td class="row" style="justify-content:flex-end">
              <button class="btn sm ghost" @click="viewLog(h.log_file)">日志</button>
              <button v-if="h.status==='success'&&h.commit&&!project.skip_git_sync" class="btn sm ghost" @click="rollback(h)">回滚</button>
            </td>
          </tr>
          <tr v-if="!history.length"><td colspan="6" class="muted">暂无历史</td></tr>
        </tbody>
      </table>
    </div>

    <!-- Webhook -->
    <div v-show="tab==='webhook'" class="card">
      <h3 style="margin-top:0">Webhook URL</h3>
      <p class="muted">配置到对应 Git 平台的 Webhook，push 时自动触发部署。</p>
      <div class="row">
        <input :value="webhookURL()" readonly />
        <button class="btn" @click="copyWebhook">复制</button>
      </div>
      <p class="muted" style="margin-top:12px">监听分支：<code>{{ project.branch }}</code> · 自动部署：{{ project.auto_deploy ? '开启' : '关闭' }}</p>
      <h3>最近触发记录</h3>
      <table>
        <thead><tr><th>时间</th><th>分支</th><th>结果</th></tr></thead>
        <tbody>
          <tr v-for="(ev,i) in whEvents" :key="i">
            <td class="muted">{{ ev.time }}</td>
            <td>{{ ev.branch || '—' }}</td>
            <td>{{ whResultText[ev.result] || ev.result }}</td>
          </tr>
          <tr v-if="!whEvents.length"><td colspan="3" class="muted">暂无记录（重启后清空）</td></tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
