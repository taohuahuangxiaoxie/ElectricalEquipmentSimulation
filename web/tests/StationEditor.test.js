import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { createRenderer, createSSRApp, nextTick } from 'vue'
import { compileScript, parse } from 'vue/compiler-sfc'
import { renderToString } from 'vue/server-renderer'

// Compile the actual SFC in memory. Resolve its package imports before loading
// from a data URL, which has no directory for Node to look up dependencies in.
const filename = 'StationEditor.vue'
const source = readFileSync(new URL('../src/' + filename, import.meta.url), 'utf8')
const { descriptor, errors } = parse(source, { filename })
assert.deepEqual(errors, [])
async function compile(inlineTemplate) {
  const script = compileScript(descriptor, { id: 'editor', inlineTemplate }).content.replace(
    /from ['"]([^'"]+)['"]/g,
    (_, pkg) => 'from "' + import.meta.resolve(pkg) + '"',
  )
  return (await import('data:text/javascript;base64,' + Buffer.from(script).toString('base64'))).default
}
const Editor = await compile(false)
const renderer = createRenderer({ createComment: () => ({}), insert() {}, remove() {} })

function station() {
  return {
    siteId: 'testSite',
    name: '测试站',
    gatewayId: '',
    meters: [],
    broker: { enabled: false, url: '', interval: 5, username: '' },
    units: [
      {
        id: 'storage1',
        name: '储能单元',
        kind: 'storage',
        minSoc: 10,
        maxSoc: 90,
        plan: [{ start: '00:00', end: '12:00', power: -12 }],
        devices: [{ id: 'device1', name: 'EMS', kind: 'ems', ratedKw: 25, capacityKwh: 50, initialSoc: 50 }],
      },
    ],
  }
}

// Mount with Vue's lifecycle, reactivity and emit pipeline. The two element
// refs are the only browser surfaces used by the form actions below.
function mount(t, input = station()) {
  let form
  const saved = []
  const app = renderer.createApp(
    {
      ...Editor,
      setup(props, ctx) {
        form = Editor.setup(props, ctx)
        form.dialog.value = { showModal() {} }
        form.panel.value = { querySelector: () => null }
        return () => null
      },
    },
    { station: input, onSave: (value) => saved.push(value) },
  )
  app.mount({})
  t.after(() => app.unmount())
  return { form, saved }
}

test('renders each editor tab from its Vue template', async () => {
  const component = await compile(true)
  const tabs = { basic: '场站名称', units: '设备清单', plan: 'SOC 下限', mqtt: 'Broker 地址' }
  for (const [tab, text] of Object.entries(tabs)) {
    const html = await renderToString(createSSRApp(component, { station: station(), tab }))
    assert.ok(html.includes(text), tab)
  }
})

test('keeps charge negative and discharge positive, detects overlaps across midnight', (t) => {
  const input = station()
  const { form, saved } = mount(t, input)
  form.save()
  assert.deepEqual(saved.pop(), input)
  form.addPeriod()
  const u = form.unit.value
  u.plan.push({ start: '23:00', end: '01:00', power: 10, mode: 'charge' })
  form.save()
  assert.match(form.message.value, /重叠/)
  assert.equal(saved.length, 0)
  u.plan[2].end = '00:00'
  form.save()
  assert.deepEqual(
    saved.pop().units[0].plan.map((p) => p.power),
    [-12, 25, -10],
  )
  assert.deepEqual(input, station(), 'editor must not mutate parent state')
})

test('validates installed power, initial SOC and daily boundaries', (t) => {
  const { form, saved } = mount(t)
  const u = form.unit.value
  u.devices[0].initialSoc = 5
  form.save()
  assert.match(form.message.value, /初始 SOC/)
  u.devices[0].initialSoc = 10
  u.plan[0].power = 26
  form.save()
  assert.match(form.message.value, /计划功率/)
  u.plan[0].power = 25
  u.plan[0].end = '24:01'
  form.save()
  assert.match(form.message.value, /时间/)
  assert.equal(saved.length, 0)
  u.plan[0].end = '24:00'
  form.save()
  assert.equal(saved.length, 1)
})

