<script setup>
import { ref, onMounted, computed } from 'vue'
import { api } from '../api.js'

const templates = ref([])
const error = ref('')
const showModal = ref(false)
const editing = ref(null)

const blank = () => ({ name: '', category: '部署/通用', variables: [], steps: [{ name: '', command: '' }] })
const form = ref(blank())

const grouped = computed(() => {
  const g = {}
  for (const t of templates.value) { (g[t.category] ||= []).push(t) }
  return g
})

async function load() {
  try { templates.value = await api.get('/api/templates') } catch (e) { error.value = e.message }
}
onMounted(load)

function openCreate() { editing.value = null; form.value = blank(); showModal.value = true }
function openEdit(t) { editing.value = t.id; form.value = { ...t, variables: [...(t.variables||[])], steps: [...(t.steps||[])] }; showModal.value = true }
function addStep() { form.value.steps.push({ name: '', command: '' }) }
function delStep(i) { form.value.steps.splice(i, 1) }

async function save() {
  try {
    const payload = { ...form.value }
    if (typeof payload.variables === 'string') payload.variables = payload.variables.split(',').map(s=>s.trim()).filter(Boolean)
    if (editing.value) await api.put(`/api/templates/${editing.value}`, payload)
    else await api.post('/api/templates', payload)
    showModal.value = false; await load()
  } catch (e) { error.value = e.message }
}
async function remove(t) {
  if (!confirm(`删除模板 ${t.name}？`)) return
  try { await api.del(`/api/templates/${t.id}`); await load() }
  catch (e) { error.value = e.message }
}
</script>

<template>
  <div class="row between">
    <h1 class="page-title">模板库</h1>
    <button class="btn" @click="openCreate">+ 新建模板</button>
  </div>
  <p v-if="error" class="error">{{ error }}</p>

  <template v-for="(list, cat) in grouped" :key="cat">
    <div class="group-head">{{ cat }} <span class="count">{{ list.length }}</span></div>
    <div class="card-grid">
      <div class="item-card" v-for="t in list" :key="t.id">
        <div class="ic-head">
          <span class="ic-title">{{ t.name }}</span>
          <span v-if="t.builtin" class="tag">内置</span>
        </div>
        <div class="ic-meta">
          {{ (t.steps||[]).length }} 个步骤<br />
          变量：{{ (t.variables||[]).join(', ') || '无' }}
        </div>
        <div class="ic-actions" v-if="!t.builtin">
          <button class="btn sm ghost" @click="openEdit(t)">编辑</button>
          <button class="btn sm danger" @click="remove(t)">删除</button>
        </div>
        <div class="ic-actions" v-else>
          <span class="muted" style="font-size:12px">内置模板不可修改</span>
        </div>
      </div>
    </div>
  </template>

  <div v-if="showModal" class="modal-backdrop" @click.self="showModal=false">
    <div class="modal">
      <h3 style="margin-top:0">{{ editing ? '编辑模板' : '新建模板' }}</h3>
      <label>名称</label><input v-model="form.name" />
      <label>分类</label><input v-model="form.category" placeholder="部署/前端" />
      <label>变量（逗号分隔，步骤中以双花括号包裹引用，如 service_name）</label>
      <input :value="Array.isArray(form.variables)?form.variables.join(', '):form.variables" @input="form.variables=$event.target.value" />
      <h4>步骤</h4>
      <div v-for="(st,i) in form.steps" :key="i" class="card" style="padding:10px;margin-bottom:8px;background:var(--panel-2)">
        <div class="row" style="margin-bottom:6px">
          <input v-model="st.name" placeholder="步骤名称" style="flex:1" />
          <button class="btn sm danger" @click="delStep(i)">×</button>
        </div>
        <textarea v-model="st.command" placeholder="shell 命令"></textarea>
      </div>
      <button class="btn sm ghost" @click="addStep">+ 添加步骤</button>
      <div class="row" style="justify-content:flex-end;margin-top:20px">
        <button class="btn ghost" @click="showModal=false">取消</button>
        <button class="btn" @click="save">保存</button>
      </div>
    </div>
  </div>
</template>
