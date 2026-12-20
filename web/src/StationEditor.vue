<script setup>
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import {
  AlertTriangle,
  BatteryCharging,
  Building2,
  Cable,
  Check,
  ChevronRight,
  Clock3,
  Info,
  PlugZap,
  Plus,
  RadioTower,
  Sun,
  Trash2,
  X,
  Zap,
} from 'lucide-vue-next'

const props = defineProps({
  station: { type: Object, required: true },
  creating: Boolean,
  busy: Boolean,
  error: String,
  tab: { type: String, default: 'basic' },
  unitId: String,
})
const emit = defineEmits(['save', 'close'])
const tabs = [
  ['basic', '基础信息', Building2],
  ['units', '单元与设备', Cable],
  ['plan', '运行计划', Clock3],
  ['mqtt', 'MQTT 上报', RadioTower],
]
const meters = { vt: '站点VT', pcc: 'PCC电表', line: '进线', site: '场站' }
const types = {
  ems: 'EMS',
  ac: '空调',
  light: '照明',
  loadMeter: '负荷电表',
  inverter: '光伏逆变器',
  charger: '充电桩',
}
const unitTypes = {
  storage: {
    name: '储能',
    icon: BatteryCharging,
    plan: '充放电',
    hint: '未排时段保持待机。',
    device: { kind: 'ems', ratedKw: 100, capacityKwh: 200, initialSoc: 50 },
  },
  load: {
    name: '负荷',
    icon: Zap,
    plan: '用电',
    hint: '不设置计划时按额定功率全天用电，有计划时仅在所设时段用电。',
    device: { kind: 'ac', ratedKw: 5 },
  },
  pv: {
    name: '光伏',
    icon: Sun,
    plan: '光伏发电',
    hint: '按逆变器合计发电功率填写，未排时段不发电。',
    device: { kind: 'inverter', ratedKw: 50 },
  },
  charger: {
    name: '充电桩',
    icon: PlugZap,
    plan: '充电桩用电',
    hint: '充电桩仅模拟用电，不向电网放电。未排时段保持待机。',
    device: { kind: 'charger', ratedKw: 60 },
  },
}
const copy = (value) => JSON.parse(JSON.stringify(value))
const dialog = ref()
const panel = ref()
const active = ref(props.tab)
const message = ref(props.error)
const meterOpen = ref(false)
const draft = reactive(copy(props.station))
const broker = draft.broker
draft.meters ||= []
draft.units ||= []
for (const u of draft.units) {
  u.plan ||= []
  if (u.kind !== 'storage') continue
  for (const p of u.plan) {
    p.mode = p.power < 0 ? 'charge' : 'discharge'
    p.power = Math.abs(p.power)
  }
}
const selected = ref(
  Math.max(
    0,
    draft.units.findIndex((u) => u.id === props.unitId),
  ),
)
const unit = computed(() => draft.units[selected.value])
const unitType = computed(() => unitTypes[unit.value.kind])
const page = ref(0)
const pageSize = 8
const pageStart = computed(() => page.value * pageSize)
const count = ref(unit.value?.devices.length || 1)
const pages = computed(() => Math.ceil(unit.value.devices.length / pageSize))
const visibleDevices = computed(() => unit.value.devices.slice(pageStart.value, pageStart.value + pageSize))
const storage = computed(() => unit.value?.kind === 'storage')
const charger = computed(() => unit.value?.kind === 'charger')
const capacity = (d) =>
  d.kind === 'charger' && (d.capacityKwh == null || d.capacityKwh === '') ? 0 : d.capacityKwh
const matches = computed(() => {
  const [first, ...others] = unit.value.devices
  return others.filter(
    (d) =>
      d.kind === first.kind &&
      (d.ratedKw !== first.ratedKw || ((storage.value || charger.value) && capacity(d) !== capacity(first))),
  )
})
function copyRatings() {
  const first = unit.value.devices[0]
  for (const d of matches.value) {
    d.ratedKw = first.ratedKw
    if (storage.value || charger.value) d.capacityKwh = first.capacityKwh
  }
}
const power = (u) => u.devices.reduce((s, d) => s + Number(d.ratedKw), 0)
const installed = computed(() => Number(power(unit.value).toFixed(6)))
const deviceCount = computed(() =>
  draft.units.reduce((n, u) => n + u.devices.length + Number(!!u.feeder), draft.meters.length),
)
const simulatedCount = computed(
  () => deviceCount.value - (draft.gridDisabled ? draft.meters.filter((m) => m.kind === 'line').length : 0),
)
const sameBroker = computed(
  () => broker.url === props.station.broker.url && broker.username === props.station.broker.username,
)
const topic = computed(
  () => '/' + draft.siteId + '/' + (draft.gatewayId || '{gatewayId}') + '/v2/report/publish',
)
const hasMeter = (kind) => draft.meters.find((m) => m.kind === kind)
function identity() {
  const device = (d) => d && [d.id, d.kind, d.ratedKw, capacity(d), d.initialSoc, d.share]
  return JSON.stringify([
    draft.siteId,
    !!draft.gridDisabled,
    draft.meters.map(device),
    draft.units.map((u) => [u.id, u.kind, u.minSoc, u.maxSoc, u.devices.map(device), device(u.feeder)]),
  ])
}
const initialShape = identity()
const resets = computed(() => !props.creating && identity() !== initialShape)
onMounted(() => dialog.value.showModal())
watch(
  () => props.error,
  (value) => {
    message.value = value
  },
)
watch(
  () => draft.siteId,
  (value) => {
    if (hasMeter('site')) hasMeter('site').id = value
  },
)
watch(
  () => draft.name,
  (value) => {
    if (hasMeter('site')) hasMeter('site').name = value
  },
)
watch(
  unit,
  () => {
    count.value = unit.value?.devices.length || 1
    page.value = 0
  },
  { flush: 'sync' },
)

