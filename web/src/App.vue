<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import {
  LayoutDashboard,
  Network,
  Table2,
  CalendarClock,
  RadioTower,
  Settings2,
  Plus,
  ChevronDown,
  Building2,
  PanelLeft,
  Play,
  Pause,
  RotateCcw,
  Timer,
  ChevronsRight,
  Trash2,
  X,
  Wifi,
  WifiOff,
  Cable,
  Menu,
  Server,
} from 'lucide-vue-next'
import StationEditor from './StationEditor.vue'
import Overview from './Overview.vue'
import Devices from './Devices.vue'
import Plans from './Plans.vue'
import DeliveryPanel from './DeliveryPanel.vue'
import { bj, blank, groups } from './format.js'

const menu = [
  ['overview', '运行概览', LayoutDashboard],
  ['devices', '设备监控', Network],
  ['board', '全数看板', Table2],
  ['plans', '运行计划', CalendarClock],
  ['mqtt', 'MQTT 上报', RadioTower],
]
const tab = ref('overview'),
  folded = ref(false),
  mobile = ref(false),
  picker = ref(false),
  focus = ref('')
const list = ref([]),
  current = ref(''),
  view = ref(),
  forecast = ref([]),
  preview = ref(),
  busy = ref(false)
const editor = ref(null),
  error = ref(''),
  offline = ref(''),
  toast = ref(''),
  modal = ref(''),
  startAt = ref(''),
  step = ref(60)
const cfg = computed(() => view.value?.config),
  tree = computed(() => (view.value ? groups(view.value) : [])),
  count = computed(() => tree.value.reduce((s, v) => s + v.devices.length, 0))
let poll,
  notice,
  revision = 0,
  req = 0