test('handles 88 air conditioners, paged validation, bulk ratings, unit feeders and line weights', (t) => {
  const { form, saved } = mount(t)
  form.addUnit('storage')
  assert.equal(form.unit.value.feeder.kind, 'storageMeter')
  form.addUnit('load')
  form.count.value = 88
  form.resizeDevices()
  const u = form.unit.value
  assert.equal(form.pages.value, 11)
  assert.equal(new Set(u.devices.map((d) => d.id)).size, 88)
  u.devices[87].ratedKw = 0
  form.page.value = 0
  form.save()
  assert.equal(form.page.value, 10)
  assert.equal(saved.length, 0)
  u.devices[0].ratedKw = 4
  form.copyRatings()
  assert.equal(form.installed.value, 352)
  for (let i = 0; i < 4; i++) form.addLine()
  form.draft.meters[0].share = 2
  form.save()
  const result = saved.pop()
  assert.equal(result.units[2].feeder.kind, 'loadMeter')
  assert.equal(result.units[2].devices.length, 88)
  assert.deepEqual(
    result.meters.map((m) => m.kind),
    Array(4).fill('line'),
  )
  assert.deepEqual(
    result.meters.map((m) => m.share),
    [2, 1, 1, 1],
  )
})

test('allows missing gateway for local simulation only, rejects invalid broker settings', (t) => {
  const { form, saved } = mount(t)
  form.save()
  assert.equal(saved.pop().gatewayId, '')
  form.broker.enabled = true
  form.save()
  assert.match(form.message.value, /网关/)
  form.draft.gatewayId = 'testGw'
  form.save()
  assert.match(form.message.value, /Broker/)
  form.broker.url = 'ssl://mqtt.example.com:8883'
  form.broker.password = 'demo'
  form.save()
  assert.match(form.message.value, /用户名/)
  assert.equal(saved.length, 0)
  form.broker.username = 'tester'
  form.save()
  assert.equal(saved.pop().broker.enabled, true)
  assert.equal(form.topic.value, '/testSite/testGw/v2/report/publish')
})

test('counts lines and feeders and rejects duplicate IDs across unit boundaries', (t) => {
  const { form, saved } = mount(t)
  form.addUnit('load')
  form.addLine()
  assert.equal(form.deviceCount.value, 4)
  form.draft.meters[0].id = form.unit.value.feeder.id
  form.save()
  assert.match(form.message.value, /重复/)
  assert.equal(saved.length, 0)
  form.draft.meters[0].id = 'line1'
  form.draft.meters[0].share = 1e-8
  form.save()
  assert.match(form.message.value, /进线权重/)
  form.draft.meters[0].share = ''
  form.save()
  assert.equal(saved[0].meters[0].share, undefined)
})

test('keeps existing site meter in sync and does not reuse a password on another broker', async (t) => {
  const input = station()
  input.meters.push({ kind: 'site', id: input.siteId, name: input.name })
  Object.assign(input.broker, { url: 'tcp://localhost:1883', username: 'tester', hasPassword: true })
  const { form, saved } = mount(t, input)
  form.draft.siteId = 'newSite'
  await nextTick()
  form.save()
  assert.equal(saved.pop().meters[0].id, 'newSite')
  form.broker.url = 'ssl://mqtt.example.com:8883'
  form.save()
  assert.match(form.message.value, /密码/)
  assert.equal(saved.length, 0)
  form.broker.hasPassword = false
  form.save()
  assert.equal(saved.pop().broker.hasPassword, false)
})

test('creates PV and charging units with independent device lists and nonnegative plans', async (t) => {
  const { form, saved } = mount(t)
  for (const [kind, device] of [
    ['pv', 'inverter'],
    ['charger', 'charger'],
  ]) {
    form.addUnit(kind)
    const u = form.unit.value
    assert.equal(u.kind, kind)
    assert.equal(u.feeder, null)
    assert.equal(u.minSoc, undefined)
    assert.equal(u.maxSoc, undefined)
    assert.deepEqual(u.plan, [])
    assert.equal(u.devices[0].kind, device)
    assert.equal(u.devices[0].initialSoc, undefined)
    u.devices[0].ratedKw = 24
    form.count.value = 3
    form.resizeDevices()
    assert.equal(form.installed.value, 72)
    assert.equal(new Set(u.devices.map((d) => d.id)).size, 3)
    assert.ok(u.devices.every((d) => d.kind === device))
    form.addPeriod()
    assert.equal(u.plan[0].mode, undefined)
    for (const invalid of [-1, 73]) {
      u.plan[0].power = invalid
      form.save()
      assert.match(form.message.value, /计划功率/)
      assert.equal(saved.length, 0)
    }
    u.plan[0].power = 36
    form.save()
    assert.deepEqual(saved.pop().units.at(-1).plan, [{ start: '08:00', end: '10:00', power: 36 }])
    await nextTick()
  }
  assert.equal(form.simulatedCount.value, 7)
})

