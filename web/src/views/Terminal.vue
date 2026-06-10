<script setup>
import { ref, computed, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import { api } from '../api.js'
import { termState, openSession, closeSession, fitSession, activeSession } from '../terminal.js'

const servers = ref([])
const pick = ref('')
const error = ref('')
const mount = ref(null)

const sessions = computed(() => termState.sessions)
const activeId = computed(() => termState.activeId)

async function loadServers() {
  try { servers.value = await api.get('/api/servers') } catch (e) { error.value = e.message }
}

function newTerminal() {
  const srv = servers.value.find((s) => s.id === pick.value)
  if (!srv) return
  openSession(srv)
  pick.value = ''
  attach()
}

function selectTab(id) { termState.activeId = id; attach() }
function close(id) { closeSession(id); attach() }

// 把当前激活会话的常驻 xterm 元素挂到可见容器；切页/切标签都复用同一元素。
function attach() {
  nextTick(() => {
    const m = mount.value
    if (!m) return
    m.innerHTML = ''
    const s = activeSession()
    if (s) {
      m.appendChild(s.el)
      fitSession(s)
      s.term.focus()
    }
  })
}

function onResize() { fitSession(activeSession()) }

watch(activeId, attach)
onMounted(() => { loadServers(); attach(); window.addEventListener('resize', onResize) })
onBeforeUnmount(() => window.removeEventListener('resize', onResize))
</script>

<template>
  <div class="row between">
    <h1 class="page-title">终端</h1>
    <div class="row" style="gap:8px">
      <select v-model="pick" style="width:200px">
        <option value="">选择服务器…</option>
        <option v-for="s in servers" :key="s.id" :value="s.id">{{ s.name }}（{{ s.host }}）</option>
      </select>
      <button class="btn" :disabled="!pick" @click="newTerminal">+ 新建终端</button>
    </div>
  </div>
  <p v-if="error" class="error">{{ error }}</p>

  <div class="card" style="padding:0;overflow:hidden">
    <!-- 标签栏 -->
    <div class="term-tabs">
      <div v-for="s in sessions" :key="s.id"
           class="term-tab" :class="{ active: s.id===activeId }" @click="selectTab(s.id)">
        <span class="dot" :class="{ on: s.connected }"></span>
        {{ s.serverName }}
        <span class="x" @click.stop="close(s.id)">✕</span>
      </div>
      <div v-if="!sessions.length" class="term-empty">还没有终端会话，选择服务器后点「新建终端」。可同时连接多台，切换页面不会断开。</div>
    </div>
    <!-- 终端挂载区（常驻 xterm 元素挂到这里）-->
    <div ref="mount" class="term-mount" :style="{ display: sessions.length ? 'block' : 'none' }"></div>
  </div>
</template>

<style scoped>
.term-tabs { display: flex; align-items: center; gap: 4px; padding: 8px 8px 0; background: var(--panel-2); border-bottom: 1px solid var(--border); flex-wrap: wrap; }
.term-tab { display: flex; align-items: center; gap: 8px; padding: 8px 12px; border-radius: 8px 8px 0 0; cursor: pointer; color: var(--muted); font-size: 13px; }
.term-tab:hover { background: rgba(0,0,0,.03); }
.term-tab.active { background: #fff; color: var(--text); border: 1px solid var(--border); border-bottom: 1px solid #fff; margin-bottom: -1px; }
.term-tab .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--muted); }
.term-tab .dot.on { background: var(--green); }
.term-tab .x { color: var(--muted); font-size: 11px; padding: 2px 4px; border-radius: 4px; }
.term-tab .x:hover { background: rgba(229,72,77,.15); color: var(--red); }
.term-empty { padding: 12px; color: var(--muted); font-size: 13px; }
.term-mount { height: calc(100vh - 220px); min-height: 360px; padding: 8px 10px; background: #fff; }
</style>
