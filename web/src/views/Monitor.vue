<script setup>
import { ref, reactive, onMounted, onUnmounted, computed } from 'vue'
import { api, wsURL } from '../api.js'
import Sparkline from '../components/Sparkline.vue'

const servers = ref([])
const projects = ref([])
const stats = ref({ projects: [], summary: {} })
const error = ref('')

const MAX_POINTS = 60
// 每台服务器的监控运行态：ws 连接 + 最新帧 + 曲线缓冲 + 存活映射。
const mon = reactive({}) // serverId -> { connected, latest, cpu:[], mem:[], disk:[], health:{}, error, ws }

let statsPoll = null

async function loadAll() {
  try {
    const [s, p] = await Promise.all([api.get('/api/servers'), api.get('/api/projects')])
    servers.value = s
    projects.value = p
    await loadStats()
  } catch (e) { error.value = e.message }
}
async function loadStats() {
  try { stats.value = await api.get('/api/stats/deploys') } catch (e) {}
}

function statOf(pid) { return (stats.value.projects || []).find(x => x.project_id === pid) || {} }
function projectsOf(serverId) { return projects.value.filter(p => p.server_id === serverId) }

function startMonitor(serverId) {
  if (mon[serverId]) return
  const m = reactive({ connected: false, latest: null, cpu: [], mem: [], disk: [], health: {}, error: '', ws: null })
  mon[serverId] = m
  const ws = new WebSocket(wsURL(`/ws/monitor/${serverId}`))
  m.ws = ws
  ws.onmessage = (e) => {
    const s = JSON.parse(e.data)
    if (s.error) { m.error = s.error; m.connected = false; return }
    m.error = ''
    m.connected = true
    m.latest = s.resource
    push(m.cpu, s.resource.cpu_percent)
    push(m.mem, s.resource.mem_total_mb ? s.resource.mem_used_mb / s.resource.mem_total_mb * 100 : 0)
    push(m.disk, s.resource.disk_total_mb ? s.resource.disk_used_mb / s.resource.disk_total_mb * 100 : 0)
    const h = {}
    for (const r of (s.health || [])) h[r.project_id] = r.status
    m.health = h
  }
  ws.onclose = () => { m.connected = false }
  ws.onerror = () => { m.error = '连接失败' }
}
function stopMonitor(serverId) {
  const m = mon[serverId]
  if (!m) return
  if (m.ws) m.ws.close()
  delete mon[serverId]
}
function push(arr, v) { arr.push(v); if (arr.length > MAX_POINTS) arr.shift() }

function gb(mb) { return mb >= 1024 ? (mb / 1024).toFixed(1) + ' GB' : Math.round(mb) + ' MB' }
function pct(used, total) { return total ? Math.round(used / total * 100) : 0 }

function healthDot(serverId, pid) {
  const m = mon[serverId]
  if (!m || !m.connected) return 'unknown'
  return m.health[pid] || 'unconfigured'
}

// ---- 应用运行日志抽屉 ----
const drawer = reactive({ open: false, name: '', lines: '', ws: null })
const drawerBox = ref(null)
function openLog(p) {
  closeLog()
  drawer.open = true
  drawer.name = p.name
  drawer.lines = ''
  const ws = new WebSocket(wsURL(`/ws/projects/${p.id}/applog`))
  drawer.ws = ws
  ws.onmessage = (e) => {
    drawer.lines += e.data + '\n'
    requestAnimationFrame(() => { if (drawerBox.value) drawerBox.value.scrollTop = drawerBox.value.scrollHeight })
  }
  ws.onclose = () => { drawer.ws = null }
}
function closeLog() {
  if (drawer.ws) { drawer.ws.close(); drawer.ws = null }
  drawer.open = false
}

const summary = computed(() => stats.value.summary || {})

onMounted(async () => {
  await loadAll()
  statsPoll = setInterval(loadStats, 3000)
})
onUnmounted(() => {
  if (statsPoll) clearInterval(statsPoll)
  for (const id of Object.keys(mon)) stopMonitor(id)
  closeLog()
})
</script>

