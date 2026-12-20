<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { bj } from './format.js'
import {
  AlertCircle,
  Check,
  Copy,
  Download,
  FileJson2,
  Info,
  Maximize2,
  Minimize2,
  RadioTower,
  RefreshCw,
  Settings2,
} from 'lucide-vue-next'

const props = defineProps({
  view: { type: Object, required: true },
  report: Object,
  topic: String,
})
const emit = defineEmits(['edit', 'refresh'])
const config = computed(() => props.view.config)
const broker = computed(() => config.value.broker)
const delivery = computed(() => props.view.delivery)
const address = computed(() => {
  if (!broker.value.url) return '未配置'
  try {
    const { protocol, host } = new URL(broker.value.url)
    if (host && ['tcp:', 'ssl:'].includes(protocol)) return protocol + '//' + host
  } catch {
    /* Do not echo invalid addresses that may contain credentials. */
  }
  return '地址无效'
})
const status = computed(() => {
  if (!broker.value.enabled)
    return [
      'local',
      '仅本地仿真',
      props.view.running
        ? '当前未向远端发送数据。请先暂停仿真，再启用 MQTT 上报。'
        : '启用 MQTT 上报后，在顶部以实时模式启动仿真。',
    ]
  if (!props.view.running) return ['idle', '等待启动', '上报已启用。在顶部启动仿真后，将按设定间隔发送。']
  if (delivery.value.sending) return ['active', '发送中', '正在等待 Broker 确认本次上报。']
  if (delivery.value.lastError) return ['fault', '上报失败', '系统将在下一上报周期重试。']
  return ['active', '定时上报', '按实时仿真时钟上报，暂停仿真会停止发送。']
})

const timestamp = (time) => (time ? bj(time) : '暂无记录')

// A station can change while its preview request is in flight.
const sample = computed(() =>
  props.report?.siteId === config.value.siteId && props.report.gatewayId === config.value.gatewayId
    ? props.report
    : null,
)
const topicText = computed(() =>
  sample.value && props.topic && config.value.gatewayId
    ? props.topic
    : '/' + config.value.siteId + '/' + (config.value.gatewayId || '{gatewayId}') + '/v2/report/publish',
)
const names = computed(() => {
  const devices = config.value.units.flatMap((u) => (u.feeder ? [...u.devices, u.feeder] : u.devices))
  return new Map(devices.concat(config.value.meters || []).map((d) => [d.id, d.name]))
})
const points = computed(() => sample.value?.device.reduce((n, d) => n + d.vs.length, 0))
// One measurement per line keeps the large station report readable. This only
// changes whitespace. The displayed, downloaded and copied JSON are identical.
const json = computed(() =>
  sample.value
    ? JSON.stringify(sample.value, null, 2).replace(
        /\{\n\s+("m": "[\w-]+",)\n\s+("v": "[^"\\]*",)\n\s+("q": \d+)\n\s+\}/g,
        '{ $1 $2 $3 }',
      )
    : '',
)
const lines = computed(() => json.value.split('\n'))
const numbers = computed(() => lines.value.map((_, i) => i + 1).join('\n'))
const expanded = ref(false)
const viewer = ref()
const code = ref()
const device = ref('')
const selectedLine = computed(() =>
  device.value
    ? lines.value.findIndex((line) => line.trimStart().startsWith('"id": ' + JSON.stringify(device.value)))
    : -1,
)
function jump() {
  if (!code.value) return
  const lineHeight = parseFloat(getComputedStyle(code.value).lineHeight)
  code.value.scrollTop = Math.max(0, selectedLine.value - 1) * lineHeight
  code.value.scrollLeft = 0
}
async function toggleSize() {
  const top = code.value?.scrollTop || 0
  expanded.value = !expanded.value
  await nextTick()
  if (expanded.value) viewer.value.showModal()
  if (code.value) code.value.scrollTop = top
  viewer.value?.querySelector('.size-button')?.focus()
}
watch(sample, () => {
  device.value = ''
})
watch([sample, device], jump, { flush: 'post' })

const notice = ref('')
let noticeTimer
function feedback(text) {
  clearTimeout(noticeTimer)
  notice.value = text
  noticeTimer = setTimeout(() => {
    notice.value = ''
  }, 2200)
}
onBeforeUnmount(() => clearTimeout(noticeTimer))
async function copy(text, label) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    // HTTP-only intranet deployments may lack the asynchronous Clipboard API.
    const input = document.createElement('textarea')
    input.value = text
    input.style.cssText = 'position:fixed;opacity:0;pointer-events:none'
    viewer.value.append(input)
    input.select()
    try {
      if (!document.execCommand('copy')) throw new Error()
    } catch {
      feedback('复制失败，请手动选择文本复制')
      return
    } finally {
      input.remove()
    }
  }
  feedback('已复制' + label)
}
function download() {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([json.value], { type: 'application/json' }))
  link.download = 'report-' + sample.value.siteId + '-' + sample.value.time + '.json'
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
</script>

