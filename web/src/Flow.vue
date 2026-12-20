<script setup>
import { computed } from 'vue'
import { fmt } from './format.js'
const props = defineProps({ st: Object, running: Boolean, gridDisabled: Boolean })
const links = computed(() =>
  [
    {
      d: 'M96 66 H166 Q184 66 184 84 V103 Q184 121 202 121 H212',
      p: props.st.grid.power,
      color: '#845eec',
      arrow: 'translate(142 66)',
      grid: true,
    },
    {
      d: 'M344 66 H274 Q256 66 256 84 V103 Q256 121 238 121 H228',
      p: -props.st.load.power,
      color: '#ef9223',
      arrow: 'translate(298 66) rotate(180)',
    },
    {
      d: 'M96 210 H144 Q160 210 160 194 V148 Q160 132 176 132 H212',
      p: props.st.pv.power,
      color: '#dfac10',
      arrow: 'translate(131 210)',
    },
    {
      d: 'M344 210 H296 Q280 210 280 194 V148 Q280 132 264 132 H228',
      p: -props.st.charger.power,
      color: '#df5083',
      arrow: 'translate(309 210) rotate(180)',
    },
    {
      d: 'M220 198 V134',
      p: props.st.storage.power,
      color: '#1674ee',
      arrow: 'translate(220 148) rotate(-90)',
    },
  ].filter((link) => !link.grid || !props.gridDisabled),
)
</script>
<template>
  <svg
    class="flow"
    viewBox="0 0 440 280"
    role="img"
    aria-label="电网、普通负荷、光伏、储能与充电桩功率流向图"
  >
    <defs>
      <pattern id="mesh" width="22" height="12" patternUnits="userSpaceOnUse">
        <path d="M0 6 11 0 22 6 11 12Z" stroke="#d6e5fc" stroke-width=".6" fill="none" />
      </pattern>
      <linearGradient id="band">
        <stop stop-color="#9ac1f6" />
        <stop offset=".5" stop-color="#d5e9ff" />
        <stop offset="1" stop-color="#82b2f3" />
      </linearGradient>
      <linearGradient id="box">
        <stop stop-color="#f9fcff" />
        <stop offset="1" stop-color="#bedcfb" />
      </linearGradient>
      <radialGradient id="fade">
        <stop offset=".52" stop-color="white" />
        <stop offset="1" stop-color="white" stop-opacity="0" />
      </radialGradient>
      <mask id="m"><rect width="440" height="280" fill="url(#fade)" /></mask>
      <g id="base">
        <path d="m-51 0 51-21 51 21v7L0 29-51 7Z" fill="url(#band)" />
        <path d="M-51 0 0-22 51 0 0 22Z" fill="#e8f4ff" stroke="#a5cafe" />
        <path d="M-43 0 0-18 43 0 0 18Z" fill="#c6dfff" />
      </g>
      <g id="cab">
        <path d="m0 0 13-5 24 9-13 5Z" fill="#f8fcff" stroke="#afccf3" />
        <path d="M24 9 37 4v40l-13 5Z" fill="#6594cf" />
        <path d="M0 0 24 9v40L0 40Z" fill="url(#box)" stroke="#91b6e1" />
        <path d="M3 7 20 13m-17-3 17 6m-17-3 17 6M3 31l17 6m-17-3 17 6" stroke="#719bcc" stroke-width="1.4" />
        <path d="m11 17-5 8 5 1-2 6 8-9-5-1 3-4Z" fill="#118be9" />
        <path d="m27 11 7-3v26l-7 3Z" fill="#3d6da9" />
        <path d="m27 40 7-3" stroke="#36fae1" stroke-width="2" />
      </g>
    </defs>
    <rect width="440" height="280" fill="url(#mesh)" mask="url(#m)" />
    <g v-for="(l, i) in links" :key="i" fill="none" stroke-linecap="round">
      <path :d="l.d" :stroke="l.color" opacity=".22" stroke-width="6" />
      <path
        :d="l.d"
        :stroke="l.color"
        stroke-width="2.3"
        :stroke-dasharray="l.p ? '6 6' : '2 5'"
        :class="{ stream: l.p && running }"
        :style="{ animationDirection: l.p > 0 ? 'normal' : 'reverse' }"
      />
      <path
        v-if="l.p"
        d="M-5-5 5 0-5 5Z"
        :transform="l.arrow + (l.p < 0 ? ' rotate(180)' : '')"
        :fill="l.color"
      />
    </g>
    <circle cx="220" cy="126" r="12" fill="#e5f1ff" stroke="#83bcff" />
    <circle cx="220" cy="126" r="6" fill="#1e7df6" stroke="white" stroke-width="2" />
    <g transform="translate(65 66) scale(.82)" :opacity="gridDisabled ? 0.35 : 1">
      <use href="#base" />
      <g fill="none" stroke="#386cb1" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
        <path d="m-21 4 11-31 4-32 6-16 6 16 4 32 11 31M-21 4l32-29-19-18 14-14M21 4l-32-29 19-18-14-14" />
        <path d="m-26-52 26-9 26 9Zm-7 18 33-9 33 9Z" fill="#85bdff" />
        <path d="M-25-52v8m50-8v8m-57 11v8m64-8v8" stroke="#03aeaa" stroke-width="3" />
        <path d="M-17-6H17M-10-25h20" stroke="#648dca" />
      </g>
    </g>
    <g transform="translate(375 66) scale(.82)">
      <use href="#base" />
      <path d="M-31-31 4-44 35-31 0-18Z" fill="white" stroke="#b3d2f4" />
      <path d="M-31-31 0-18V13L-31 0Z" fill="url(#box)" />
      <path d="M0-18 35-31V0L0 13Z" fill="#6494d1" />
      <path d="M-18-34v-22l20-8 23 9v21L4-25Z" fill="url(#box)" />
      <path d="M4-47 25-55v21L4-25Z" fill="#427dc2" />
      <path d="M-18-56 2-64 25-55 4-47Z" fill="#e0f0ff" />
      <path d="M-25-22-5-14M-25-15-5-7M-25-8-5 0M-13-48-1-43M-13-42-1-37" stroke="#6399d4" stroke-width="3" />
      <path
        d="M5-14 30-24M5-7 30-17M5 0 30-10M8-43 21-48M8-37 21-42"
        stroke="#c4e6ff"
        stroke-width="3"
        stroke-dasharray="4 2"
      />
    </g>
    <g transform="translate(65 210) scale(.88)">
      <use href="#base" />
      <circle cx="-21" cy="-51" r="10" fill="#ffbf38" />
      <path
        d="M-21-70v5m-18 14h5M-34-64l4 4m22-4-4 4m-22 22 4-4"
        stroke="#f4b632"
        stroke-width="2.5"
        stroke-linecap="round"
      />
      <path d="M-19-21V1l34 11V-8M-26 4l12-5m22 14 12-5" stroke="#568ac6" stroke-width="4" fill="none" />
      <path
        d="M-38-16-20-46 39-31 21 0Z"
        fill="#357bc6"
        stroke="#eef8ff"
        stroke-width="3"
        stroke-linejoin="round"
      />
      <path d="m-29-31 59 15M-5-42-23-12M10-38-8-8M24-34 6-4" stroke="#b1eaff" stroke-width="1.6" />
    </g>
    <g transform="translate(375 210) scale(.88)">
      <use href="#base" />
      <path
        d="M14-42C46-44 36-5 28-7S38-36 18-28"
        fill="none"
        stroke="#3869a6"
        stroke-width="4"
        stroke-linecap="round"
      />
      <path d="M-21-56-8-61 21-52 8-47Z" fill="#f5fbff" stroke="#90b8e8" />
      <path d="M8-47 21-52V3L8 9Z" fill="#487bb8" />
      <path d="M-21-56 8-47V9L-21 0Z" fill="url(#box)" stroke="#84afdd" />
      <path d="M-17-48 4-42V-26L-17-32Z" fill="#245386" />
      <path d="M-13-41-1-37" stroke="#49f7bb" stroke-width="3" />
      <path d="M-5-26-14-15-8-13-11-5 1-17-6-19-1-25Z" fill="#117bec" />
      <path d="M14-37v13" stroke="#e2f3ff" stroke-width="4" stroke-linecap="round" />
    </g>
    <g transform="translate(220 210) scale(.88)">
      <use href="#base" />
      <use href="#cab" x="-5" y="-48" />
      <use href="#cab" x="-31" y="-40" />
    </g>
    <g text-anchor="middle" font-size="13" fill="#556c8b">
      <text x="65" y="106">
        电网{{ gridDisabled ? '已关闭' : st.grid.power < 0 ? '上网' : st.grid.power > 0 ? '购电' : '平衡' }}
      </text>
      <text x="375" y="106">普通负荷</text>
      <text v-if="!gridDisabled" x="65" y="125" class="kw">{{ fmt(Math.abs(st.grid.power)) }} kW</text>
      <text x="375" y="125" class="kw">{{ fmt(st.load.power) }} kW</text>
      <text x="65" y="251">光伏发电</text>
      <text x="65" y="271" class="kw">{{ fmt(st.pv.power) }} kW</text>
      <text x="220" y="251">
        储能{{ st.storage.power < 0 ? '充电' : st.storage.power > 0 ? '放电' : '待机' }}
      </text>
      <text x="220" y="271" class="kw">{{ fmt(Math.abs(st.storage.power)) }} kW</text>
      <text x="375" y="251">充电桩用电</text>
      <text x="375" y="271" class="kw">{{ fmt(st.charger.power) }} kW</text>
    </g>
  </svg>
</template>
<style scoped>
.flow {
  width: 100%;
  height: 100%;
  max-height: 290px;
  overflow: visible;
}
.kw {
  font-size: 15px;
  font-weight: 650;
  fill: #1c385c;
}
.stream {
  animation: move 0.65s linear infinite;
}
@keyframes move {
  to {
    stroke-dashoffset: -12;
  }
}
@media (prefers-reduced-motion: reduce) {
  .stream {
    animation: none;
  }
}
</style>