test('PV and charger editors omit storage settings and explain unscheduled periods', async (t) => {
  const component = await compile(true)
  const { form, saved } = mount(t)
  for (const [kind, label, hint] of [
    ['pv', '光伏逆变器', '未排时段不发电'],
    ['charger', '充电桩', '不向电网放电'],
  ]) {
    form.addUnit(kind)
    form.save()
    const props = { station: saved.pop(), unitId: form.unit.value.id }
    const units = await renderToString(createSSRApp(component, { ...props, tab: 'units' }))
    assert.ok(units.includes(label))
    assert.doesNotMatch(units, /初始 SOC|上报储能馈线|上报负荷电表/)
    const plan = await renderToString(createSSRApp(component, { ...props, tab: 'plan' }))
    assert.ok(plan.includes(hint))
    assert.doesNotMatch(plan, /SOC 下限|充放电计划/)
  }
})

test('grid simulation defaults on and disabling preserves configured lines and weights', async (t) => {
  const input = station()
  input.meters = [1, 2].map((i) => ({ kind: 'line', id: 'line' + i, name: '进线' + i, share: i }))
  const { form, saved } = mount(t, input)
  const component = await compile(true)
  const basic = (station) => renderToString(createSSRApp(component, { station, tab: 'basic' }))
  assert.match(await basic(input), /type="checkbox" checked/)
  assert.equal(form.deviceCount.value, 3)
  assert.equal(form.simulatedCount.value, 3)
  form.draft.gridDisabled = true
  assert.equal(form.resets.value, true)
  assert.equal(form.deviceCount.value, 3)
  assert.equal(form.simulatedCount.value, 1)
  form.save()
  const disabled = saved.pop()
  assert.equal(disabled.gridDisabled, true)
  assert.deepEqual(disabled.meters, input.meters)
  assert.match(await basic(disabled), /停止进线计算和上报/)
  form.draft.gridDisabled = false
  assert.equal(form.resets.value, false)
  form.save()
  assert.deepEqual(saved.pop().meters, input.meters)
  assert.equal(form.simulatedCount.value, 3)
})

test('charger vehicle capacity is optional and supports per-device or batch edits', async (t) => {
  const input = station()
  input.units.push({
    id: 'charging1',
    kind: 'charger',
    name: '充电桩单元',
    plan: [],
    devices: [{ id: 'charger1', kind: 'charger', name: '充电桩', ratedKw: 120, capacityKwh: 20 }],
  })
  const component = await compile(true)
  const render = (unitId) => renderToString(createSSRApp(component, { station: input, unitId, tab: 'units' }))
  const html = await render('charging1')
  assert.match(html, /车辆容量 kWh/)
  assert.match(html, /value="20"/)
  assert.match(html, /留空或填 0.*20%.*95%/)
  assert.doesNotMatch(html, /初始 SOC|设备类型/)
  assert.doesNotMatch(await render('storage1'), /车辆容量/)

  const { form, saved } = mount(t, input)
  form.goTo('units', 1)
  const devices = form.unit.value.devices
  form.save()
  assert.deepEqual(saved.pop(), input)
  for (const bad of [-1, 1e-8, 1e12, 'abc']) {
    devices[0].capacityKwh = bad
    form.save()
    assert.match(form.message.value, /车辆容量/)
    assert.equal(saved.length, 0)
  }
  for (const disabled of ['', 0, undefined]) {
    devices[0].capacityKwh = disabled
    form.save()
    assert.equal(saved.pop().units[1].devices[0].capacityKwh, 0)
  }
  form.addDevice()
  devices[0].capacityKwh = 48.5
  form.copyRatings()
  form.save()
  assert.deepEqual(
    saved.pop().units[1].devices.map((d) => d.capacityKwh),
    [48.5, 48.5],
  )
})
