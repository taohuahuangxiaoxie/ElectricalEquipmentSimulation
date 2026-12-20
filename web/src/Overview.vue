<script setup>
import { computed, ref } from 'vue'
import {
  BatteryMedium,
  Zap,
  Factory,
  UtilityPole,
  ArrowRight,
  ShieldCheck,
  ChevronRight,
  Info,
  ChevronDown,
} from 'lucide-vue-next'
import { fmt, compact, total, mode } from './format.js'
import Flow from './Flow.vue'
import Curve from './Curve.vue'
const props = defineProps({ view: Object, tree: Array, count: Number, points: Array })
const emit = defineEmits(['go', 'edit'])
const st = computed(() => props.view.state)
const show = ref(false),
  today = ref(false)
const summary = computed(() => {
  const s = st.value.storage,
    l = st.value.load,
    g = st.value.grid
  const d = props.view.config.units.filter((u) => u.kind === 'storage').flatMap((u) => u.devices)
  return [
    [
      '储能功率',
      s.power,
      'kW',
      Zap,
      'blue',
      s.power < 0 ? '充电' : s.power > 0 ? '放电' : '待机',
      '充电',
      today.value ? s.dayCharge : s.charge,
      '放电',
      today.value ? s.dayDischarge : s.discharge,
    ],
    [
      '储能 SOC',
      s.soc,
      '%',
      BatteryMedium,
      'teal',
      '',
      '额定功率',
      total(d, 'ratedKw'),
      '额定容量',
      total(d, 'capacityKwh'),
    ],
    ['负荷功率', l.power, 'kW', Factory, 'orange', '', '用电量', today.value ? l.dayUsage : l.usage],
    [
      '进线功率',
      g.power,
      'kW',
      UtilityPole,
      'purple',
      g.power < 0 ? '上网' : g.power > 0 ? '购电' : '平衡',
      '购电',
      today.value ? g.dayUsage : g.usage,
      '上网',
      today.value ? g.dayDischarge : g.discharge,
    ],
  ]
})
</script>
<template>
  <section class="kpi-grid">
    <article
      v-for="([label, v, unit, icon, color, status, desc, value, desc2, value2], i) in summary"
      :key="label"
      :class="['card kpi', color]"
    >
      <div class="kpi-icon"><component :is="icon" /></div>
      <span>{{ label }}</span>
      <div class="value">
        <b>{{ fmt(v) }}</b> {{ unit }} <em v-if="status">{{ status }}</em>
      </div>
      <div
        class="reads"
        :title="i === 1 ? '装机参数' : '累计量与今日量可点击切换'"
        @click="i !== 1 && (today = !today)"
      >
        <span
          >{{ i !== 1 ? (today ? '今日' : '累计') : '' }}{{ desc }} <strong>{{ compact(value) }}</strong>
          {{ i === 1 ? 'kW' : 'kWh' }}</span
        >
        <span v-if="desc2"
          >{{ desc2 }} <strong>{{ compact(value2) }}</strong> kWh</span
        >
      </div>
    </article>
  </section>
  <section class="charts">
    <article class="card power-flow">
      <div class="card-top">
        <h2>实时功率流向</h2>
        <button class="link-status" :class="{ bad: !view.balance.ok }" @click="show = !show">
          <ShieldCheck />{{ view.balance.ok ? '能量平衡' : '校验异常' }}<ChevronDown />
        </button>
      </div>
      <div v-if="show" class="balance-note">
        <h3>功率与电量校验</h3>
        <p>进线功率 ＋ 储能放电功率 － 储能充电功率 ＝ 负荷功率</p>
        <strong>偏差 {{ fmt(view.balance.powerError, 6) }} kW</strong>
        <p>累计购电 － 上网 ＋ 放电 － 充电 ＝ 负荷用电</p>
        <strong>偏差 {{ fmt(view.balance.energyError, 6) }} kWh</strong>
        <p>各电池 SOC 增量 × 容量 ＝ 累计充电 － 放电</p>
        <strong>最大偏差 {{ fmt(view.balance.socError, 6) }} kWh</strong>
      </div>
      <div v-else class="graphic"><Flow :st="st" :running="view.running" /></div>
    </article>
    <article class="card forecast">
      <div class="card-top">
        <h2>功率与 SOC 推演</h2>
        <span class="sub">未来 24 小时 · 5 分钟采样</span>
      </div>
      <Curve :points="points" />
    </article>
  </section>
  <section class="card data-card">
    <div class="card-top">
      <h2>单元运行状态</h2>
      <span class="sub">{{ view.config.units.length }} 个单元 · {{ count }} 台上报设备</span>
      <div class="spacer"></div>
      <button class="link" @click="emit('go', 'devices')">设备监控 <ArrowRight /></button>
    </div>
    <div class="scroll-x">
      <table>
        <thead>
          <tr>
            <th>单元名称</th>
            <th>工作状态</th>
            <th>计划 / 实际 (kW)</th>
            <th>SOC</th>
            <th>累计充电 (kWh)</th>
            <th>累计放电 / 用电 (kWh)</th>
            <th>关联电表</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="u in view.config.units"
            :key="u.id"
            @click="emit('go', 'devices', u.id)"
            class="clickable"
          >
            <td>
              <strong>{{ u.name }}</strong> <small>{{ u.devices.length }} 台</small>
            </td>
            <td>
              <span
                class="tag"
                :class="{
                  green: st.units[u.id].power,
                  amber: !st.units[u.id].power && st.units[u.id].target,
                }"
                >{{ mode(st.units[u.id], u.kind === 'storage') }}</span
              >
            </td>
            <td>
              {{ fmt(st.units[u.id].target) }} <small>/</small> <b>{{ fmt(st.units[u.id].power) }}</b>
            </td>
            <td>
              <div v-if="u.kind === 'storage'" class="soc-cell">
                <span><i :style="{ width: st.units[u.id].soc + '%' }"></i></span
                >{{ fmt(st.units[u.id].soc) }}%
              </div>
              <span v-else>—</span>
            </td>
            <td>{{ u.kind === 'storage' ? fmt(st.units[u.id].charge) : '—' }}</td>
            <td>{{ fmt(u.kind === 'storage' ? st.units[u.id].discharge : st.units[u.id].usage) }}</td>
            <td>{{ u.feeder?.name || '—' }}</td>
            <td>
              <button class="link" title="查看设备"><ChevronRight /></button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
  <div class="footnote">
    <Info />储能放电为正、充电为负。进线购电为正、上网为负。电量从仿真起点开始累计，点击概览卡片下方电量可切换今日数据。
  </div>
</template>
