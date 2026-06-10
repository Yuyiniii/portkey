<script setup>
import { ref, computed, onMounted } from 'vue'
import { api } from '../api.js'

const projects = ref([])
const repos = ref([])
const servers = ref([])
const templates = ref([])
const error = ref('')
const showModal = ref(false)
const editing = ref(null)

const blank = () => ({
  name: '', repo_id: '', server_id: '', branch: 'main', path: '',
  timeout: 300, auto_deploy: true, skip_git_sync: false, group: '',
  log_command: '', health: { type: '', target: '' }, env: [], steps: [],
})
const form = ref(blank())

const grouped = computed(() => {
  const g = {}
  for (const p of projects.value) (g[p.group || '未分组'] ||= []).push(p)
  return g
})

async function load() {
  try {
    const [p, r, s, t] = await Promise.all([
      api.get('/api/projects'), api.get('/api/repos'),
      api.get('/api/servers'), api.get('/api/templates'),
    ])
    projects.value = p; repos.value = r; servers.value = s; templates.value = t
  } catch (e) { error.value = e.message }
}
onMounted(load)

function openCreate() { editing.value = null; form.value = blank(); showModal.value = true }
function openEdit(p) {
  editing.value = p.id
  form.value = {
    ...p,
    log_command: p.log_command || '',
    health: { type: p.health?.type || '', target: p.health?.target || '' },
    env: [...(p.env||[])], steps: [...(p.steps||[])],
  }
  showModal.value = true
}

function addStep() { form.value.steps.push({ name: '', command: '' }) }
function moveStep(i, dir) {
  const s = form.value.steps; const j = i + dir
  if (j < 0 || j >= s.length) return
  ;[s[i], s[j]] = [s[j], s[i]]
}
function delStep(i) { form.value.steps.splice(i, 1) }
function addEnv() { form.value.env.push({ key: '', value: '' }) }
function delEnv(i) { form.value.env.splice(i, 1) }

const importTplId = ref('')
function importTemplate() {
  const t = templates.value.find(x => x.id === importTplId.value)
  if (!t) return
  for (const step of t.steps) {
    let cmd = step.command
    for (const v of (t.variables || [])) {
      const val = prompt(`模板变量 ${v} 的值：`, '')
      cmd = cmd.replaceAll(`{{${v}}}`, val ?? '')
    }
    form.value.steps.push({ name: step.name, command: cmd })
  }
  importTplId.value = ''
}

async function save() {
  try {
    const payload = { ...form.value, timeout: Number(form.value.timeout) }
    if (editing.value) await api.put(`/api/projects/${editing.value}`, payload)
    else await api.post('/api/projects', payload)
    showModal.value = false; await load()
  } catch (e) { error.value = e.message }
}
async function remove(p) {
  if (!confirm(`删除项目 ${p.name}？`)) return
  await api.del(`/api/projects/${p.id}`); await load()
}
</script>

