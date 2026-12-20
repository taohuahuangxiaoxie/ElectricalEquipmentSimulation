<script setup>
import { computed } from 'vue'
import { fmt } from './format.js'
const props = defineProps({ st: Object, running: Boolean })
const links = computed(() => [
  { d: 'M97 90 H166 Q175 90 175 99 V124 Q175 133 184 133 H203', p: props.st.grid.power, color: '#227aff' },
  { d: 'M323 90 H254 Q245 90 245 99 V124 Q245 133 236 133 H217', p: -props.st.load.power, color: '#ef9223' },
  { d: 'M210 188 V141', p: props.st.storage.power, color: '#04af92' },
])
</script>
<template>
  <svg class="flow" viewBox="0 0 420 254" role="img" aria-label="进线、负荷与储能功率流向图">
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
      <mask id="m"><rect width="420" height="254" fill="url(#fade)" /></mask>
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
    <rect width="420" height="254" fill="url(#mesh)" mask="url(#m)" />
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
    </g>
    <circle cx="210" cy="133" r="12" fill="#e5f1ff" stroke="#83bcff" />
    <circle cx="210" cy="133" r="6" fill="#1e7df6" stroke="white" stroke-width="2" />
    <g transform="translate(65 87)">
      <use href="#base" />
      <g fill="none" stroke="#386cb1" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
        <path d="m-21 4 11-31 4-32 6-16 6 16 4 32 11 31M-21 4l32-29-19-18 14-14M21 4l-32-29 19-18-14-14" />
        <path d="m-26-52 26-9 26 9Zm-7 18 33-9 33 9Z" fill="#85bdff" />
        <path d="M-25-52v8m50-8v8m-57 11v8m64-8v8" stroke="#03aeaa" stroke-width="3" />
        <path d="M-17-6H17M-10-25h20" stroke="#648dca" />
      </g>
    </g>
    <g transform="translate(355 87)">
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
    <g transform="translate(210 201)">
      <use href="#base" />
      <use href="#cab" x="-5" y="-48" />
      <use href="#cab" x="-31" y="-40" />
    </g>
    <g text-anchor="middle" font-size="13" fill="#556c8b">
      <text x="65" y="140">电网{{ st.grid.power < 0 ? '上网' : '购电' }}</text>
      <text x="355" y="140">负荷用电</text>
      <text x="65" y="161" class="kw">{{ fmt(Math.abs(st.grid.power)) }} kW</text>
      <text x="355" y="161" class="kw">{{ fmt(st.load.power) }} kW</text>
      <text x="210" y="247">
        储能{{ st.storage.power < 0 ? '充电' : st.storage.power > 0 ? '放电' : '待机' }}
        <tspan class="kw">{{ fmt(Math.abs(st.storage.power)) }} kW</tspan>
      </text>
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
