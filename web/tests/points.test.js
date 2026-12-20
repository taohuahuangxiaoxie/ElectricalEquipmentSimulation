import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { point } from '../src/points.js'

// The Go test checks this independent platform fixture against the production
// encoder. Reuse the fixture so a new code cannot quietly lose its UI label.
const source = readFileSync(new URL('../../src/infra/mqtt/report_test.go', import.meta.url), 'utf8')
const fixture = source.split('func TestNingjiaPlatformMapping')[1].split('for kind, list := range want')[0]
const codes = new Map(
  Array.from(fixture.matchAll(/^\s*"(\w+)":\s*\x60([^\x60]+)\x60,/gm), ([, kind, list]) => [
    kind,
    list.trim().split(/\s+/),
  ]),
)

test('every Ningjia MQTT point has a platform label, a unit or dimensionless indication, and a category', () => {
  const devices = {
    ac: 88,
    charger: 1,
    ems: 2,
    inverter: 1,
    light: 10,
    line: 4,
    loadMeter: 2,
    storageMeter: 2,
  }
  assert.deepEqual([...codes.keys()].sort(), Object.keys(devices))
  let total = 0
  for (const [kind, list] of codes) {
    total += devices[kind] * list.length
    for (const code of list) {
      const { name, unit, signal } = point(code, kind)
      const key = kind + '.' + code
      if (code === 'SOC' || code === 'SOH') assert.equal(name, code)
      else assert.match(name, /\p{Script=Han}/u, key)
      assert.equal(typeof signal, 'boolean', key)
      assert.equal(typeof unit, 'string', key)
      const plugField =
        /^Plug[12](AlarmStatus|ChgDhgCardNumber|ChgDhgStrategy|ReservationFlag|StartMethod|StopReason|StrategyParameters)$/.test(
          code,
        )
      if (signal || plugField || /^PF([abc]|SetReturn)?$/.test(code)) assert.equal(unit, '', key)
      else assert.ok(unit.length > 0, key)
    }
  }
  assert.equal(total, 2135)
})

test('keeps platform-specific labels for measurements and cloud indications', () => {
  assert.equal(point('CommStatusCloud', 'ac').name, '数据采集通道异常')
  assert.equal(point('CommStatusCloud', 'ems').name, '通信状态_云端')
  assert.equal(point('I0OverCurrProt1', 'line').name, '零序过流一段保护动作')
  assert.equal(point('Payload', 'line').name, '净负荷')
  assert.equal(point('BESSRunStatus', 'ems').name, '储能系统运行状态')
  assert.equal(point('MonthMaxDemandTime', 'line').unit, 'ms')
})

test('wire units distinguish EMS charge power from active power and energy', () => {
  const expected = {
    kW: 'P Payload PSetReturn BESChgDhgP DESLoadP PNeg PPos',
    kWh: 'CumulChgEng CumulDhgEng EngPPos EngPNegPeakMax EngPPosDeepVal',
    kvar: 'Q Qa Qb Qc',
    kVA: 'S Sa Sb Sc',
    s: 'MonthlyRunTime',
    '℃': 'Temp EnvTemp OutletTemp',
  }
  for (const [unit, group] of Object.entries(expected)) {
    for (const code of group.split(' ')) {
      const kind = [...codes].find(([, list]) => list.includes(code))[0]
      assert.equal(point(code, kind).unit, unit, code)
      assert.equal(point(code, kind).signal, false, code)
    }
  }
})

test('PV and charging telemetry uses the platform units and signal categories', () => {
  assert.equal(point('ChgDhgP', 'ems').unit, 'W')
  assert.equal(point('ChgDhgP', 'charger').unit, 'kW')
  for (const [kind, signals, analogs] of [
    ['inverter', 51, 151],
    ['charger', 11, 58],
  ]) {
    const list = codes.get(kind)
    assert.equal(list.filter((code) => point(code, kind).signal).length, signals)
    assert.equal(list.filter((code) => !point(code, kind).signal).length, analogs)
  }
  const units = {
    HourGenEng: 'kWh',
    GenAccumTime: 'h',
    PV28Temp: '℃',
    MPPT16Curr: 'A',
    PV32Volt: 'V',
    InstantIrradiance: 'W/㎡',
    Plug1RemainingDuration: 'h',
    Plug2Duration: 's',
    Plug1ReservationTimeout: 's',
    Plug1CurrSOC: '%',
  }
  for (const [code, unit] of Object.entries(units)) {
    assert.equal(point(code, code.startsWith('Plug') ? 'charger' : 'inverter').unit, unit, code)
  }
  for (const n of [1, 2]) {
    for (const code of codes.get('charger').filter((c) => c.startsWith('Plug' + n))) {
      assert.equal(
        point(code, 'charger').signal,
        /^Plug[12](ChgDhgMode|ChgDhgStartStopStatus|Status)$/.test(code),
        code,
      )
    }
  }
})

test('all protection events, switches and operating states are discrete signals', () => {
  const discrete =
    /Status|Mode|Prot\d|Fault|Alarm|Trip|Action|Position|Pos$|Recloser|Circuit|Incident|Signal|Unch/
  for (const [kind, list] of codes) {
    for (const code of list) {
      if (
        (discrete.test(code) &&
          !['PPos', 'EngPPos', 'EngQPos', 'Plug1AlarmStatus', 'Plug2AlarmStatus'].includes(code)) ||
        [
          'UniCloudST',
          'RemoteLocalSw',
          'TimeSynError',
          'LocalEmsComm',
          'ConvStopCondition',
          'lightOnOff',
          'CtrlCircuitDisconnect',
        ].includes(code)
      ) {
        assert.equal(point(code, kind).signal, true, kind + '.' + code)
      }
    }
  }
})
