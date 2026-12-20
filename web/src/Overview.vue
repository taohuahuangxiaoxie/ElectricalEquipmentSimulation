<script setup>
import { computed, ref } from 'vue'
import {
  BatteryMedium,
  Zap,
  Factory,
  Sun,
  PlugZap,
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
const gridOff = computed(() => !!props.view.config.gridDisabled)
const show = ref(false)
const today = ref(false)
const summary = computed(() => {
  const { storage, load, pv, charger, grid } = st.value
  const rated = (kind, key = 'ratedKw') =>
    total(
      props.view.config.units.filter((u) => u.kind === kind).flatMap((u) => u.devices),
      key,
    )
  const energy = (name, day, cumulative) => [
    (today.value ? '今日' : '累计') + name,
    today.value ? day : cumulative,
    'kWh',
  ]
  const installed = (kind) => ['额定功率', rated(kind), 'kW']
  return [
    {
      title: '储能功率',
      value: storage.power,
      icon: Zap,
      color: 'blue',
      status: storage.power < 0 ? '充电' : storage.power > 0 ? '放电' : '待机',
      details: [
        energy('充电', storage.dayCharge, storage.charge),
        energy('放电', storage.dayDischarge, storage.discharge),
      ],
    },
    {
      title: '储能 SOC',
      value: storage.soc,
      icon: BatteryMedium,
      color: 'teal',
      unit: '%',
      fixed: true,
      details: [installed('storage'), ['额定容量', rated('storage', 'capacityKwh'), 'kWh']],
    },
    {
      title: '普通负荷',
      value: load.power,
      icon: Factory,
      color: 'orange',
      details: [energy('用电', load.dayUsage, load.usage), installed('load')],
    },
    {
      title: '光伏发电',
      value: pv.power,
      icon: Sun,
      color: 'gold',
      details: [energy('发电', pv.dayGeneration, pv.generation), installed('pv')],
    },
    {
      title: '充电桩用电',
      value: charger.power,
      icon: PlugZap,
      color: 'rose',
      details: [energy('用电', charger.dayUsage, charger.usage), installed('charger')],
    },
    {
      title: '进线功率',
      value: grid.power,
      icon: UtilityPole,
      color: 'purple',
      disabled: gridOff.value,
      status: mode(grid, 'line'),
      details: [energy('购电', grid.dayUsage, grid.usage), energy('上网', grid.dayDischarge, grid.discharge)],
    },
  ]
})
</script>
<template>
  <section class="kpi-grid">
    <article v-for="card in summary" :key="card.title" :class="['card kpi', card.color]">
      <div class="kpi-icon"><component :is="card.icon" /></div>
      <span>{{ card.title }}</span>
      <template v-if="card.disabled">
        <div class="value"><b>已关闭</b></div>
        <span class="sub">不计量或上报进线数据</span>
      </template>
      <template v-else>
        <div class="value">
          <b>{{ fmt(card.value) }}</b> {{ card.unit || 'kW' }} <em v-if="card.status">{{ card.status }}</em>
        </div>
        <button
          class="reads"
          :disabled="card.fixed"
          :title="card.fixed ? '装机参数' : '切换累计与今日电量'"
          @click="today = !today"
        >
          <span v-for="[name, n, unit] in card.details" :key="name"
            >{{ name }} <strong>{{ compact(n) }}</strong> {{ unit }}</span
          >
        </button>
      </template>
    </article>
  </section>
  <section class="charts">
    <article class="card power-flow">
      <div class="card-top">
        <h2>实时功率流向</h2>
        <button class="link-status" :class="{ bad: !view.balance.ok }" @click="show = !show">
          <ShieldCheck />{{ !view.balance.ok ? '校验异常' : gridOff ? 'SOC 校验' : '能量平衡'
          }}<ChevronDown />
        </button>
      </div>
      <div v-if="show" class="balance-note">
        <h3>功率与电量校验</h3>
        <p v-if="gridOff">电网仿真已关闭，跳过全站功率和电量校验。</p>
        <template v-else>
          <p>进线 ＋ 光伏 ＋ 储能净放电 ＝ 普通负荷 ＋ 充电桩</p>
          <div>
            {{ fmt(st.grid.power) }} ＋ {{ fmt(st.pv.power) }} ＋ ({{ fmt(st.storage.power) }}) ＝
            {{ fmt(st.load.power) }} ＋ {{ fmt(st.charger.power) }} kW
          </div>
          <strong>偏差 {{ fmt(view.balance.powerError, 6) }} kW</strong>
          <p>购电 ＋ 光伏发电 ＋ 储能放电 ＝ 上网 ＋ 储能充电 ＋ 普通负荷用电 ＋ 充电桩用电</p>
          <strong
            >今日偏差 {{ fmt(view.balance.dayEnergyError, 6) }} kWh · 累计偏差
            {{ fmt(view.balance.energyError, 6) }} kWh</strong
          >
        </template>
        <p>各电池 SOC 增量 × 容量 ＝ 累计充电 － 放电</p>
        <strong>最大偏差 {{ fmt(view.balance.socError, 6) }} kWh</strong>
      </div>
      <div v-else class="graphic"><Flow :st="st" :running="view.running" :grid-disabled="gridOff" /></div>
    </article>
    <article class="card forecast">
      <div class="card-top">
        <h2>功率与 SOC 推演</h2>
        <span class="sub">未来 24 小时 · 5 分钟采样</span>
      </div>
      <Curve :points="points" :grid-disabled="gridOff" />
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
            <th>累计放电 / 发电 / 用电 (kWh)</th>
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
                >{{ mode(st.units[u.id], u.kind) }}</span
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
            <td>
              {{
                fmt(
                  u.kind === 'storage'
                    ? st.units[u.id].discharge
                    : u.kind === 'pv'
                      ? st.units[u.id].generation
                      : st.units[u.id].usage,
                )
              }}
            </td>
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
    <Info />储能放电为正、充电为负。普通负荷不含充电桩，充电桩只用电。{{
      gridOff ? '' : '进线购电为正、上网为负。'
    }}点击卡片下方电量可切换今日与累计数据。
  </div>
</template>
