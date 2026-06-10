<script setup>
import { ref, computed, onMounted } from 'vue'
import { api } from '../api.js'

const servers = ref([])
const error = ref('')
const showModal = ref(false)
const editing = ref(null)
const testing = ref('')

const blank = () => ({ name: '', host: '', port: 22, user: 'root', auth: 'password', password: '', key: '', key_content: '', env_source: '~/.bashrc', tags: [], group: '' })
const form = ref(blank())
const notice = ref('')

// 按分组聚合；未填分组归入「未分组」。
const grouped = computed(() => {
  const g = {}
  for (const s of servers.value) (g[s.group || '未分组'] ||= []).push(s)
  return g
})

// 内存 MB → GB（保留 1 位小数）。
function memGB(mb) {
  const n = parseInt(mb, 10)
  if (isNaN(n)) return mb || '—'
  return (n / 1024).toFixed(1) + ' GB'
}
// 检测到的运行时（node/java/go），带版本。
function runtimes(hw) {
  const out = []
  for (const k of ['node', 'java', 'go']) {
    const v = hw.tools && hw.tools[k]
    if (v && v !== 'none') out.push(`${k} ${v}`)
  }
  return out.join(' · ')
}
// 已安装的版本管理工具。
function managers(hw) {
  const out = []
  for (const k of ['nvm', 'sdkman', 'gvm', 'pyenv']) {
    if (hw.tools && hw.tools[k] === 'installed') out.push(k)
  }
  return out.join(' · ')
}
// Docker 版本（未安装返回空）。
function docker(hw) {
  const v = hw.tools && hw.tools.docker
  return v && v !== 'none' ? 'Docker ' + v : ''
}

async function load() {
  try { servers.value = await api.get('/api/servers') }
  catch (e) { error.value = e.message }
}
onMounted(load)

function openCreate() { editing.value = null; form.value = blank(); showModal.value = true }
function openEdit(s) {
  editing.value = s.id
  form.value = { ...s, auth: s.auth || 'key', password: '', key_content: '', tags: s.tags || [] }
  showModal.value = true
}

async function save() {
  try {
    const payload = { ...form.value, port: Number(form.value.port) }
    if (typeof payload.tags === 'string') payload.tags = payload.tags.split(',').map(t => t.trim()).filter(Boolean)
    if (editing.value) await api.put(`/api/servers/${editing.value}`, payload)
    else await api.post('/api/servers', payload)
    showModal.value = false
    await load()
  } catch (e) { error.value = e.message }
}

async function remove(s) {
  if (!confirm(`删除服务器 ${s.name}？`)) return
  await api.del(`/api/servers/${s.id}`)
  await load()
}

async function test(s) {
  testing.value = s.id
  error.value = ''
  notice.value = ''
  try {
    const r = await api.post(`/api/servers/${s.id}/test`)
    if (r.key_saved) notice.value = `${s.name}: 连接成功，已自动生成并保存密钥，后续免密连接`
    await load()
  } catch (e) { error.value = `${s.name}: ${e.message}` }
  finally { testing.value = '' }
}
</script>