<template>
  <div class="delivery-panel">
    <div class="side">
      <section class="block">
        <div class="heading">
          <h3><RadioTower />上报状态</h3>
          <span class="state" :class="status[0]">{{ status[1] }}</span>
        </div>
        <p>{{ status[2] }}</p>
        <div class="counters">
          <div>
            成功上报 <strong>{{ delivery.sent }}</strong>
          </div>
          <div>
            上报失败 <strong :class="{ error: delivery.failed }">{{ delivery.failed }}</strong>
          </div>
        </div>
        <div class="latest">
          <Check v-if="delivery.lastSent" />最近成功上报 <time>{{ timestamp(delivery.lastSent) }}</time>
        </div>
        <div v-if="delivery.lastError" class="note fault" role="alert">
          <AlertCircle />{{ delivery.lastError }}
        </div>
        <p class="fine">收到 Broker 确认后计入成功。修改配置、重置或重启服务会清零统计。</p>
      </section>
      <section class="block">
        <div class="heading">
          <h3>连接参数</h3>
          <button
            class="configure"
            :disabled="view.running"
            :title="view.running ? '请先暂停仿真' : '编辑上报配置'"
            @click="emit('edit')"
          >
            <Settings2 />配置上报
          </button>
        </div>
        <p v-if="view.running" class="fine">如需修改参数，请先暂停仿真。</p>
        <dl>
          <dt>Broker 地址</dt>
          <dd>{{ address }}</dd>
          <dt>用户名</dt>
          <dd>{{ broker.username || '未填写' }}</dd>
          <dt>站点 ID</dt>
          <dd>{{ config.siteId }}</dd>
          <dt>网关 ID</dt>
          <dd>{{ config.gatewayId || '未配置' }}</dd>
          <dt>上报间隔</dt>
          <dd>{{ broker.interval }} 秒</dd>
          <dt>消息设置</dt>
          <dd>QoS 1 · 不保留</dd>
        </dl>
        <div v-if="config.gatewayId === 'EIBjNE93'" class="note">
          <Info /><span
            >宁家默认网关 ID 取自平台的 SMU 设备 ID（EIBjNE93）。实际发送前，请核对 Broker
            绑定的网关，必要时在上报配置中修改。</span
          >
        </div>
      </section>
    </div>

    <component
      :is="expanded ? 'dialog' : 'section'"
      ref="viewer"
      class="block preview"
      :class="{ expanded }"
      aria-label="报文预览"
      @cancel.prevent="toggleSize"
    >
      <div class="heading">
        <h3>
          <FileJson2 />报文预览 <small>v{{ sample?.ver || '2.0' }}</small>
        </h3>
        <div class="tools">
          <button @click="emit('refresh')"><RefreshCw />刷新预览</button>
          <button :disabled="!sample" @click="copy(json, '报文')"><Copy />复制</button>
          <button :disabled="!sample" @click="download"><Download />下载 JSON</button>
          <button
            class="size-button"
            :aria-label="expanded ? '收起预览' : '展开预览'"
            :title="expanded ? '收起预览' : '展开预览'"
            @click="toggleSize"
          >
            <Minimize2 v-if="expanded" /><Maximize2 v-else />
          </button>
        </div>
      </div>
      <p>预览按刷新时的仿真数据生成。刷新不会发送消息，也不会占用上报序号。</p>
      <div class="topic">
        <span>发布主题</span><code>{{ topicText }}</code>
        <button
          :disabled="!config.gatewayId"
          aria-label="复制主题"
          title="复制主题"
          @click="copy(topicText, '主题')"
        >
          <Copy />
        </button>
      </div>
      <div v-if="sample" class="sample">
        <span
          >仿真时间 <b>{{ timestamp(sample.time) }}</b></span
        >
        <span
          >预览序号 <b>{{ sample.sequence }}</b></span
        >
        <span
          ><b>{{ sample.device.length }}</b> 台设备</span
        >
        <span
          ><b>{{ points }}</b> 个测点</span
        >
      </div>
      <div v-if="sample" class="console">
        <div class="toolbar">
          <span>JSON</span>
          <select v-model="device" aria-label="定位设备">
            <option value="">定位设备 · 返回报文开头</option>
            <option v-for="d in sample.device" :key="d.id" :value="d.id">
              {{ names.get(d.id) }} · {{ d.id }}
            </option>
          </select>
        </div>
        <div ref="code" class="payload" tabindex="0" aria-label="JSON 报文">
          <pre aria-hidden="true">{{ numbers }}</pre>
          <pre :style="{ '--row': selectedLine }">{{ json }}</pre>
        </div>
      </div>
      <div v-else class="empty"><FileJson2 />暂无报文，可点击「刷新预览」获取当前仿真数据。</div>
      <div v-if="notice" role="status" class="feedback">{{ notice }}</div>
    </component>
  </div>
