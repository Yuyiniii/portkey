<script setup>
import { ref, onMounted } from 'vue'
import { api } from '../api.js'
import router from '../router.js'

const settings = ref(null)
const password = ref('')
const error = ref('')
const ok = ref('')
const importing = ref(false)
const fileInput = ref(null)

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

// 导出备份：fetch 拿 zip，按响应头文件名触发下载。
async function exportBackup() {
  error.value = ''; ok.value = ''
  try {
    const res = await fetch('/api/backup/export', { credentials: 'same-origin' })
    if (res.status === 401) { router.push('/login'); return }
    if (!res.ok) throw new Error('导出失败')
    const blob = await res.blob()
    const cd = res.headers.get('Content-Disposition') || ''
    const m = cd.match(/filename="?([^"]+)"?/)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = m ? m[1] : 'portkey-backup.zip'
    a.click()
    URL.revokeObjectURL(url)
    ok.value = '备份已下载（含 SSH 私钥，请妥善保管）'
  } catch (e) { error.value = e.message }
}

// 导入备份：确认后 multipart 上传，覆盖当前配置。
async function importBackup(e) {
  const f = e.target.files[0]
  if (!f) return
  if (!confirm('导入将覆盖当前的服务器 / 仓库 / 项目 / 模板配置与 SSH 密钥，确定继续？')) {
    e.target.value = ''
    return
  }
  error.value = ''; ok.value = ''; importing.value = true
  try {
    const fd = new FormData()
    fd.append('file', f)
    const res = await fetch('/api/backup/import', { method: 'POST', body: fd, credentials: 'same-origin' })
    if (res.status === 401) { router.push('/login'); return }
    const data = await res.json()
    if (!res.ok) throw new Error(data.error || '导入失败')
    ok.value = `导入成功：服务器 ${data.servers} · 仓库 ${data.repos} · 项目 ${data.projects} · 模板 ${data.templates} · 密钥 ${data.keys}`
  } catch (err) {
    error.value = err.message
  } finally {
    importing.value = false
    e.target.value = ''
  }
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

  <div class="card" style="max-width:480px;margin-top:20px">
    <label>数据备份</label>
    <p class="muted" style="margin-top:4px">
      导出 = 打包全部服务器 / 仓库 / 项目 / 模板配置与 SSH 私钥（不含部署日志）。
      在新实例「导入」即可迁移；导入会<strong>覆盖</strong>当前同名配置。
    </p>
    <div style="display:flex;gap:12px;margin-top:14px;align-items:center">
      <button class="btn" @click="exportBackup">导出备份</button>
      <button class="btn" :disabled="importing" @click="fileInput.click()">
        {{ importing ? '导入中…' : '导入备份' }}
      </button>
      <input ref="fileInput" type="file" accept=".zip" style="display:none" @change="importBackup" />
    </div>
    <p class="muted" style="margin-top:10px">⚠ 备份含密钥明文，请妥善保管下载的文件。</p>
  </div>
</template>