function goTo(tab, index = selected.value) {
  active.value = tab
  selected.value = index
  message.value = ''
  panel.value.scrollTop = 0
}

function id() {
  const chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'
  return Array.from(crypto.getRandomValues(new Uint8Array(8)), (n) => chars[n % chars.length]).join('')
}

function addLine() {
  const n = draft.meters.filter((m) => m.kind === 'line').length + 1
  draft.meters.push({ kind: 'line', id: id(), name: '进线_' + n, share: 1 })
}

function feeder(kind) {
  if (kind !== 'storage' && kind !== 'load') return null
  return kind === 'storage'
    ? { id: id(), name: '储能馈线', kind: 'storageMeter' }
    : { id: id(), name: '负荷电表', kind: 'loadMeter' }
}

function addDevice() {
  count.value = unit.value.devices.length + 1
  resizeDevices()
}
function removePeriod(index) {
  unit.value.plan.splice(index, 1)
  message.value = ''
}
function resizeDevices() {
  const list = unit.value.devices
  const last = list.at(-1) || unitType.value.device
  if (count.value < list.length) list.splice(count.value)
  while (list.length < count.value) {
    list.push({ ...last, id: id(), name: types[last.kind] + '_' + (list.length + 1) })
  }
  page.value = pages.value - 1
}

function removeDevice(index) {
  unit.value.devices.splice(index, 1)
  count.value = unit.value.devices.length
  page.value = Math.min(page.value, pages.value - 1)
}

function changeKind(d, index, kind) {
  if (d.name.startsWith(types[d.kind] + '_')) d.name = types[kind] + '_' + (index + 1)
  d.kind = kind
}

function addUnit(kind) {
  const n = draft.units.filter((u) => u.kind === kind).length + 1
  draft.units.push({
    id: id(),
    name: unitTypes[kind].name + '单元_' + n,
    kind,
    devices: [],
    feeder: deviceCount.value < 999 ? feeder(kind) : null,
    ...(kind === 'storage' && { minSoc: 10, maxSoc: 90 }),
    plan: [],
  })
  goTo('units', draft.units.length - 1)
  count.value = 1
  resizeDevices()
}

function removeUnit() {
  draft.units.splice(selected.value, 1)
  selected.value = Math.max(0, selected.value - 1)
}

function minutes(value, end = false) {
  if (end && value === '24:00') return 1440
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(value)) return NaN
  return Number(value.slice(0, 2)) * 60 + Number(value.slice(3))
}

function hhmm(min) {
  return String(Math.floor(min / 60)).padStart(2, '0') + ':' + String(min % 60).padStart(2, '0')
}

function segments(plan) {
  return plan
    .flatMap((p) => {
      const start = minutes(p.start),
        end = minutes(p.end, true)
      if (start < end) return [{ start, end, p }]
      if (end < start)
        return [
          { start, end: 1440, p },
          { start: 0, end, p },
        ]
      return []
    })
    .filter((s) => s.end > s.start)
    .sort((a, b) => a.start - b.start)
}

function planIssue(u) {
  for (const p of u.plan) {
    if (![minutes(p.start), minutes(p.end, true)].every(Number.isFinite))
      return '时间请按 08:30 的格式填写，结束时间最晚可为 24:00'
    if (p.start === p.end) return '开始和结束时间不能相同，全天请填 00:00 至 24:00'
    if (!Number.isFinite(p.power) || p.power < 0 || p.power > power(u) + 1e-9)
      return '计划功率应在 0 和单元额定功率之间'
  }
  if (segments(u.plan).some((s, i, a) => i && s.start < a[i - 1].end)) return '时段存在重叠，请检查跨日部分'
  return ''
}

function addPeriod() {
  const u = unit.value
  let start = !u.plan.length && (u.kind === 'pv' || u.kind === 'charger') ? 8 * 60 : 0
  let end = 1440
  for (const s of segments(u.plan)) {
    if (s.start > start) {
      end = s.start
      break
    }
    start = Math.max(start, s.end)
  }
  if (start === 1440) {
    message.value = '已覆盖全天，请先缩短已有时段'
    return
  }
  message.value = ''
  u.plan.push({
    start: hhmm(start),
    end: hhmm(Math.min(end, start + 120)),
    ...(storage.value && { mode: u.plan.at(-1)?.mode !== 'charge' ? 'charge' : 'discharge' }),
    power: installed.value,
  })
  nextTick(() => (panel.value.scrollTop = panel.value.scrollHeight))
}

