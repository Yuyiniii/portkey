<script setup>
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { openSession } from '../terminal.js'

const route = useRoute()
const router = useRouter()
const id = route.params.id
const server = ref(null)
const error = ref('')
const deployKey = ref('')
async function loadDeployKey() {
  error.value = ''
  try {
    const r = await api.post(`/api/servers/${id}/deploy-key`)
    deployKey.value = r.public_key
  } catch (e) { error.value = e.message }
}
function copyDeployKey() { navigator.clipboard.writeText(deployKey.value); alert('已复制') }

async function load() {
  const list = await api.get('/api/servers')
  server.value = list.find(s => s.id === id)
}
onMounted(load)

function memGB(mb) {
  const n = parseInt(mb, 10)
  return isNaN(n) ? (mb || '—') : (n / 1024).toFixed(1) + ' GB'
}

// 在全局终端页打开该服务器的会话（切页不断开、可多开）。
function openTerminal() {
  if (!server.value) return
  openSession(server.value)
  router.push('/terminal')
}
</script>

<template>
  <router-link to="/servers" class="muted">← 返回服务器列表</router-link>
  <p v-if="error" class="error">{{ error }}</p>
  <div v-if="server">
    <div class="row between">
      <h1 class="page-title">{{ server.name }}</h1>
      <button class="btn" @click="openTerminal">打开终端</button>
    </div>

    <div class="grid" style="grid-template-columns:1fr 1fr">
      <div class="card">
        <h3 style="margin-top:0">基本信息</h3>
        <p>地址：{{ server.user }}@{{ server.host }}:{{ server.port }}</p>
        <p>认证方式：{{ server.auth === 'password' ? '账号密码' : 'SSH 密钥' }}</p>
        <p>env_source：<code>{{ server.env_source || '未设置' }}</code></p>
      </div>
      <div class="card">
        <h3 style="margin-top:0">硬件 / 环境</h3>
        <template v-if="server.hardware">
          <p>CPU {{ server.hardware.cpu }} 核 · 内存 {{ memGB(server.hardware.memory) }}</p>
          <p>磁盘 {{ server.hardware.disk }} · {{ server.hardware.os }}</p>
          <p>
            <span v-for="(v,k) in server.hardware.tools" :key="k" class="tag" style="margin-right:4px">{{ k }}: {{ v }}</span>
          </p>
        </template>
        <p v-else class="muted">尚未采集，请在列表页点击「测试连接」。</p>
      </div>
    </div>

    <div class="card" style="margin-top:20px">
      <h3 style="margin-top:0">Web 终端</h3>
      <p class="muted">点击右上角「打开终端」在终端页连接本服务器。终端支持多标签同时连接多台服务器，切换页面也不会断开，只有手动关闭会话或关闭网页时才结束。</p>
    </div>

    <div class="card" style="margin-top:20px">
      <h3 style="margin-top:0">部署公钥（私有仓库 SSH 认证）</h3>
      <p class="muted">将此公钥添加到 GitHub / GitLab / Gitee 的 Deploy Key 设置，本服务器即可拉取 ssh 地址的私有仓库。首次点击会在服务器上自动生成密钥对（如已存在则直接读取）。</p>
      <button class="btn ghost" @click="loadDeployKey">生成 / 查看公钥</button>
      <div v-if="deployKey" class="row" style="margin-top:10px">
        <input :value="deployKey" readonly />
        <button class="btn" @click="copyDeployKey">复制</button>
      </div>
    </div>
  </div>
</template>
