<script setup>
import { ref, computed, onMounted } from 'vue'
import { api } from '../api.js'

const repos = ref([])
const error = ref('')
const showModal = ref(false)
const editing = ref(null)

const blank = () => ({ name: '', platform: 'github', url: '', auth: 'ssh', key: '', token: '', branch: 'main', group: '' })
const form = ref(blank())

const grouped = computed(() => {
  const g = {}
  for (const r of repos.value) (g[r.group || '未分组'] ||= []).push(r)
  return g
})

async function load() {
  try { repos.value = await api.get('/api/repos') } catch (e) { error.value = e.message }
}
onMounted(load)

function openCreate() { editing.value = null; form.value = blank(); showModal.value = true }
function openEdit(r) { editing.value = r.id; form.value = { ...r }; showModal.value = true }

async function save() {
  try {
    if (editing.value) await api.put(`/api/repos/${editing.value}`, form.value)
    else await api.post('/api/repos', form.value)
    showModal.value = false; await load()
  } catch (e) { error.value = e.message }
}
async function remove(r) {
  if (!confirm(`删除仓库 ${r.name}？`)) return
  await api.del(`/api/repos/${r.id}`); await load()
}
async function test(r) {
  error.value = ''
  try { const res = await api.post(`/api/repos/${r.id}/test`); alert(res.message || '连接正常') }
  catch (e) { error.value = e.message }
}
</script>

<template>
  <div class="row between">
    <h1 class="page-title">仓库管理</h1>
    <button class="btn" @click="openCreate">+ 添加仓库</button>
  </div>
  <p v-if="error" class="error">{{ error }}</p>

  <template v-for="(list, gname) in grouped" :key="gname">
    <div class="group-head">{{ gname }} <span class="count">{{ list.length }}</span></div>
    <div class="card-grid">
      <div class="item-card" v-for="r in list" :key="r.id">
        <div class="ic-head">
          <span class="ic-title">{{ r.name }}</span>
          <span class="tag">{{ r.platform }}</span>
        </div>
        <div class="ic-meta">
          {{ r.url }}<br />
          分支 {{ r.branch }} · 关联 {{ r.project_count }} 个项目
        </div>
        <div class="ic-actions">
          <button class="btn sm ghost" @click="test(r)">测试</button>
          <button class="btn sm ghost" @click="openEdit(r)">编辑</button>
          <button class="btn sm danger" @click="remove(r)">删除</button>
        </div>
      </div>
    </div>
  </template>
  <div v-if="!repos.length" class="empty">暂无仓库</div>

  <div v-if="showModal" class="modal-backdrop" @click.self="showModal=false">
    <div class="modal">
      <h3 style="margin-top:0">{{ editing ? '编辑仓库' : '添加仓库' }}</h3>
      <label>名称</label><input v-model="form.name" />
      <label>分组（留空归入「未分组」）</label><input v-model="form.group" list="repo-groups" placeholder="如 前端 / 后端" />
      <datalist id="repo-groups"><option v-for="g in Object.keys(grouped)" :key="g" :value="g==='未分组'?'':g" /></datalist>
      <label>平台</label>
      <select v-model="form.platform">
        <option value="github">GitHub</option>
        <option value="gitlab">GitLab</option>
        <option value="gitea">Gitea</option>
        <option value="gitee">Gitee</option>
      </select>
      <label>仓库地址</label><input v-model="form.url" placeholder="git@github.com:user/repo.git" />
      <label>认证方式</label>
      <select v-model="form.auth"><option value="ssh">SSH 密钥</option><option value="token">Access Token</option></select>
      <p v-if="form.auth==='ssh'" class="muted" style="margin:8px 0 0">
        SSH 认证使用目标服务器自身的部署密钥：到「服务器详情 → 部署公钥」生成并添加到 git 平台的 Deploy Key。
      </p>
      <label v-if="form.auth==='token'">Token</label>
      <input v-if="form.auth==='token'" v-model="form.token" />
      <label>默认分支</label><input v-model="form.branch" />
      <div class="row" style="justify-content:flex-end;margin-top:20px">
        <button class="btn ghost" @click="showModal=false">取消</button>
        <button class="btn" @click="save">保存</button>
      </div>
    </div>
  </div>
</template>