<template>
  <div class="row between">
    <h1 class="page-title">项目管理</h1>
    <button class="btn" @click="openCreate">+ 新建项目</button>
  </div>
  <p v-if="error" class="error">{{ error }}</p>

  <template v-for="(list, gname) in grouped" :key="gname">
    <div class="group-head">{{ gname }} <span class="count">{{ list.length }}</span></div>
    <div class="card-grid">
      <div class="item-card" v-for="p in list" :key="p.id">
        <div class="ic-head">
          <router-link class="ic-title" :to="`/projects/${p.id}`">{{ p.name }}</router-link>
          <span class="badge" :class="p.status.state">{{ p.status.state }}</span>
        </div>
        <div class="ic-meta">
          {{ (p.steps||[]).length }} 个步骤 · 分支 {{ p.branch || '—' }}<br />
          自动部署 <span class="badge" :class="p.auto_deploy?'success':'idle'">{{ p.auto_deploy?'开':'关' }}</span>
        </div>
        <div class="ic-actions">
          <router-link class="btn sm" :to="`/projects/${p.id}`">详情 / 部署</router-link>
          <button class="btn sm ghost" @click="openEdit(p)">编辑</button>
          <button class="btn sm danger" @click="remove(p)">删除</button>
        </div>
      </div>
    </div>
  </template>
  <div v-if="!projects.length" class="empty">暂无项目</div>

  <div v-if="showModal" class="modal-backdrop" @click.self="showModal=false">
    <div class="modal" style="width:640px">
      <h3 style="margin-top:0">{{ editing ? '编辑项目' : '新建项目' }}</h3>

      <label>项目名称</label><input v-model="form.name" placeholder="frontend-web" />
      <label>分组（留空归入「未分组」）</label><input v-model="form.group" list="project-groups" placeholder="如 生产 / 测试" />
      <datalist id="project-groups"><option v-for="g in Object.keys(grouped)" :key="g" :value="g==='未分组'?'':g" /></datalist>
      <div class="row">
        <div style="flex:1"><label>关联仓库</label>
          <select v-model="form.repo_id"><option value="">选择仓库</option><option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option></select>
        </div>
        <div style="flex:1"><label>目标服务器</label>
          <select v-model="form.server_id"><option value="">选择服务器</option><option v-for="s in servers" :key="s.id" :value="s.id">{{ s.name }}</option></select>
        </div>
      </div>
      <div class="row">
        <div style="flex:1"><label>监听分支</label><input v-model="form.branch" /></div>
        <div style="flex:2"><label>部署路径</label><input v-model="form.path" placeholder="/var/www/app" /></div>
        <div style="flex:1"><label>超时(秒)</label><input v-model="form.timeout" /></div>
      </div>
      <label class="row" style="display:flex;align-items:center;gap:8px;cursor:pointer">
        <input type="checkbox" v-model="form.auto_deploy" style="width:auto" /> 启用自动部署
      </label>
      <label class="row" style="display:flex;align-items:center;gap:8px;cursor:pointer">
        <input type="checkbox" v-model="form.skip_git_sync" style="width:auto" /> 关闭 git 同步（非 git 项目，部署时不自动拉取代码）
      </label>

      <h4>监控（可选）</h4>
      <label>运行日志命令<span class="muted">（留空则不提供日志查看，可填任意命令）</span></label>
      <input v-model="form.log_command" placeholder="如 tail -f /opt/app/app.log · journalctl -u myapp -f · docker logs -f myapp" />
      <div class="row">
        <div style="flex:1"><label>存活检查方式</label>
          <select v-model="form.health.type">
            <option value="">不检查</option>
            <option value="http">HTTP</option>
            <option value="tcp">TCP 端口</option>
            <option value="process">进程</option>
          </select>
        </div>
        <div style="flex:2"><label>检查目标</label>
          <input v-model="form.health.target" :disabled="!form.health.type"
                 :placeholder="form.health.type==='http' ? 'http://localhost:8080/health' : form.health.type==='tcp' ? '8080' : form.health.type==='process' ? 'app.jar' : '先选择检查方式'" />
        </div>
      </div>

      <h4>步骤编辑器</h4>
      <div class="row" style="margin-bottom:8px">
        <select v-model="importTplId"><option value="">从模板导入…</option><option v-for="t in templates" :key="t.id" :value="t.id">{{ t.category }} / {{ t.name }}</option></select>
        <button class="btn sm ghost" @click="importTemplate" :disabled="!importTplId">导入</button>
      </div>
      <div v-for="(st,i) in form.steps" :key="i" class="card" style="padding:10px;margin-bottom:8px;background:var(--panel-2)">
        <div class="row" style="margin-bottom:6px">
          <input v-model="st.name" placeholder="步骤名称" style="flex:1" />
          <button class="btn sm ghost" @click="moveStep(i,-1)">↑</button>
          <button class="btn sm ghost" @click="moveStep(i,1)">↓</button>
          <button class="btn sm danger" @click="delStep(i)">×</button>
        </div>
        <textarea v-model="st.command" placeholder="shell 命令" style="min-height:48px"></textarea>
      </div>
      <button class="btn sm ghost" @click="addStep">+ 添加步骤</button>

      <h4>环境变量</h4>
      <div v-for="(e,i) in form.env" :key="i" class="row" style="margin-bottom:6px">
        <input v-model="e.key" placeholder="KEY" style="flex:1" />
        <input v-model="e.value" placeholder="VALUE" style="flex:2" />
        <button class="btn sm danger" @click="delEnv(i)">×</button>
      </div>
      <button class="btn sm ghost" @click="addEnv">+ 添加变量</button>

      <div class="row" style="justify-content:flex-end;margin-top:20px">
        <button class="btn ghost" @click="showModal=false">取消</button>
        <button class="btn" @click="save">保存</button>
      </div>
    </div>
  </div>
</template>