</template>

<style scoped>
.delivery-panel {
  --blue: var(--primary, #0669e7);
  --ink: var(--text, #182c49);
  --weak: var(--muted, #718198);
  --edge: var(--line, #e3eaf3);
  display: grid;
  grid-template-columns: minmax(330px, 30%) minmax(0, 1fr);
  gap: 16px;
  font-size: 14px;
  color: var(--ink);
  line-height: 1.5;
}
.delivery-panel * {
  box-sizing: border-box;
}
.side {
  display: grid;
  align-content: start;
  gap: 16px;
}
.block {
  position: relative;
  min-width: 0;
  background: #fff;
  border: 1px solid var(--edge);
  border-radius: 10px;
  padding: 20px;
  color: var(--ink);
}
.heading,
.tools,
.latest,
.topic,
.toolbar,
.sample {
  display: flex;
  align-items: center;
  gap: 10px;
}
.heading,
.toolbar {
  justify-content: space-between;
  flex-wrap: wrap;
}
.heading h3 {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 16px;
  font-weight: 600;
}
.block svg {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}
.heading h3 svg {
  color: var(--blue);
  width: 19px;
  height: 19px;
}
.heading small {
  color: var(--blue);
  background: #eaf3ff;
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 4px;
}
.block button {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: 6px;
  border: 1px solid #d5deeb;
  border-radius: 6px;
  height: 32px;
  padding: 0 11px;
  background: #fff;
  color: var(--ink);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
  white-space: nowrap;
}
.block .configure {
  border-color: #bed9ff;
  color: var(--blue);
}
.block button:not(:disabled):hover {
  border-color: var(--blue);
  color: var(--blue);
  background: #f4f9ff;
}
.block button:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.block p {
  color: var(--weak);
  margin: 12px 0 0;
  font-size: 13px;
  line-height: 1.65;
}
.block .fine {
  font-size: 12px;
}
.state {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border-radius: 5px;
  padding: 3px 8px;
  font-size: 12px;
  color: #65778c;
  background: #f0f4f9;
}
.state::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.state.active {
  color: #078566;
  background: #e8f8f2;
}
.state.idle {
  color: var(--blue);
  background: #eef6ff;
}
.counters {
  display: grid;
  grid-template-columns: 1fr 1fr;
  margin: 18px 0;
  font-size: 13px;
  color: var(--weak);
}
.counters > div + div {
  border-left: 1px solid var(--edge);
  padding-left: 24px;
}
.counters strong {
  display: block;
  color: var(--ink);
  font-size: 27px;
  line-height: 1.3;
  margin-top: 4px;
  font-weight: 600;
}
.counters .error {
  color: #cb3946;
}
.latest {
  border-top: 1px solid var(--edge);
  padding-top: 14px;
  font-size: 13px;
  color: var(--weak);
  gap: 5px;
  flex-wrap: wrap;
}
.latest svg {
  color: #0e9776;
}
.latest time {
  margin-left: auto;
  color: var(--ink);
  font-variant-numeric: tabular-nums;
}
.block dl {
  margin: 18px 0 0;
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 14px;
  font-size: 13px;
}
.block dt {
  color: var(--weak);
}
.block dd {
  margin: 0;
  text-align: right;
  overflow-wrap: anywhere;
}
.note {
  margin-top: 16px;
  border-radius: 6px;
  background: #f1f7ff;
  color: #39608a;
  display: flex;
  gap: 8px;
  padding: 11px;
  font-size: 12px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}
.note svg {
  margin-top: 2px;
}
.fault {
  background: #fff0ee;
  color: #bb333d;
}
.preview {
  display: flex;
  flex-direction: column;
}
.preview.expanded {
  position: fixed;
  inset: 0;
  width: 96vw;
  height: 94dvh;
  margin: auto;
  max-height: none;
  max-width: none;
}
.preview::backdrop {
  background: rgba(16, 38, 65, 0.46);
}
.tools {
  gap: 8px;
  flex-wrap: wrap;
}
.tools .size-button,
.topic button {
  width: 32px;
  padding: 0;
}
.topic {
  margin-top: 16px;
  padding: 5px 8px 5px 12px;
  border-radius: 6px;
  background: #f3f7fc;
}
.topic span,
.sample {
  font-size: 13px;
  color: var(--weak);
}
.topic span {
  flex-shrink: 0;
}
.topic code {
  font:
    14px Consolas,
    monospace;
  overflow-wrap: anywhere;
}
.topic button {
  margin-left: auto;
  color: var(--blue);
  background: transparent;
  border: none;
  flex-shrink: 0;
}
.sample {
  margin: 14px 0;
  gap: 8px 22px;
  flex-wrap: wrap;
  font-variant-numeric: tabular-nums;
}
.sample b {
  color: var(--ink);
  font-weight: 500;
}
.console,
.empty {
  flex: 1;
  min-height: 0;
  border-radius: 8px;
  overflow: hidden;
}
.empty {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  margin-top: 18px;
  background: #f7f9fc;
  color: var(--weak);
  min-height: 220px;
}
.console {
  display: flex;
  flex-direction: column;
  background: #11233b;
  flex-basis: 425px;
}
.expanded .console {
  flex-basis: 0;
}
.toolbar {
  padding: 8px 14px;
  background: #1c3453;
  color: #adc4df;
  font:
    13px Consolas,
    monospace;
}
.toolbar select {
  min-width: 0;
  max-width: 80%;
  height: 30px;
  padding: 0 8px;
  cursor: pointer;
  border: 1px solid #465e7d;
  border-radius: 5px;
  color: #e5efff;
  background: #253f60;
}
.payload {
  display: flex;
  overflow: auto;
  flex: 1 1 0;
  height: 0;
  line-height: 22px;
  scrollbar-color: #476482 #192e4a;
}
.payload pre {
  margin: 0;
  padding: 12px 16px;
  white-space: pre;
  height: max-content;
  font:
    13px/22px Consolas,
    'Courier New',
    monospace;
  color: #dfedff;
}
.payload pre:first-child {
  position: sticky;
  left: 0;
  user-select: none;
  color: #849cbb;
  background: #142942;
  text-align: right;
}
.payload pre:last-child {
  flex: 1;
  background: linear-gradient(#224c77, #224c77) no-repeat;
  background-size: 100% 22px;
  background-position: 0 calc(12px + 22px * var(--row));
  background-clip: content-box;
}
.feedback {
  position: absolute;
  bottom: 36px;
  left: 50%;
  transform: translateX(-50%);
  padding: 8px 15px;
  border-radius: 6px;
  background: #fff;
  color: var(--ink);
  box-shadow: 0 4px 16px #081e4450;
}
@media (max-width: 990px) {
  .delivery-panel {
    grid-template-columns: minmax(0, 1fr);
  }
  .side {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .console {
    flex-basis: 55vh;
  }
}
@media (max-width: 680px) {
  .side {
    grid-template-columns: minmax(0, 1fr);
  }
  .block {
    padding: 15px;
  }
  .tools {
    gap: 5px;
  }
  .tools button {
    padding: 0 7px;
    font-size: 12px;
  }
  .payload pre {
    padding-inline: 9px;
  }
  .preview.expanded {
    width: 100vw;
    height: 100dvh;
    border-radius: 0;
  }
}
</style>
