// 全局终端会话管理器。
//
// 关键点：会话（WebSocket + xterm 实例 + DOM 元素）都存在这个**模块级单例**里，
// 不绑定任何组件生命周期。因此用户切换页面（路由变化）时连接不会断开；
// 只有手动关闭会话、或浏览器关闭网页/网络断开时才结束。可同时连接多台服务器。
import { reactive, markRaw } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { wsURL } from './api.js'

export const termState = reactive({
  sessions: [], // { id, serverId, serverName, connected, term, fit, el, ws }
  activeId: null,
})

let seq = 0

const xtermTheme = {
  background: '#ffffff',
  foreground: '#1f2329',
  cursor: '#2f6fed',
  selectionBackground: '#cfe0ff',
  black: '#1f2329', red: '#e5484d', green: '#1a9f53', yellow: '#b07d00',
  blue: '#2f6fed', magenta: '#9333ea', cyan: '#0891b2', white: '#6b7280',
  brightBlack: '#8a8f99',
}

// openSession 为某服务器新建一个终端会话并立即连接。
export function openSession(server) {
  // 已有该服务器的会话则直接激活（也允许重复开，这里选择复用以免误开多个）。
  const id = 'term-' + ++seq

  const term = markRaw(new Terminal({
    fontSize: 13,
    fontFamily: '"SF Mono", Menlo, Consolas, monospace',
    cursorBlink: true,
    theme: xtermTheme,
    scrollback: 5000,
  }))
  const fit = markRaw(new FitAddon())
  term.loadAddon(fit)

  // 离屏 DOM：xterm 渲染到这个常驻元素，页面挂载时再把它挂到可见容器，
  // 这样切页/切标签都不丢内容。
  const el = markRaw(document.createElement('div'))
  el.style.width = '100%'
  el.style.height = '100%'
  term.open(el)

  const ws = new WebSocket(wsURL(`/ws/servers/${server.id}/terminal`))
  ws.binaryType = 'arraybuffer'

  const session = reactive({
    id, serverId: server.id, serverName: server.name,
    connected: false,
    term: markRaw(term), fit: markRaw(fit), el: markRaw(el), ws: markRaw(ws),
  })

  ws.onopen = () => { session.connected = true; fitSession(session) }
  ws.onmessage = (e) => { term.write(new Uint8Array(e.data)) }
  ws.onclose = () => {
    session.connected = false
    term.write('\r\n\x1b[31m[连接已断开]\x1b[0m\r\n')
  }
  ws.onerror = () => { term.write('\r\n\x1b[31m[连接错误]\x1b[0m\r\n') }

  // 键盘输入 → 二进制帧发送（区别于 resize 的文本控制帧）。
  term.onData((d) => {
    if (ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(d))
  })

  termState.sessions.push(session)
  termState.activeId = id
  return session
}

// fitSession 自适应尺寸并把新尺寸通知后端（文本控制帧）。
export function fitSession(s) {
  if (!s) return
  try {
    s.fit.fit()
    if (s.ws.readyState === WebSocket.OPEN) {
      s.ws.send(JSON.stringify({ type: 'resize', cols: s.term.cols, rows: s.term.rows }))
    }
  } catch (e) { /* 元素未挂载时忽略 */ }
}

export function closeSession(id) {
  const i = termState.sessions.findIndex((s) => s.id === id)
  if (i < 0) return
  const s = termState.sessions[i]
  try { s.ws.close() } catch (e) {}
  try { s.term.dispose() } catch (e) {}
  termState.sessions.splice(i, 1)
  if (termState.activeId === id) {
    termState.activeId = termState.sessions.length ? termState.sessions[Math.max(0, i - 1)].id : null
  }
}

export function activeSession() {
  return termState.sessions.find((s) => s.id === termState.activeId) || null
}
