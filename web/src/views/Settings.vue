<script setup>
import { ref, onMounted } from 'vue'
import { api } from '../api.js'

const settings = ref(null)
const password = ref('')
const error = ref('')
const ok = ref('')

async function load() {
  try { settings.value = await api.get('/api/settings') } catch (e) { error.value = e.message }
}
onMounted(load)

async function save() {
  error.value = ''; ok.value = ''
  try {
    const payload = {
      log_keep_days: Number(settings.value.log_keep_days),
      log_keep_count: Number(settings.value.log_keep_count),
    }
    if (password.value) payload.password = password.value
    const r = await api.put('/api/settings', payload)
    ok.value = r.note || '已保存'
    password.value = ''
  } catch (e) { error.value = e.message }
}
</script>

<template>
  <h1 class="page-title">系统设置</h1>
  <p v-if="error" class="error">{{ error }}</p>
  <p v-if="ok" style="color:var(--green)">{{ ok }}</p>

  <div v-if="settings" class="card" style="max-width:480px">
    <label>修改登录密码（留空则不变）</label>
    <input type="password" v-model="password" placeholder="新密码" />

    <label>日志保留天数（0 = 不清理）</label>
    <input v-model="settings.log_keep_days" />

    <label>每项目最多保留日志条数</label>
    <input v-model="settings.log_keep_count" />

    <p class="muted" style="margin-top:12px">端口 {{ settings.port }} · 数据目录 {{ settings.data_dir }} · 默认超时 {{ settings.default_timeout }}s（端口/目录需重启生效）</p>

    <button class="btn" style="margin-top:16px" @click="save">保存</button>
  </div>
</template>
