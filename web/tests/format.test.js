import assert from 'node:assert/strict'
import test from 'node:test'
import { groups, kinds, mode } from '../src/format.js'

test('generation, vehicle consumption, storage and grid directions are distinct', () => {
  assert.equal(kinds.inverter, '光伏逆变器')
  assert.equal(kinds.charger, '充电桩')
  assert.equal(mode({ power: 20 }, 'pv'), '发电中')
  assert.equal(mode({ power: 20 }, 'charger'), '车辆充电中')
  assert.equal(mode({ power: 20 }, 'load'), '用电中')
  assert.equal(mode({ power: 20 }, 'storage'), '放电中')
  assert.equal(mode({ power: -20 }, 'storage'), '充电中')
  assert.equal(mode({ power: 0, target: 20 }, 'storage'), 'SOC 触限')
  assert.equal(mode({ power: -20 }, 'line'), '上网')
  assert.equal(mode({ power: 20 }, 'line'), '购电')
})

test('meter visibility follows grid simulation while preserving both hybrid branches', () => {
  const config = {
    units: [
      { id: 's', kind: 'pv', devices: [{ id: 'inv', kind: 'inverter' }] },
      { id: 'c', kind: 'charger', devices: [{ id: 'ev', kind: 'charger' }] },
    ],
    meters: [
      { id: 'm1', share: 1 },
      { id: 'm2', share: 3 },
    ],
  }
  const state = {
    units: { s: { power: 40 }, c: { power: 20 } },
    devices: { inv: { power: 40 }, ev: { power: 20 } },
    grid: { power: -20, usage: 12, discharge: 20, dayUsage: 4, dayDischarge: 8 },
  }
  const active = groups({ config, state })
  assert.equal(active.length, 3)
  assert.deepEqual(active[2].devices[1].reading, {
    power: -15,
    usage: 9,
    discharge: 15,
    dayUsage: 3,
    dayDischarge: 6,
  })
  config.gridDisabled = true
  assert.deepEqual(groups({ config, state }), active.slice(0, 2))
  assert.equal(config.meters.length, 2)
})