function validate() {
  const valid = (v) => typeof v === 'string' && /^[\w-]{1,64}$/.test(v)
  const validRating = (v) => Number.isFinite(v) && v >= 1e-6 && v <= 1e9
  if (!draft.name?.trim()) return ['basic', '请填写场站名称']
  if (!valid(draft.siteId) || (draft.gatewayId && !valid(draft.gatewayId)))
    return ['basic', '站点和网关 ID 仅支持 1–64 位英文字母、数字、下划线或短横线']
  const ids = new Set()
  function check(d) {
    if (!d.name?.trim()) return '请填写名称'
    if (!valid(d.id)) return d.name + ' 的 ID 仅支持 1–64 位英文字母、数字、下划线或短横线'
    if (ids.has(d.id)) return 'ID 重复，请修改 ' + d.id
    ids.add(d.id)
  }
  for (const m of draft.meters) {
    const error =
      check(m) ||
      (m.kind === 'line' &&
        m.share !== '' &&
        m.share != null &&
        !validRating(m.share) &&
        '进线权重应在 0.000001 至 10 亿之间')
    if (error) {
      meterOpen.value = true
      return ['basic', error]
    }
  }
  if (!draft.units.length || draft.units.length > 100) return ['units', '请添加 1 至 100 个单元']
  if (deviceCount.value > 1000) return ['units', '全站最多允许 1000 台设备，包括馈线和进线']
  for (const [i, u] of draft.units.entries()) {
    const error = check(u) || (u.feeder && check(u.feeder))
    if (error) return ['units', error, i]
    if ((u.kind === 'pv' || u.kind === 'charger') && u.feeder)
      return ['units', u.name + ' 不支持配置馈线或电表', i]
    if (
      u.kind === 'storage' &&
      (!Number.isFinite(u.minSoc) ||
        !Number.isFinite(u.maxSoc) ||
        u.minSoc < 0 ||
        u.minSoc >= u.maxSoc ||
        u.maxSoc > 100)
    )
      return ['plan', 'SOC 需满足 0% ≤ 下限 < 上限 ≤ 100%', i]
    if (!u.devices.length || u.devices.length > 200) return ['units', '每个单元应有 1 至 200 台设备', i]
    for (const [n, d] of u.devices.entries()) {
      const error = check(d)
      if (error) return ['units', error, i, n]
      if (u.kind !== 'load' && d.kind !== unitTypes[u.kind].device.kind)
        return ['units', d.name + ' 与单元类型不匹配', i, n]
      if (!validRating(d.ratedKw) || (u.kind === 'storage' && !validRating(d.capacityKwh)))
        return ['units', d.name + ' 的额定参数应在 0.000001 至 10 亿之间', i, n]
      if (u.kind === 'charger' && capacity(d) !== 0 && !validRating(capacity(d)))
        return ['units', d.name + ' 的车辆容量请留空、填 0 或填入 0.000001 至 10 亿之间的数值（kWh）', i, n]
      if (
        u.kind === 'storage' &&
        (!Number.isFinite(d.initialSoc) || d.initialSoc < u.minSoc || d.initialSoc > u.maxSoc)
      )
        return ['units', d.name + ' 的初始 SOC 需在 ' + u.minSoc + '% 至 ' + u.maxSoc + '% 之间', i, n]
    }
    if (u.plan.length > 96) return ['plan', '每天最多可设置 96 个时段', i]
    const issue = planIssue(u)
    if (issue) return ['plan', issue, i]
  }
  if (broker.enabled && !draft.gatewayId) return ['mqtt', '启用 MQTT 上报前请填写网关 ID']
  if ((broker.enabled || broker.url) && !/^(tcp|ssl):\/\/([\w.-]+|\[[0-9a-fA-F:]+\]):\d+$/.test(broker.url))
    return ['mqtt', '请填写完整的 Broker 地址，例如 ssl://mqtt.example.com:8883']
  if (!Number.isInteger(broker.interval) || broker.interval < 1 || broker.interval > 3600)
    return ['mqtt', '上报间隔请填写 1–3600 之间的整数']
  if (broker.hasPassword && !sameBroker.value && !broker.password)
    return ['mqtt', '连接信息已变化，请重新输入密码或清除已保存密码']
  if (broker.password && !broker.username?.trim()) return ['mqtt', '使用密码时请填写用户名']
}

