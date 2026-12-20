<script setup>
import { PencilLine, Info } from 'lucide-vue-next'
import { compact, fmt, total, mode } from './format.js'
const props = defineProps({ view: Object })
defineEmits(['edit'])
const min = (v) => Number(v.slice(0, 2)) * 60 + Number(v.slice(3))
function segments(u) {
  const parts = []
  for (const p of u.plan || []) {
    const a = min(p.start),
      b = min(p.end)
    if (a > b) parts.push([a, 1440, p.power], [0, b, p.power])
    else parts.push([a, b, p.power])
  }
  if (!parts.length && u.kind === 'load') parts.push([0, 1440, total(u.devices, 'ratedKw')])
  return parts.filter(([a, b]) => a < b)
}
function kind(u, p) {
  if (!p) return '待机'
  if (u.kind === 'storage') return p > 0 ? '放电' : '充电'
  return { pv: '发电', charger: '车辆充电', load: '用电' }[u.kind]
}
const timePos = () => ((new Date(props.view.state.time).getTime() / 60000 + 480) % 1440) / 14.4 + '%'
</script>
<template>
  <div class="plan-list">
    <article class="card" v-for="u in view.config.units" :key="u.id">
      <div class="card-top">
        <h2>{{ u.name }}</h2>
        <span class="tag">{{ mode(view.state.units[u.id], u.kind) }}</span>
        <div class="spacer"></div>
        <button class="link" @click="$emit('edit', 'plan', u.id)"><PencilLine />编辑计划</button>
      </div>
      <div class="plan-info">
        额定功率 {{ compact(total(u.devices, 'ratedKw')) }} kW
        <template v-if="u.kind === 'storage'">
          · 容量 {{ compact(total(u.devices, 'capacityKwh')) }} kWh · SOC {{ u.minSoc }}% – {{ u.maxSoc }}%
        </template>
        · 当前功率 {{ fmt(view.state.units[u.id].power) }} kW
      </div>
      <div class="timeline">
        <span v-for="i in [0, 4, 8, 12, 16, 20, 24]" :style="{ left: (i / 24) * 100 + '%' }"
          >{{ String(i).padStart(2, '0') }}:00</span
        >
        <i
          v-for="[a, b, p] in segments(u)"
          :style="{ left: a / 14.4 + '%', width: (b - a) / 14.4 + '%' }"
          :class="kind(u, p)"
          :title="kind(u, p) + ' ' + Math.abs(p) + ' kW'"
        ></i>
        <b :style="{ left: timePos() }"></b>
      </div>
      <div class="plan-legend">
        <span v-for="p in u.plan"
          ><i :class="kind(u, p.power)"></i>{{ p.start }} – {{ p.end }}　{{ kind(u, p.power) }}
          {{ Math.abs(p.power) }} kW</span
        >
        <span v-if="!u.plan?.length">{{ u.kind === 'load' ? '全天按额定功率运行' : '全天待机' }}</span>
      </div>
    </article>
  </div>
  <div class="footnote">
    <Info />计划按北京时间每日重复，竖线代表仿真时刻。储能触限后停止该方向的充放电。光伏和充电桩在计划外待机，车辆只充电。
  </div>
</template>