<template>
  <div class="row between">
    <h1 class="page-title">服务器管理</h1>
    <button class="btn" @click="openCreate">+ 添加服务器</button>
  </div>
  <p v-if="error" class="error">{{ error }}</p>
  <p v-if="notice" style="color:var(--green)">{{ notice }}</p>

  <template v-for="(list, gname) in grouped" :key="gname">
    <div class="group-head">{{ gname }} <span class="count">{{ list.length }}</span></div>
    <div class="card-grid">
      <div class="item-card" v-for="s in list" :key="s.id">
        <div>
          <div class="ic-head">
            <router-link class="ic-title" :to="`/servers/${s.id}`">{{ s.name }}</router-link>
            <span class="tag">{{ s.auth==='password' ? '密码' : '密钥' }}</span>
          </div>
          <div class="ic-sub">{{ s.user }}@{{ s.host || '未填主机' }}:{{ s.port }}</div>
        </div>

        <div class="ic-specs" v-if="s.hardware">
          <div class="spec"><span class="k">CPU</span><span class="v">{{ s.hardware.cpu }} 核</span></div>
          <div class="spec"><span class="k">内存</span><span class="v">{{ memGB(s.hardware.memory) }}</span></div>
          <div class="spec" v-if="s.hardware.disk"><span class="k">磁盘</span><span class="v">{{ s.hardware.disk }}（已用/总量）</span></div>
          <div class="spec"><span class="k">系统</span><span class="v">{{ s.hardware.os }}</span></div>
          <div class="spec" v-if="runtimes(s.hardware)"><span class="k">运行时</span><span class="v">{{ runtimes(s.hardware) }}</span></div>
          <div class="spec" v-if="docker(s.hardware)"><span class="k">容器</span><span class="v">{{ docker(s.hardware) }}</span></div>
          <div class="spec" v-if="managers(s.hardware)"><span class="k">工具</span><span class="v">{{ managers(s.hardware) }}</span></div>
        </div>
        <div class="ic-specs" v-else>
          <div class="spec muted"><span class="k">硬件</span><span class="v">未采集，点「测试连接」获取</span></div>
        </div>
        <div class="ic-meta" v-if="s.env_source">env_source：<code>{{ s.env_source }}</code></div>

        <div class="ic-tags" v-if="s.tags && s.tags.length">
          <span class="tag" v-for="t in s.tags" :key="t">{{ t }}</span>
        </div>

        <div class="ic-actions">
          <button class="btn sm" :disabled="testing===s.id" @click="test(s)">{{ testing===s.id?'测试中…':'测试连接' }}</button>
          <button class="btn sm ghost" @click="openEdit(s)">编辑</button>
          <button class="btn sm ghost" @click="remove(s)" style="margin-left:auto;color:var(--red)">删除</button>
        </div>
      </div>
    </div>
  </template>
  <div v-if="!servers.length" class="empty">暂无服务器</div>

  <div v-if="showModal" class="modal-backdrop" @click.self="showModal=false">
    <div class="modal">
      <h3 style="margin-top:0">{{ editing ? '编辑服务器' : '添加服务器' }}</h3>
      <label>名称</label><input v-model="form.name" />
      <label>分组（留空归入「未分组」）</label><input v-model="form.group" list="server-groups" placeholder="如 prod / test" />
      <datalist id="server-groups"><option v-for="g in Object.keys(grouped)" :key="g" :value="g==='未分组'?'':g" /></datalist>
      <div class="row">
        <div style="flex:2"><label>主机</label><input v-model="form.host" placeholder="1.2.3.4" /></div>
        <div style="flex:1"><label>端口</label><input v-model="form.port" /></div>
      </div>
      <label>用户</label><input v-model="form.user" />

      <label>认证方式</label>
      <select v-model="form.auth">
        <option value="password">账号密码（连接后自动保存密钥，转免密）</option>
        <option value="key">SSH 密钥</option>
      </select>

      <template v-if="form.auth==='password'">
        <label>密码</label><input type="password" v-model="form.password" placeholder="SSH 登录密码" />
        <p class="muted" style="font-size:12px;margin:6px 0 0">保存后点「测试连接」即用密码登录，成功后 Portkey 会自动生成密钥写入服务器并切换为免密，密码随即清除。</p>
      </template>
      <template v-else>
        <label>私钥路径（或下方粘贴内容）</label><input v-model="form.key" placeholder="/data/keys/prod.pem" />
        <label>粘贴私钥内容（可选）</label><textarea v-model="form.key_content" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"></textarea>
      </template>

      <label>env_source（解决非交互 PATH 问题）</label><input v-model="form.env_source" />
      <label>标签（逗号分隔）</label><input :value="Array.isArray(form.tags)?form.tags.join(', '):form.tags" @input="form.tags=$event.target.value" />
      <div class="row" style="justify-content:flex-end;margin-top:20px">
        <button class="btn ghost" @click="showModal=false">取消</button>
        <button class="btn" @click="save">保存</button>
      </div>
    </div>
  </div>
</template>