function save() {
  if (unit.value && count.value !== unit.value.devices.length) {
    goTo('units')
    message.value = '设备数量有变更，请先应用数量或恢复原值'
    return
  }
  const error = validate()
  if (error) {
    goTo(error[0], error[2])
    if (error[3] !== undefined) {
      page.value = Math.floor(error[3] / pageSize)
      nextTick(() => panel.value.querySelector('.device-heading')?.scrollIntoView({ block: 'start' }))
    }
    message.value = error[1]
    return
  }
  const result = copy(draft)
  for (const meter of result.meters) {
    if (meter.share === '') delete meter.share
  }
  for (const u of result.units) {
    if (u.kind === 'charger') {
      for (const device of u.devices) device.capacityKwh = capacity(device)
    }
    u.plan = u.plan.map(({ start, end, mode, power }) => ({
      start,
      end,
      power: u.kind === 'storage' && mode === 'charge' ? -power : power,
    }))
  }
  message.value = ''
  emit('save', result)
}
</script>

<template>
  <dialog ref="dialog" class="editor" aria-labelledby="editor-title" @cancel.prevent="!busy && emit('close')">
    <div class="head">
      <h2 id="editor-title">{{ creating ? '新建场站' : '场站配置' }}</h2>
      <span v-if="!creating" class="ellipsis">{{ station.name }}</span>
      <button class="icon" :disabled="busy" aria-label="关闭" @click="emit('close')"><X /></button>
    </div>
    <div class="tabs">
      <button
        v-for="[key, label, icon] of tabs"
        :key="key"
        :class="{ active: active === key }"
        :aria-pressed="active === key"
        @click="goTo(key)"
      >
        <component :is="icon" />{{ label }}
      </button>
    </div>
    <div ref="panel" class="content" @input="message = ''">
      <template v-if="active === 'basic'">
        <h3>场站信息</h3>
        <div class="fields">
          <label class="wide">场站名称<input v-model.trim="draft.name" placeholder="请输入场站名称" /></label>
          <label>站点 ID<input v-model.trim="draft.siteId" class="code" maxlength="64" /></label>
          <label
            >网关 ID<input
              v-model.trim="draft.gatewayId"
              class="code"
              maxlength="64"
              placeholder="启用 MQTT 上报时必填"
          /></label>
        </div>
        <p>站点和网关 ID 用于生成 MQTT 主题。对接平台时，请与实际台账保持一致。</p>
        <div class="summary">
          <div v-for="(spec, kind) in unitTypes" :key="kind" :class="kind">
            <component :is="spec.icon" />{{ spec.name }}单元
            <b>{{ draft.units.filter((u) => u.kind === kind).length }}</b>
          </div>
          <span>仿真 {{ simulatedCount }} 台设备</span>
          <button class="link" @click="goTo('units')">配置设备<ChevronRight /></button>
        </div>
        <label class="inline enable">
          <input
            type="checkbox"
            :checked="!draft.gridDisabled"
            @change="draft.gridDisabled = !$event.target.checked"
          />
          启用电网仿真
        </label>
        <p>电网功率 = 负荷 + 充电桩用电 + 储能充电 − 光伏发电 − 储能放电。正值为购电，负值为上网。</p>
        <p v-if="draft.gridDisabled" class="grid-off">
          已关闭电网仿真。保留进线台账，停止进线计算和上报，其他设备照常仿真。
        </p>
        <button class="meter-toggle" :aria-expanded="meterOpen" @click="meterOpen = !meterOpen">
          <ChevronRight :class="{ open: meterOpen }" />进线台账
          <span>已配置 {{ draft.meters.length }} 台</span>
        </button>
        <div v-if="meterOpen" class="meter-list">
          <div v-if="draft.meters.length" class="meter-row">
            <span>类型</span><span>设备名称</span><span>设备 ID</span><span>权重</span><span />
          </div>
          <div v-for="(m, i) in draft.meters" :key="i" class="meter-row">
            <span>{{ meters[m.kind] }}</span>
            <input
              v-model.trim="m.name"
              :aria-label="meters[m.kind] + '名称'"
              :disabled="m.kind === 'site'"
            />
            <input
              v-model.trim="m.id"
              :aria-label="meters[m.kind] + ' ID'"
              class="code"
              :disabled="m.kind === 'site'"
            />
            <input
              v-if="m.kind === 'line'"
              v-model.number="m.share"
              type="number"
              placeholder="1"
              step="any"
              min="0"
              :aria-label="m.name + ' 权重'"
            />
            <span v-else>—</span>
            <button class="icon danger" :aria-label="'移除 ' + m.name" @click="draft.meters.splice(i, 1)">
              <Trash2 />
            </button>
          </div>
          <div class="row additions">
            <button :disabled="deviceCount >= 1000" @click="addLine"><Plus />添加进线</button>
          </div>
          <p>多路进线按权重比例分配电网功率和电量，权重默认是 1。</p>
        </div>
      </template>

      <template v-else-if="active === 'units' || active === 'plan'">
        <div class="row select-row">
          <select v-if="unit" v-model="selected" aria-label="当前单元">
            <option v-for="(u, index) in draft.units" :key="index" :value="index">
              {{ u.name }} · {{ u.devices.length }} 台 · {{ Number(power(u).toFixed(6)) }} kW
            </option>
          </select>
          <template v-if="active === 'units' || !unit">
            <button
              v-for="(spec, kind) in unitTypes"
              :key="kind"
              :disabled="draft.units.length >= 100 || deviceCount >= 1000"
              @click="addUnit(kind)"
            >
              <Plus />{{ spec.name }}单元
            </button>
          </template>
          <button v-else class="link" @click="goTo('units')">管理设备<ChevronRight /></button>
        </div>
        <p v-if="!unit">添加单元后，即可配置设备与运行计划。</p>
        <template v-else-if="active === 'units'">
          <div class="row">
            <h3>{{ unitType.name }}单元</h3>
            <button class="link danger" @click="removeUnit"><Trash2 />移除单元</button>
          </div>
          <div class="fields">
            <label>单元名称<input v-model.trim="unit.name" /></label>
            <label>单元 ID<input v-model.trim="unit.id" class="code" /></label>
            <label v-if="storage || unit.kind === 'load'" class="wide inline"
              ><input
                type="checkbox"
                :checked="!!unit.feeder"
                @change="unit.feeder = unit.feeder ? null : feeder(unit.kind)"
              />
              上报{{ storage ? '储能馈线' : '负荷电表'
              }}<span>汇总单元内全部设备{{ storage ? '，放电为正、充电为负' : '' }}</span>
            </label>
            <template v-if="unit.feeder && (storage || unit.kind === 'load')">
              <label>{{ storage ? '馈线' : '电表' }}名称<input v-model.trim="unit.feeder.name" /></label>
              <label
                >{{ storage ? '馈线' : '电表' }}设备 ID<input v-model.trim="unit.feeder.id" class="code"
              /></label>
            </template>
          </div>
          <div class="row device-heading">
            <h3>
              设备清单 <span>{{ unit.devices.length }} 台</span>
            </h3>
            <button class="link" @click="goTo('plan')">配置运行计划<ChevronRight /></button>
          </div>
          <div class="row additions">
            <label class="inline"
              >设备数量<input v-model.number="count" type="number" min="1" max="200" />台</label
            >
            <button
              :disabled="
                !Number.isInteger(count) ||
                count < 1 ||
                count > 200 ||
                deviceCount - unit.devices.length + count > 1000 ||
                count === unit.devices.length
              "
              :class="{ danger: count < unit.devices.length }"
              @click="resizeDevices"
            >
              {{
                count > 0 && count < unit.devices.length
                  ? '移除末尾 ' + (unit.devices.length - count) + ' 台'
                  : '应用数量'
              }}
            </button>
            <span>新增设备沿用末台参数，自动分配 ID</span>
            <select v-if="pages > 1" v-model="page" aria-label="设备分页">
              <option v-for="n in pages" :key="n" :value="n - 1">
                第 {{ (n - 1) * pageSize + 1 }}–{{ Math.min(n * pageSize, unit.devices.length) }} 台
              </option>
            </select>
          </div>
          <div class="table-scroll">
            <div class="table" :class="{ storage }">
              <span>设备名称</span><span>设备 ID</span><span v-if="!storage && !charger">设备类型</span
              ><span>额定功率 kW</span>
              <template v-if="storage"><span>容量 kWh</span><span>初始 SOC %</span></template>
              <span v-else-if="charger">车辆容量 kWh</span>
              <span />
              <template v-for="(d, index) in visibleDevices" :key="pageStart + index">
                <input v-model.trim="d.name" :aria-label="'设备名称 ' + (pageStart + index + 1)" />
                <input v-model.trim="d.id" :aria-label="d.name + ' ID'" class="code" />
                <select
                  v-if="unit.kind === 'load'"
                  :value="d.kind"
                  :aria-label="d.name + ' 类型'"
                  @change="changeKind(d, pageStart + index, $event.target.value)"
                >
                  <option v-for="kind in ['ac', 'light', 'loadMeter']" :key="kind" :value="kind">
                    {{ types[kind] }}
                  </option>
                </select>
                <span v-else-if="!storage && !charger">{{ types[d.kind] }}</span>
                <input
                  v-model.number="d.ratedKw"
                  type="number"
                  step="any"
                  min="0"
                  :aria-label="d.name + ' 额定功率'"
                />
                <template v-if="storage || charger">
                  <input
                    v-model.number="d.capacityKwh"
                    type="number"
                    step="any"
                    min="0"
                    :placeholder="charger ? '可选' : ''"
                    :aria-label="d.name + (charger ? ' 车辆容量' : ' 容量')"
                  />
                  <input
                    v-if="storage"
                    v-model.number="d.initialSoc"
                    type="number"
                    step="any"
                    :min="unit.minSoc"
                    :max="unit.maxSoc"
                    :aria-label="d.name + ' 初始 SOC'"
                  />
                </template>
                <button
                  class="icon danger"
                  :aria-label="'移除 ' + d.name"
                  :disabled="unit.devices.length <= 1"
                  @click="removeDevice(pageStart + index)"
                >
                  <Trash2 />
                </button>
              </template>
            </div>
          </div>
          <p v-if="charger">
            车辆容量指每辆车的电池容量。留空或填 0 时不模拟车辆 SOC。填入正值后，每辆车从 20% 充到
            95%，下一辆车立即接替，直至计划结束。
          </p>
          <button v-if="!page && matches.length" class="link" @click="copyRatings">
            将首台额定功率{{ storage || charger ? '和容量' : '' }}应用到其余 {{ matches.length }} 台{{
              types[unit.devices[0].kind]
            }}
          </button>
          <button
            class="add-period"
            :disabled="unit.devices.length >= 200 || deviceCount >= 1000"
            @click="addDevice"
          >
            <Plus />添加设备
          </button>
        </template>

        <template v-else>
          <div v-if="storage" class="fields limits">
            <label
              >SOC 下限（%）<input v-model.number="unit.minSoc" type="number" step="any" min="0" max="100"
            /></label>
            <label
              >SOC 上限（%）<input v-model.number="unit.maxSoc" type="number" step="any" min="0" max="100"
            /></label>
            <p class="wide">设备达到上限后停止充电，达到下限后停止放电。初始 SOC 在设备清单中设置。</p>
          </div>
          <div class="row">
            <h3>每日{{ unitType.plan }}计划</h3>
            <span>北京时间 · 单元额定功率 {{ installed }} kW</span>
          </div>
          <div class="timeline" aria-hidden="true">
            <i
              v-for="(s, i) in segments(unit.plan)"
              :key="i"
              :class="storage ? s.p.mode : unit.kind"
              :style="{ left: s.start / 14.4 + '%', width: (s.end - s.start) / 14.4 + '%' }"
            />
          </div>
          <div class="times">
            <span v-for="t in ['00', '04', '08', '12', '16', '20', '24']" :key="t">{{ t }}:00</span>
          </div>
          <div class="table-scroll">
            <div v-if="unit.plan.length" class="table plan" :class="{ storage }">
              <span>开始时间</span><span>结束时间</span><span v-if="storage">方向</span
              ><span>单元功率 kW</span><span />
              <template v-for="(p, i) in unit.plan" :key="i">
                <input
                  v-model.trim="p.start"
                  maxlength="5"
                  placeholder="00:00"
                  :aria-label="'开始时间 ' + (i + 1)"
                />
                <input
                  v-model.trim="p.end"
                  maxlength="5"
                  placeholder="24:00"
                  :aria-label="'结束时间 ' + (i + 1)"
                />
                <select v-if="storage" v-model="p.mode" :class="p.mode" :aria-label="'方向 ' + (i + 1)">
                  <option value="charge">充电</option>
                  <option value="discharge">放电</option>
                </select>
                <input
                  v-model.number="p.power"
                  type="number"
                  min="0"
                  :max="installed"
                  step="any"
                  :aria-label="'单元功率 ' + (i + 1)"
                />
                <button class="icon danger" :aria-label="'移除时段 ' + (i + 1)" @click="removePeriod(i)">
                  <Trash2 />
                </button>
              </template>
            </div>
          </div>
          <button class="add-period" :disabled="unit.plan.length >= 96" @click="addPeriod">
            <Plus />添加时段
          </button>
          <p v-if="planIssue(unit)" class="issue">{{ planIssue(unit) }}</p>
          <p>结束时间早于开始时间时跨至次日。{{ unitType.hint }}</p>
        </template>
      </template>

      <template v-else>
        <label class="inline enable"><input v-model="broker.enabled" type="checkbox" />启用 MQTT 上报</label>
        <p>仅在启动仿真后向远端发送数据。开启时请使用实时模式（1×）和当前时间。</p>
        <div class="fields">
          <label class="wide"
            >Broker 地址<input
              v-model.trim="broker.url"
              class="code"
              placeholder="ssl://mqtt.example.com:8883"
              autocomplete="off"
          /></label>
          <p class="wide">支持 ssl:// 和 tcp://，远程连接建议使用 SSL 加密。</p>
          <label>用户名<input v-model="broker.username" autocomplete="off" placeholder="可选" /></label>
          <label
            >密码<input
              v-model="broker.password"
              type="password"
              autocomplete="new-password"
              :placeholder="
                broker.hasPassword ? (sameBroker ? '留空沿用已保存密码' : '请输入新密码') : '可选'
              "
          /></label>
          <label v-if="station.broker.hasPassword && !broker.password" class="inline wide">
            <input
              type="checkbox"
              :checked="!broker.hasPassword"
              @change="broker.hasPassword = !$event.target.checked"
            />
            清除已保存密码
          </label>
          <label
            >网关 ID<input
              v-model.trim="draft.gatewayId"
              class="code"
              maxlength="64"
              placeholder="从网关规约参数获取"
          /></label>
          <label
            >上报间隔（秒）<input v-model.number="broker.interval" type="number" min="1" max="3600"
          /></label>
          <label class="wide"
            >发布主题<code>{{ topic }}</code></label
          >
        </div>
        <div v-if="broker.enabled" class="notice">
          <AlertTriangle />请确认网关 ID 和目标环境，避免仿真数据写入正在运行的真实场站。
        </div>
      </template>
    </div>
    <div class="foot">
      <div v-if="message" role="alert" class="issue"><AlertTriangle />{{ message }}</div>
      <div v-else-if="resets" class="warn"><Info />本次变更将重置 SOC 和累计电量</div>
      <div v-else />
      <button :disabled="busy" @click="emit('close')">取消</button>
      <button class="save" :disabled="busy" @click="save">
        <Check />{{ busy ? '保存中…' : creating ? '创建场站' : '保存配置' }}
      </button>
    </div>
  </dialog>