const endpoint = () => '/api/stations/' + current.value
async function api(url, method = 'GET', data) {
  const res = await fetch(url, {
    method,
    body: data ? JSON.stringify(data) : undefined,
    headers: data ? { 'Content-Type': 'application/json' } : {},
  })
  if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || '请求失败 ' + res.status)
  return res.json()
}
function openReset() {
  startAt.value = ''
  modal.value = 'reset'
}
function notify(message) {
  toast.value = message
  clearTimeout(notice)
  notice = setTimeout(() => (toast.value = ''), 3800)
}
function navigate(key, id = '') {
  tab.value = key
  focus.value = id
  mobile.value = false
  picker.value = false
  window.scrollTo(0, 0)
}
async function related(force = false) {
  const url = endpoint(),
    id = current.value,
    seq = revision
  if (!id) return
  if (
    tab.value === 'overview' &&
    (force ||
      !forecast.value.length ||
      Math.abs(forecast.value[0].time - Date.parse(view.value.state.time)) >= 300000)
  ) {
    const data = await api(url + '/forecast')
    if (id === current.value && revision === seq) forecast.value = data
  }
  if (
    (tab.value === 'board' && (force || view.value.running || !preview.value)) ||
    (tab.value === 'mqtt' && (force || !preview.value))
  ) {
    const data = await api(url + '/preview')
    if (id === current.value && revision === seq) preview.value = data
  }
}
async function refresh(force = false) {
  if (!current.value || busy.value) return
  const n = ++req
  try {
    const fresh = await api(endpoint())
    if (n !== req || busy.value) return
    view.value = fresh
    offline.value = ''
    await related(force)
  } catch (e) {
    if (n === req) offline.value = '连接异常 · ' + e.message
  }
}
async function choose(id, initial) {
  req++
  revision++
  picker.value = false
  current.value = id
  view.value = initial
  preview.value = null
  forecast.value = []
  navigate('overview')
  if (id) {
    localStorage.setItem('mcgrid.site', id)
    if (initial) await related(true)
    else await refresh(true)
  }
}
async function init() {
  try {
    list.value = await api('/api/stations')
    offline.value = ''
    await choose(
      list.value.find((s) => s.siteId === localStorage.getItem('mcgrid.site'))?.siteId ||
        list.value[0]?.siteId ||
        '',
    )
  } catch (e) {
    offline.value = e.message
  }
}
function openEditor(section = 'basic', unitId = '', create = false) {
  mobile.value = false
  picker.value = false
  error.value = ''
  if (!create && view.value?.running) {
    notify('请先暂停当前场站，再修改配置')
    return
  }
  editor.value = { station: create ? blank() : cfg.value, creating: create, tab: section, unitId }
}
async function save(data) {
  busy.value = true
  error.value = ''
  req++
  try {
    const creating = editor.value.creating
    const fresh = await api(creating ? '/api/stations' : endpoint(), creating ? 'POST' : 'PUT', data)
    editor.value = null
    list.value = await api('/api/stations')
    await choose(data.siteId, fresh)
    notify(creating ? '场站已创建' : '配置已保存')
  } catch (e) {
    if (editor.value) error.value = e.message
    else notify(e.message)
  } finally {
    busy.value = false
  }
}
async function control(action, extra = {}) {
  if (busy.value) return
  if (action === 'start' && cfg.value.broker.enabled && modal.value !== 'send') {
    modal.value = 'send'
    return
  }
  req++
  revision++
  busy.value = true
  try {
    view.value = await api(endpoint() + '/control', 'POST', { action, ...extra })
    preview.value = null
    modal.value = ''
    await related(true)
  } catch (e) {
    notify(e.message)
  } finally {
    busy.value = false
  }
}
async function remove() {
  busy.value = true
  req++
  try {
    await api(endpoint(), 'DELETE')
    modal.value = ''
    busy.value = false
    await init()
    notify('场站已删除')
  } catch (e) {
    notify(e.message)
  } finally {
    busy.value = false
  }
}
async function restore() {
  try {
    const data = await api('/api/template')
    const fresh = await api('/api/stations', 'POST', data)
    list.value = await api('/api/stations')
    await choose(data.siteId, fresh)
  } catch (e) {
    notify(e.message)
  }
}
async function openPicker() {
  picker.value = !picker.value
  if (picker.value)
    try {
      list.value = await api('/api/stations')
    } catch (e) {
      notify(e.message)
    }
}
function key(e) {
  if (e.key === 'Escape') {
    modal.value = ''
    picker.value = false
    mobile.value = false
  }
}
watch(tab, () => {
  if (view.value) related(true).catch((e) => notify(e.message))
})
onMounted(async () => {
  document.addEventListener('keydown', key)
  await init()
  let waiting = false
  poll = setInterval(async () => {
    if (waiting || busy.value || document.hidden) return
    waiting = true
    try {
      await refresh()
    } finally {
      waiting = false
    }
  }, 1500)
})
onUnmounted(() => {
  clearInterval(poll)
  clearTimeout(notice)
  document.removeEventListener('keydown', key)
})
</script>
<template>
  <div class="shell" :class="{ folded, mobile }" @click="picker = false">
    <div v-if="mobile" class="veil" @click="mobile = false"></div>
    <aside class="rail">
      <div class="logo">
        <svg viewBox="0 0 48 48">
          <path d="M3 31 15 10l9 16 9-16 12 21h-9l-3-6-9 15-9-15-3 6Z" fill="#fff" />
          <path d="M2 34h10l-3 5H0Z" fill="#58efcf" />
        </svg>
        <div><strong>MCGrid</strong><small>微网仿真平台</small></div>
      </div>
      <div class="nav-group">场站仿真</div>
      <nav>
        <button
          v-for="[key, name, ic] in menu"
          :key="key"
          :title="name"
          :class="{ selected: tab === key }"
          @click="navigate(key)"
        >
          <component :is="ic" /><span>{{ name }}</span>
        </button>
      </nav>
      <div class="nav-group">管理</div>
      <nav>
        <button @click="openEditor()" :disabled="!view" title="场站配置">
          <Settings2 /><span>场站配置</span>
        </button>
        <button @click="openEditor('basic', '', true)" title="新建场站"><Plus /><span>新建场站</span></button>
      </nav>
      <div class="rail-foot">
        <Server /><span
          >仿真服务 <b>{{ offline ? '离线' : '在线' }}</b></span
        >
      </div>
    </aside>
    <section class="body">
      <header class="topbar">
        <button class="icon-btn desktop" title="折叠导航" @click="folded = !folded"><PanelLeft /></button>
        <button class="icon-btn mobile-only" title="导航菜单" @click="mobile = true"><Menu /></button>
        <div class="station-box" @click.stop>
          <button class="station" @click="openPicker">
            <Building2 /><strong>{{ cfg?.name || '选择场站' }}</strong
            ><ChevronDown />
          </button>
          <div class="pop" v-if="picker">
            <button
              v-for="s in list"
              :key="s.siteId"
              :class="{ chosen: s.siteId === current }"
              @click="choose(s.siteId)"
            >
              <span
                >{{ s.name }}<small>{{ s.siteId }}</small></span
              ><i v-if="s.running" class="dot live"></i>
            </button>
            <button v-if="!list.some((s) => s.siteId === 'TT3nQawN')" @click="restore">
              <RotateCcw />恢复宁家模板
            </button>
            <button @click="openEditor('basic', '', true)"><Plus />新建场站</button>
          </div>
        </div>
        <small v-if="cfg" class="id-tag">{{ cfg.siteId }}</small>
        <div class="spacer"></div>
        <template v-if="view">
          <button
            class="connection"
            @click="navigate('mqtt')"
            :class="{
              bad: view.delivery.lastError,
              liveText: cfg.broker.enabled && !view.delivery.lastError,
            }"
          >
            <component :is="cfg.broker.enabled ? Wifi : WifiOff" />{{
              !cfg.broker.enabled
                ? '本地仿真'
                : view.delivery.lastError
                  ? '上报异常'
                  : view.running
                    ? '上报中'
                    : '已配置 MQTT'
            }}
          </button>
          <button class="icon-btn" @click="openEditor()" title="场站配置"><Settings2 /></button>
          <button
            class="icon-btn del"
            @click="view.running ? notify('请先暂停仿真') : (modal = 'delete')"
            title="删除场站"
          >
            <Trash2 />
          </button>
        </template>
      </header>
      <main>
        <div class="error-line" v-if="offline || view?.warning">
          {{ offline || view.warning }} <button class="btn" @click="init">重新加载</button>
        </div>
        <template v-if="view">
          <div class="toolbar">
            <h1>{{ menu.find((m) => m[0] === tab)[1] }}</h1>
            <div class="tag" :class="{ green: view.running }">
              <i class="dot" :class="{ live: view.running }"></i>{{ view.running ? '运行中' : '已暂停' }}
            </div>
            <div class="spacer"></div>
            <div class="clock">
              <Timer /><span>{{ view.virtual ? '推演时间' : '仿真时间' }}</span
              ><b>{{ bj(view.state.time) }}</b>
            </div>
            <div class="controls">
              <select
                aria-label="仿真倍率"
                class="btn speed"
                :disabled="busy || cfg.broker.enabled"
                :value="view.speed"
                @change="control('speed', { speed: +$event.target.value })"
              >
                <option v-for="n in [1, 60, 600, 3600]" :value="n">{{ n }}×</option>
              </select>
              <button
                v-if="!cfg.broker.enabled"
                class="btn"
                @click="modal = 'step'"
                :disabled="view.running || busy"
                title="手动推进"
              >
                <ChevronsRight />推进
              </button>
              <button class="btn" :disabled="view.running || busy" @click="openReset" title="重置仿真">
                <RotateCcw />
              </button>
              <button class="btn primary" :disabled="busy" @click="control(view.running ? 'pause' : 'start')">
                <component :is="view.running ? Pause : Play" fill="currentColor" />{{
                  view.running ? '暂停仿真' : '启动仿真'
                }}
              </button>
            </div>
          </div>
          <Overview
            v-if="tab === 'overview'"
            :view="view"
            :tree="tree"
            :count="count"
            :points="forecast"
            @go="navigate"
            @edit="openEditor"
          />
          <Devices
            v-else-if="tab === 'devices' || tab === 'board'"
            :key="tab + current"
            :view="view"
            :tree="tree"
            :focus="focus"
            :report="preview?.report"
            :board="tab === 'board'"
            @go="navigate"
            @edit="openEditor"
          />
          <Plans v-else-if="tab === 'plans'" :view="view" @edit="openEditor" />
          <DeliveryPanel
            v-else-if="preview"
            :view="view"
            :report="preview.report"
            :topic="preview.topic"
            @refresh="related(true).catch((e) => notify(e.message))"
            @edit="openEditor('mqtt')"
          />
        </template>
        <div v-else-if="!current && !offline" class="card empty">
          <Cable />
          <h2>选择仿真起点</h2>
          <button class="btn" @click="restore">使用宁家模板</button>
          <button class="btn primary" @click="openEditor('basic', '', true)">新建场站</button>
        </div>
      </main>
    </section>
    <StationEditor
      v-if="editor"
      v-bind="editor"
      :busy="busy"
      :error="error"
      @save="save"
      @close="editor = null"
    />
    <div v-if="modal" class="dialog-back" @click.self="modal = ''">
      <section class="prompt" role="dialog" aria-modal="true">
        <button class="icon-btn" style="float: right" aria-label="关闭" @click="modal = ''"><X /></button>
        <h2>{{ { delete: '删除场站', reset: '重置仿真', step: '手动推进', send: '启动并上报' }[modal] }}</h2>
        <template v-if="modal === 'step'">
          <p>按运行计划推演，自动处理跨日和 SOC 触限。手动推进不会发送 MQTT 报文。</p>
          <label>推进时长（分钟）<input type="number" v-model.number="step" min="1" max="1440" /></label>
          <div class="actions">
            <button class="btn" v-for="m in [15, 60, 240, 1440]" @click="step = m">
              {{ m < 60 ? m + ' 分钟' : m / 60 + ' 小时' }}
            </button>
          </div>
        </template>
        <template v-else-if="modal === 'reset'">
          <p>恢复初始 SOC，清零累计电量和本次运行的上报统计。上报序号将保留。</p>
          <label v-if="!cfg.broker.enabled"
            >起点（北京时间，留空使用当前时间）<input type="time" v-model="startAt"
          /></label>
          <div class="actions" v-if="!cfg.broker.enabled">
            <button class="btn" @click="startAt = '00:00'">今日零点</button
            ><button class="btn" @click="startAt = ''">当前时间</button>
          </div>
        </template>
        <p v-else-if="modal === 'delete'">将删除「{{ cfg.name }}」的配置和运行记录，无法撤销。</p>
        <p v-else>
          将以站点 {{ cfg.siteId }}、网关 {{ cfg.gatewayId }} 向 {{ cfg.broker.url }} 每
          {{ cfg.broker.interval }} 秒发布
          {{ count }} 台设备的数据。请确认目标为授权测试环境，以免覆盖真实场站数据。
        </p>
        <footer class="actions">
          <button class="btn" @click="modal = ''">取消</button>
          <button
            class="btn primary"
            :class="{ danger: modal === 'delete' }"
            :disabled="busy"
            @click="
              modal === 'delete'
                ? remove()
                : modal === 'send'
                  ? control('start')
                  : modal === 'step'
                    ? control('step', { minutes: step })
                    : control('reset', { at: startAt })
            "
          >
            {{ { delete: '确认删除', reset: '重置', step: '确认推进', send: '确认启动并上报' }[modal] }}
          </button>
        </footer>
      </section>
    </div>
    <div class="toast" role="status" v-if="toast">{{ toast }}</div>
  </div>
</template>
