<script setup>
import { ref, computed } from 'vue'
import { hhmm, fmt, bj } from './format.js'
const props = defineProps({ points: Array, gridDisabled: Boolean })
const series = computed(() =>
  [
    ['storage', '储能', '#176ff2'],
    ['load', '普通负荷', '#ed8426'],
    ['pv', '光伏', '#d8ac00'],
    ['charger', '充电桩', '#df5083'],
    ['grid', '进线', '#845eec'],
    ['soc', 'SOC', '#00af8c'],
    ['target', '储能计划', '#7f94af'],
  ].filter(([k]) => k !== 'grid' || !props.gridDisabled),
)
const off = ref(['target']),
  index = ref(null),
  box = ref()
const visible = computed(() => series.value.filter(([k]) => !off.value.includes(k)))
const hover = computed(() => props.points[index.value])
function toggle(k) {
  off.value = off.value.includes(k) ? off.value.filter((x) => x !== k) : [...off.value, k]
}
const scale = computed(() => {
  const v = [0, ...visible.value.filter(([k]) => k !== 'soc').flatMap(([k]) => props.points.map((p) => p[k]))]
  const low = Math.min(...v),
    high = Math.max(...v),
    step = Math.max(1e-6, (high - low) / 4) || 1
  if (!high && !low) return { max: 100, min: 0 }
  const exp = 10 ** Math.floor(Math.log10(step))
  const round = exp * ([1, 1.5, 2, 2.5, 3, 4, 5, 6, 7, 8, 9, 10].find((x) => x >= step / exp) || 10)
  return { max: Math.ceil(high / round) * round, min: Math.floor(low / round) * round }
})
const axis = (i) => scale.value.max - ((scale.value.max - scale.value.min) * i) / 5
const x = (i) => (i * 100) / (props.points.length - 1)
const y = (p, k) =>
  k === 'soc' ? 100 - p.soc : ((scale.value.max - p[k]) * 100) / (scale.value.max - scale.value.min)
const curve = (k) =>
  props.points
    .map((p, i) =>
      i === 0 ? 'M0 ' + y(p, k) : k === 'soc' ? 'L' + x(i) + ' ' + y(p, k) : 'H' + x(i) + 'V' + y(p, k),
    )
    .join('')
function over(e) {
  const rect = box.value.getBoundingClientRect()
  index.value = Math.max(
    0,
    Math.min(
      props.points.length - 1,
      Math.round(((e.clientX - rect.left) / rect.width) * (props.points.length - 1)),
    ),
  )
}
</script>
<template>
  <div class="chart">
    <div class="legend">
      <button v-for="[k, label, c] in series" :class="{ dim: off.includes(k) }" @click="toggle(k)" :key="k">
        <i :style="{ background: c }" />{{ label }}
      </button>
    </div>
    <div
      v-if="points.length"
      class="plot"
      ref="box"
      @pointermove="over"
      @pointerleave="index = null"
      @click="over"
    >
      <span class="l caption">kW</span><span class="r caption">%</span>
      <div v-for="i in [0, 1, 2, 3, 4, 5]" class="line" :style="{ top: i * 20 + '%' }">
        <span class="l">{{ +axis(i).toPrecision(5) }}</span
        ><span class="r">{{ 100 - i * 20 }}</span>
      </div>
      <svg viewBox="0 0 100 100" preserveAspectRatio="none">
        <defs>
          <linearGradient id="socArea" x1="0" y1="0" x2="0" y2="1">
            <stop stop-color="#09bb9c" stop-opacity=".13" />
            <stop offset="1" stop-color="#09bb9c" stop-opacity=".01" />
          </linearGradient>
        </defs>
        <path v-if="!off.includes('soc')" :d="curve('soc') + ' L100 100 H0Z'" fill="url(#socArea)" />
        <path
          v-if="scale.min < 0"
          :d="'M0 ' + y({ v: 0 }, 'v') + ' h100'"
          vector-effect="non-scaling-stroke"
          stroke="#b2c1d6"
        />
        <path
          v-for="[k, label, c] in visible"
          :key="k"
          :d="curve(k)"
          :stroke="c"
          fill="none"
          stroke-linejoin="round"
          stroke-width="2.1"
          :stroke-dasharray="k === 'target' ? '4 4' : undefined"
          vector-effect="non-scaling-stroke"
        />
      </svg>
      <span class="h" v-for="i in [0, 48, 96, 144, 192, 240, 288]" :style="{ left: x(i) + '%' }">{{
        hhmm(points[i].time)
      }}</span>
      <template v-if="hover">
        <div class="guide" :style="{ left: x(index) + '%' }"></div>
        <div
          class="tip"
          :style="x(index) > 50 ? { right: 102 - x(index) + '%' } : { left: x(index) + 2 + '%' }"
        >
          {{ bj(hover.time).slice(5, 16) }}
          <div v-for="[k, label, c] in visible" :key="k">
            <i :style="{ background: c }" />{{ label
            }}<b>{{ fmt(hover[k]) }} {{ k === 'soc' ? '%' : 'kW' }}</b>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>
<style scoped>
.chart {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 265px;
}
.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  justify-content: center;
}
.legend button {
  padding: 0;
  color: #50627b;
  font-size: 12px;
  line-height: 20px;
}
i {
  display: inline-block;
  width: 9px;
  height: 9px;
  border-radius: 3px;
  margin-right: 6px;
}
.dim {
  opacity: 0.42;
}
.plot {
  position: relative;
  margin: 36px 31px 29px 40px;
  flex: 1;
  color: #7d8ba0;
  font:
    11.5px Arial,
    sans-serif;
  cursor: crosshair;
  touch-action: pan-y;
}
.plot svg,
.line,
.guide {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
}
.line {
  height: 0;
  border-top: 1px dashed #dfe7f1;
}
.l,
.r,
.h {
  position: absolute;
  transform: translateY(-50%);
}
.l {
  right: calc(100% + 9px);
}
.r {
  left: calc(100% + 8px);
}
.caption {
  top: -21px;
}
.h {
  top: 100%;
  transform: translate(-50%, 12px);
}
.guide {
  width: 1px;
  border-left: 1px dashed #6a88b0;
}
.tip {
  position: absolute;
  top: 4px;
  min-width: 171px;
  background: #fff;
  box-shadow: 0 4px 18px #14376928;
  border-radius: 7px;
  padding: 10px;
  pointer-events: none;
  line-height: 21px;
  color: var(--text);
}
.tip b {
  float: right;
}
@media (max-width: 650px) {
  .h:nth-of-type(even) {
    display: none;
  }
  .legend {
    gap: 4px 11px;
  }
}
</style>