</template>

<style scoped>
.editor {
  --accent: var(--primary, #1677ff);
  --quiet: var(--muted, #6a7c93);
  --edge: var(--line, #e3eaf3);
  --ink: var(--text, #182c49);
  width: min(788px, 96vw);
  height: min(756px, 94dvh);
  max-width: none;
  max-height: none;
  padding: 0;
  margin: auto;
  border: 0;
  border-radius: 12px;
  box-shadow: 0 24px 100px #0e243737;
  color: var(--ink);
  background: #fff;
  font-size: 14px;
  line-height: 1.5;
  overflow: hidden;
}
.editor[open] {
  display: flex;
  flex-direction: column;
}
.editor::backdrop {
  background: rgba(16, 38, 65, 0.42);
}
.editor * {
  box-sizing: border-box;
}
.editor svg {
  width: 16px;
  height: 16px;
  flex: none;
}
.editor h2,
.editor h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}
.editor h2 {
  font-size: 19px;
  flex: none;
}
.editor p {
  margin: 9px 0 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--quiet);
}
.editor span {
  font-size: 13px;
  color: var(--quiet);
  font-weight: 400;
}
.editor button,
.editor input,
.editor select,
.editor code {
  height: 36px;
  min-width: 0;
  border: 1px solid #d7e0ec;
  border-radius: 6px;
  font: inherit;
  color: var(--ink);
  background: #fff;
  padding: 0 10px;
  transition:
    border-color 0.15s,
    color 0.15s,
    background-color 0.15s;
}
.editor button,
.editor select {
  cursor: pointer;
}
.editor button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  white-space: nowrap;
  font-size: 14px;
  padding: 0 14px;
}
.editor button:not(:disabled):hover {
  color: var(--accent);
  border-color: var(--accent);
  background: #f6faff;
}
.editor .icon,
.editor .link {
  padding: 0;
  border: none;
  background: transparent;
  color: var(--accent);
}
.editor .icon {
  width: 32px;
  height: 32px;
  flex: none;
  color: var(--quiet);
}
.editor .danger:not(:disabled):hover {
  color: #df4352;
  background: #fff4f5;
}
.editor .link.danger {
  color: #cc4754;
}
.editor button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.editor label {
  display: grid;
  min-width: 0;
  gap: 6px;
  font-size: 14px;
}
.editor input,
.editor select {
  width: 100%;
}
.editor input:disabled {
  background: #f3f6fa;
  color: var(--quiet);
}
.editor input::placeholder {
  color: #94a4b9;
}
.editor input:focus,
.editor select:focus,
.editor button:focus-visible {
  border-color: var(--accent);
  outline: none;
  box-shadow: 0 0 0 3px #1677ff20;
}
.editor input[type='checkbox'] {
  padding: 0;
  margin: 0;
  width: 16px;
  height: 16px;
  accent-color: var(--accent);
  cursor: pointer;
}
.editor .code,
.editor code {
  font-family: Consolas, monospace;
}
.editor code {
  background: #f5f8fc;
  display: block;
  height: auto;
  overflow-wrap: anywhere;
  padding: 9px 12px;
  border-color: var(--edge);
}
.head,
.foot,
.row,
.tabs,
.summary,
.summary div,
.editor .inline {
  display: flex;
  align-items: center;
  gap: 10px;
}
.head {
  padding: 18px 24px 7px;
}
.head .icon {
  margin-left: auto;
}
.head svg {
  width: 20px;
  height: 20px;
}
.ellipsis {
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
}
.tabs {
  padding: 0 26px;
  border-bottom: 1px solid var(--edge);
  gap: 28px;
}
.tabs button {
  height: 46px;
  border: none;
  border-bottom: 2px solid transparent;
  border-radius: 0;
  padding: 0 3px;
  color: var(--quiet);
}
.tabs .active {
  color: var(--accent);
  border-color: var(--accent);
  font-weight: 600;
}
.content {
  padding: 22px 28px 32px;
  flex: 1;
  overflow: auto;
  overscroll-behavior: contain;
}
.fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  margin-top: 16px;
}
.fields p {
  margin: -7px 0 0;
}
.wide {
  grid-column: 1 / -1;
}
.summary {
  background: #f4f8ff;
  padding: 14px 16px;
  border-radius: 8px;
  gap: 14px;
  flex-wrap: wrap;
  margin: 18px 0;
}
.summary div {
  gap: 6px;
}
.summary .link {
  margin-left: auto;
}
.summary svg,
.summary b {
  color: var(--accent);
}
.summary b {
  font-size: 18px;
}
.summary .load > * {
  color: #0a9c80;
}
.summary .pv > * {
  color: #c47e08;
}
.summary .charger > * {
  color: #8055c8;
}
.editor .grid-off {
  color: #ac620b;
}
.editor .meter-toggle {
  margin-top: 12px;
  border: none;
  padding: 0;
  font-weight: 600;
  font-size: 15px;
}
.meter-toggle span {
  margin-left: 6px;
}
.open {
  transform: rotate(90deg);
}
.meter-list {
  overflow-x: auto;
}
.meter-row {
  display: grid;
  align-items: center;
  min-width: 425px;
  grid-template-columns: 65px 1fr 1fr 80px 32px;
  gap: 10px;
  margin-top: 8px;
}
.row {
  justify-content: space-between;
  flex-wrap: wrap;
}
.select-row {
  margin: 0 0 16px;
}
.select-row button {
  padding-inline: 9px;
}
.select-row select {
  flex: 1;
  min-width: 180px;
  font-weight: 500;
  color: var(--accent);
  border-color: #bed8ff;
  background: #f6faff;
}
.device-heading {
  margin: 22px 0 8px;
  padding-top: 14px;
  border-top: 1px solid var(--edge);
}
.device-heading span {
  margin-left: 6px;
}
.table-scroll {
  overflow-x: auto;
}
.table {
  min-width: 550px;
  display: grid;
  align-items: center;
  gap: 8px;
  grid-template-columns: 1.4fr 1.1fr 1fr 1fr 32px;
  padding: 3px;
}
.table.storage {
  grid-template-columns: 1.45fr 1.15fr 1fr 1fr 1fr 32px;
  min-width: 598px;
}
.table input,
.table select {
  padding: 0 8px;
}
.table input[type='number'] {
  font-variant-numeric: tabular-nums;
}
.additions {
  margin: 12px 0;
  justify-content: flex-start;
}
.additions input {
  width: 75px;
}
.additions select {
  width: auto;
  margin-left: auto;
}
.limits {
  margin: 22px 0;
  border-bottom: 1px solid var(--edge);
  padding-bottom: 20px;
}
.timeline {
  position: relative;
  background: #eef2f7;
  border-radius: 4px;
  height: 15px;
  margin-top: 18px;
  overflow: hidden;
}
.timeline i {
  position: absolute;
  height: 100%;
  background: var(--accent);
  border-right: 1px solid #fff;
}
.timeline i.charge {
  background: #159e87;
}
.timeline i.discharge {
  background: #ed9a32;
}
.timeline i.pv {
  background: #efac21;
}
.timeline i.charger {
  background: #8055c8;
}
.times {
  display: flex;
  justify-content: space-between;
  margin: 5px 0 18px;
}
.times span {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.table.plan {
  grid-template-columns: 1fr 1fr 1.2fr 32px;
  min-width: 330px;
}
.table.plan.storage {
  grid-template-columns: 1fr 1fr 1fr 1.2fr 32px;
  min-width: 400px;
}
.plan select.charge {
  color: #0d947b;
}
.plan select.discharge {
  color: #ca7100;
}
.editor .add-period {
  margin-top: 10px;
  border-style: dashed;
  width: 100%;
  color: var(--accent);
}
.editor .enable {
  font-weight: 600;
  font-size: 15px;
}
.notice {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 22px;
  padding: 12px;
  border-radius: 6px;
  background: #fff8ef;
  color: #ad640d;
  font-size: 13px;
}
.foot {
  border-top: 1px solid var(--edge);
  padding: 14px 24px;
}
.foot > div {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.editor .issue {
  color: #d43b4b;
}
.warn {
  color: #ac620b;
}
.editor .save {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}
.editor .save:not(:disabled):hover {
  color: #fff;
  background: #0968e4;
}
@media (max-width: 620px) {
  .editor {
    width: 100vw;
    height: 100dvh;
    border-radius: 0;
  }
  .head {
    padding: 12px 14px 4px;
  }
  .content {
    padding: 16px;
  }
  .tabs {
    padding: 0 10px;
    justify-content: space-between;
    gap: 0;
  }
  .tabs button {
    font-size: 13px;
  }
  .tabs svg {
    display: none;
  }
  .fields {
    gap: 12px;
  }
  .summary {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px 12px;
    padding: 10px;
  }
  .select-row select {
    flex-basis: 100%;
  }
  .select-row button:not(.link) {
    flex: 1 0 42%;
  }
  .foot {
    flex-wrap: wrap;
    padding: 10px 14px;
    justify-content: flex-end;
  }
  .foot > div:not(:empty) {
    flex-basis: 100%;
  }
}
</style>
