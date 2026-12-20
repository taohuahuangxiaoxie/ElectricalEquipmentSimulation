<script setup>
import { ref, computed, watch } from 'vue'
import {
  Search,
  ChevronDown,
  ChevronRight,
  Settings2,
  ChevronLeft,
  BatteryCharging,
  Sun,
  Factory,
  PlugZap,
  UtilityPole,
  Network,
} from 'lucide-vue-next'
import { fmt, compact, kinds, bj, mode } from './format.js'
import { point } from './points.js'
const props = defineProps({ view: Object, tree: Array, focus: String, report: Object, board: Boolean })
const emit = defineEmits(['go', 'edit'])
const selected = ref(props.focus || props.tree[0].id),
  search = ref(''),
  query = ref(''),
  filter = ref('全部'),
  page = ref(1)
const current = computed(
  () =>
    props.tree.find((g) => g.id === selected.value || g.devices.some((d) => d.id === selected.value)) ||
    props.tree[0],
)
const device = computed(
  () => current.value.devices.find((d) => d.id === selected.value) || current.value.devices[0],
)
const match = (d, t) => [d.name, d.id].some((v) => v.toLowerCase().includes(t.trim().toLowerCase()))
const visible = computed(() =>
  props.tree
    .map((g) => ({
      ...g,
      devices: g.devices.filter((d) => match(g, search.value) || match(d, search.value)),
    }))
    .filter((g) => g.devices.length),
)
const rows = computed(() => current.value.devices.filter((d) => match(d, query.value)))
const points = computed(() =>
  (props.report?.device?.find((d) => d.id === device.value.id)?.vs || []).map((p) => ({
    ...p,
    ...point(p.m, device.value.kind),
  })),
)
const data = computed(() =>
  points.value.filter(
    (p) =>
      (filter.value === '全部' || p.signal === (filter.value === '数字量')) &&
      match({ name: p.name, id: p.m }, query.value),
  ),
)
const items = computed(() => (props.board ? data.value : rows.value))
const pages = computed(() => Math.max(1, Math.ceil(items.value.length / 12)))
const chunk = computed(() => items.value.slice((page.value - 1) * 12, page.value * 12))
const icon = { storage: BatteryCharging, load: Factory, line: UtilityPole, pv: Sun, charger: PlugZap }
watch([filter, query, selected], () => {
  page.value = 1
})
function choose(id) {
  selected.value = id
  query.value = ''
  filter.value = '全部'
}
</script>
<template>
  <div class="monitor">
    <section class="card tree">
      <div class="card-top">
        <h2>{{ board ? '选择设备' : '场站拓扑' }}</h2>
      </div>
      <label class="search"><Search /><input placeholder="搜索设备名称或 ID" v-model="search" /></label>
      <div class="branches">
        <div class="tree-root"><Network />{{ view.config.name }}</div>
        <div v-for="g in visible" :key="g.id">
          <button class="node" :class="{ active: !board && current.id === g.id }" @click="choose(g.id)">
            <component :is="current.id === g.id || search ? ChevronDown : ChevronRight" /><component
              :is="icon[g.kind]"
            />{{ g.name }}<small>{{ g.devices.length }}</small>
          </button>
          <template v-if="current.id === g.id || search">
            <button
              v-for="d in g.devices"
              :key="d.id"
              class="node leaf"
              :class="{ active: device.id === d.id && board }"
              @click="board ? choose(d.id) : emit('go', 'board', d.id)"
            >
              <span>{{ d.name }}</span
              ><i class="dot live"></i>
            </button>
          </template>
        </div>
        <p v-if="!visible.length" class="sub">未找到设备</p>
      </div>
    </section>
    <section class="card read-panel">
      <div class="card-top">
        <h2>{{ board ? device.name : current.name }}</h2>
        <span class="id-tag" v-if="board || current.id">{{ board ? device.id : current.id }}</span>
        <div class="spacer"></div>
        <button
          v-if="!board"
          class="link"
          @click="emit('edit', current.kind === 'line' ? 'basic' : 'units', current.id)"
        >
          <Settings2 />配置设备
        </button>
        <span v-else class="sub">{{ kinds[device.kind] }} · {{ points.length }} 个测点</span>
      </div>
      <div v-if="!board" class="mini-overview">
        <div>
          <small>有功功率 (kW)</small><b>{{ fmt(current.reading.power) }}</b>
        </div>
        <div v-if="current.kind === 'pv'">
          <small>累计发电 (kWh)</small><b>{{ fmt(current.reading.generation) }}</b>
        </div>
        <div v-else>
          <small>{{
            current.kind === 'storage'
              ? 'SOC (%)'
              : '累计' + (current.kind === 'line' ? '购电' : '用电') + ' (kWh)'
          }}</small
          ><b>{{ fmt(current.kind === 'storage' ? current.reading.soc : current.reading.usage) }}</b>
        </div>
        <div v-if="current.kind === 'line' || current.kind === 'storage'">
          <small>累计{{ current.kind === 'line' ? '上网' : '放电' }} (kWh)</small
          ><b>{{ fmt(current.reading.discharge) }}</b>
        </div>
        <div v-if="current.kind === 'storage'">
          <small>累计充电 (kWh)</small><b>{{ fmt(current.reading.charge) }}</b>
        </div>
        <div v-else-if="current.kind === 'pv'">
          <small>今日发电 (kWh)</small><b>{{ fmt(current.reading.dayGeneration) }}</b>
        </div>
        <div v-else-if="current.kind === 'charger'">
          <small>今日用电 (kWh)</small><b>{{ fmt(current.reading.dayUsage) }}</b>
        </div>
        <div v-else>
          <small>月最大需量 (kW)</small><b>{{ fmt(current.reading.monthMaxDemand) }}</b>
        </div>
      </div>
      <div class="tools">
        <div v-if="board" class="segmented">
          <button
            v-for="key in ['全部', '模拟量', '数字量']"
            :class="{ on: filter === key }"
            @click="filter = key"
          >
            {{ key }}
          </button>
        </div>
        <label class="search"
          ><Search /><input v-model="query" :placeholder="board ? '测点名称或编码' : '设备名称或 ID'"
        /></label>
        <div class="spacer"></div>
        <small>{{
          board && report ? '采集时间 ' + bj(report.time) : '仿真时间 ' + bj(view.state.time)
        }}</small>
      </div>
      <div class="scroll-x">
        <table v-if="board">
          <thead>
            <tr>
              <th>序号</th>
              <th>测点名称</th>
              <th>测点编码</th>
              <th>数值</th>
              <th>单位</th>
              <th>类型</th>
              <th>数据质量</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(p, i) in chunk" :key="p.m">
              <td>{{ (page - 1) * 12 + i + 1 }}</td>
              <td>{{ p.name }}</td>
              <td class="code">{{ p.m }}</td>
              <td>
                <strong>{{ p.q ? '—' : p.v }}</strong>
              </td>
              <td>{{ p.unit || '—' }}</td>
              <td>{{ p.signal ? '遥信' : '遥测' }}</td>
              <td><span class="tag green" v-if="!p.q">正常数据</span><span v-else>无有效数据</span></td>
            </tr>
          </tbody>
        </table>
        <table v-else>
          <thead>
            <tr>
              <th>设备名称</th>
              <th>实例 ID</th>
              <th>设备类型</th>
              <th>状态</th>
              <th>功率 (kW)</th>
              <th>额定功率 (kW)</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="d in chunk" :key="d.id">
              <td>{{ d.name }}</td>
              <td class="code">{{ d.id }}</td>
              <td>{{ kinds[d.kind] }}</td>
              <td>
                <span class="tag" :class="{ green: d.reading.power }">{{
                  mode(d.reading, current.kind)
                }}</span>
              </td>
              <td>{{ fmt(d.reading.power, 3) }}</td>
              <td>{{ d.ratedKw ? compact(d.ratedKw) : '—' }}</td>
              <td><button class="link" @click="emit('go', 'board', d.id)">查看测点</button></td>
            </tr>
          </tbody>
        </table>
        <div v-if="!chunk.length" class="empty">没有匹配的{{ board ? '测点' : '设备' }}</div>
      </div>
      <div class="pages">
        共 {{ items.length }} 条
        <button class="btn" :disabled="page === 1" @click="page--"><ChevronLeft /></button> {{ page }} /
        {{ pages }} <button class="btn" :disabled="page === pages" @click="page++"><ChevronRight /></button>
      </div>
      <div class="footnote">
        {{
          board
            ? '量测值与 MQTT v2 报文预览一致，照明设备以开关状态上报。'
            : current.kind === 'pv'
              ? '光伏按逆变器交流侧输出计入发电量。'
              : current.kind === 'charger'
                ? '充电桩只消耗电能，充电时段可连续服务多辆车。'
                : '关联电表反映单元汇总值，不重复计入功率与电量。'
        }}
      </div>
    </section>
  </div>
</template>
