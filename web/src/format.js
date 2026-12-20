export const fmt = (v, d = 2) =>
  Number(v || 0).toLocaleString('zh-CN', { maximumFractionDigits: d, minimumFractionDigits: d })
export const compact = (v) => Number(v || 0).toLocaleString('zh-CN', { maximumFractionDigits: 3 })
export const bj = (v) =>
  new Date(new Date(v).getTime() + 28800000).toISOString().slice(0, 19).replace('T', ' ')
export const hhmm = (v) => bj(v).slice(11, 16)
export const uid = () =>
  Array.from(
    crypto.getRandomValues(new Uint8Array(8)),
    (n) => '0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ'[n % 62],
  ).join('')
export const total = (a, key) => a.reduce((n, d) => n + (d[key] || 0), 0)
export const kinds = {
  ems: 'EMS',
  ac: '空调',
  light: '照明',
  inverter: '光伏逆变器',
  charger: '充电桩',
  line: '进线',
  loadMeter: '负荷电表',
  storageMeter: '储能馈线',
}
export function mode(r, kind) {
  if (kind === 'line') return r.power < 0 ? '上网' : r.power > 0 ? '购电' : '平衡'
  if (!r.power) return kind === 'storage' && r.target ? 'SOC 触限' : '待机'
  if (kind === 'pv') return '发电中'
  if (kind === 'charger') return '车辆充电中'
  if (kind === 'storage') return r.power > 0 ? '放电中' : '充电中'
  return '用电中'
}

export function blank() {
  return {
    siteId: uid(),
    name: '',
    gatewayId: '',
    broker: { enabled: false, url: '', username: '', interval: 5 },
    meters: [{ id: uid(), name: '进线_1', kind: 'line', share: 1 }],
    units: [
      {
        id: uid(),
        name: '储能单元_1',
        kind: 'storage',
        minSoc: 10,
        maxSoc: 90,
        plan: [
          { start: '00:00', end: '05:00', power: -50 },
          { start: '17:00', end: '21:00', power: 50 },
        ],
        devices: [{ id: uid(), kind: 'ems', name: 'EMS_1', ratedKw: 100, capacityKwh: 200, initialSoc: 50 }],
        feeder: { id: uid(), kind: 'storageMeter', name: '储能馈线_1' },
      },
      {
        id: uid(),
        name: '负荷单元_1',
        kind: 'load',
        plan: [],
        devices: [{ id: uid(), kind: 'ac', name: '空调_1', ratedKw: 10 }],
        feeder: { id: uid(), kind: 'loadMeter', name: '负荷电表_1' },
      },
    ],
  }
}

export function groups(view) {
  const { config, state } = view
  const meters = config.meters || []
  const sum = meters.reduce((v, m) => v + (m.share || 1), 0)
  const g = config.units.map((u) => ({
    ...u,
    reading: state.units[u.id],
    devices: [...u.devices, ...(u.feeder ? [u.feeder] : [])].map((d) => ({
      ...d,
      reading: state.devices[d.id],
    })),
  }))
  if (!config.gridDisabled && meters.length)
    g.push({
      name: '进线计量',
      id: '',
      kind: 'line',
      reading: state.grid,
      devices: meters.map((d) => {
        const reading = { ...state.grid }
        for (const k of ['power', 'usage', 'discharge', 'dayUsage', 'dayDischarge'])
          reading[k] *= (d.share || 1) / sum
        return { ...d, reading }
      }),
    })
  return g
}