<template>
  <h1 class="page-title">监控</h1>
  <p v-if="error" class="error">{{ error }}</p>

  <!-- 部署统计汇总 -->
  <div class="grid cols-5" style="margin-bottom:20px">
    <div class="card stat"><div class="num">{{ servers.length }}</div><div class="label">服务器</div></div>
    <div class="card stat"><div class="num">{{ projects.length }}</div><div class="label">项目</div></div>
    <div class="card stat"><div class="num">{{ summary.total_deploys || 0 }}</div><div class="label">近期部署（窗口 {{ summary.window || 20 }}）</div></div>
    <div class="card stat"><div class="num">{{ (summary.success_rate || 0).toFixed(0) }}%</div><div class="label">总体成功率</div></div>
    <div class="card stat"><div class="num">{{ Object.keys(mon).length }}</div><div class="label">监控中</div></div>
  </div>

  <!-- 服务器卡片 -->
  <div v-for="srv in servers" :key="srv.id" class="card" style="margin-bottom:16px">
    <div class="row between">
      <h3 style="margin:0">{{ srv.name }} <span class="muted" style="font-weight:400;font-size:13px">{{ srv.user }}@{{ srv.host }}</span></h3>
      <div class="row">
        <span v-if="mon[srv.id]?.error" class="badge failed">{{ mon[srv.id].error }}</span>
        <span v-else-if="mon[srv.id]?.connected" class="badge success">采集中</span>
        <button v-if="!mon[srv.id]" class="btn sm" @click="startMonitor(srv.id)">开始监控</button>
        <button v-else class="btn sm ghost" @click="stopMonitor(srv.id)">停止</button>
      </div>
    </div>

    <!-- 资源曲线 -->
    <div v-if="mon[srv.id]" class="grid" style="grid-template-columns:repeat(3,1fr);margin-top:14px">
      <div>
        <div class="row between"><span class="muted">CPU</span><span>{{ (mon[srv.id].latest?.cpu_percent || 0).toFixed(0) }}%</span></div>
        <Sparkline :data="mon[srv.id].cpu" :max="100" color="var(--accent)" />
      </div>
      <div>
        <div class="row between"><span class="muted">内存</span><span>{{ gb(mon[srv.id].latest?.mem_used_mb || 0) }} / {{ gb(mon[srv.id].latest?.mem_total_mb || 0) }}</span></div>
        <Sparkline :data="mon[srv.id].mem" :max="100" color="var(--green)" />
      </div>
      <div>
        <div class="row between"><span class="muted">磁盘 · 负载 {{ (mon[srv.id].latest?.load1 || 0).toFixed(2) }}</span><span>{{ pct(mon[srv.id].latest?.disk_used_mb, mon[srv.id].latest?.disk_total_mb) }}%</span></div>
        <Sparkline :data="mon[srv.id].disk" :max="100" color="var(--yellow)" />
      </div>
    </div>

    <!-- 项目存活 / 部署状态 / 日志 -->
    <table style="margin-top:14px">
      <thead><tr><th>项目</th><th>存活</th><th>部署状态</th><th>最近部署</th><th></th></tr></thead>
      <tbody>
        <tr v-for="p in projectsOf(srv.id)" :key="p.id">
          <td><router-link :to="`/projects/${p.id}`">{{ p.name }}</router-link></td>
          <td>
            <span class="hdot" :class="healthDot(srv.id, p.id)"></span>
            <span class="muted" style="font-size:12px">{{ {ok:'正常',down:'异常',unconfigured:'未配置',unknown:'—'}[healthDot(srv.id,p.id)] }}</span>
          </td>
          <td><span class="badge" :class="statOf(p.id).run_state">{{ statOf(p.id).run_state || 'idle' }}</span></td>
          <td>
            <span v-if="statOf(p.id).last_status" class="badge" :class="statOf(p.id).last_status">{{ statOf(p.id).last_status }}</span>
            <span v-else class="muted">—</span>
          </td>
          <td class="row" style="justify-content:flex-end">
            <button v-if="p.log_command" class="btn sm ghost" @click="openLog(p)">运行日志</button>
          </td>
        </tr>
        <tr v-if="!projectsOf(srv.id).length"><td colspan="5" class="muted">该服务器暂无项目</td></tr>
      </tbody>
    </table>
  </div>
  <div v-if="!servers.length" class="empty">暂无服务器</div>

  <!-- 运行日志抽屉 -->
  <div v-if="drawer.open" class="modal-backdrop" @click.self="closeLog">
    <div class="modal" style="width:760px">
      <div class="row between">
        <h3 style="margin:0">运行日志 · {{ drawer.name }}</h3>
        <button class="btn ghost sm" @click="closeLog">关闭</button>
      </div>
      <div class="console" ref="drawerBox" style="margin-top:12px;height:480px">{{ drawer.lines || '连接中…' }}</div>
    </div>
  </div>
</template>

<style scoped>
.hdot { display:inline-block; width:8px; height:8px; border-radius:50%; margin-right:6px; vertical-align:middle; background:var(--muted); }
.hdot.ok { background: var(--green); }
.hdot.down { background: var(--red); }
.hdot.unconfigured, .hdot.unknown { background: var(--border); }
</style>
