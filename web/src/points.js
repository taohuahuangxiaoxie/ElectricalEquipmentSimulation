// Units describe the values on the wire. In particular the EMS sends ChgDhgP
// in watts and P in kilowatts. Formatting a point must not rescale its value.
const catalog = new Map()
function define(unit, labels, signal = false) {
  for (const [code, name] of Object.entries(labels)) {
    catalog.set(code, { name, unit, signal })
  }
}

define('kW', {
  P: '总有功功率',
  PNeg: '反向有功功率',
  PPos: '正向有功功率',
  Payload: '净负荷',
  BESChgDhgP: '储能充放电功率',
  DESLoadP: '负荷实时有功功率',
  PSetReturn: '有功功率设定返回值',
  MaxDhgP: '允许最大放电功率',
  MaxChgP: '允许最大充电功率',
  DCP: '直流功率',
  PDemand: '当前有功需量',
  RTPDemand: '实时有功功率需量',
  MaxPDemand: '正向有功最大需量',
  MonthMaxDemand: '月最大需量',
  MonthMinDemand: '月最小需量',
})
define('W', { ChgDhgP: '充放电功率' })
define('kvar', { Q: '总无功功率' })
define('kVA', { S: '总视在功率' })
define('', { PF: '总功率因数', PFSetReturn: '功率因数指令' })
define('V', { DCVolt: '直流电压', U: '交流电压', Uab: 'AB线电压', Ubc: 'BC线电压', Uca: 'CA线电压' })
define('A', { DCI: '直流电流', I: '交流电流', I0: '零序电流' })
define('Hz', { Freq: '频率', GridFreq: '电网频率' })
define('%', { SOC: 'SOC', SOH: 'SOH', AtmosphericHumidity: '大气湿度' })
define('℃', { Temp: '温度', EnvTemp: '环境温度', OutletTemp: '出风口温度' })
define('s', { MonthlyRunTime: '月运行时长' })
define('ms', {
  MaxPDemandTime: '正向有功最大需量发生时间',
  MonthMaxDemandTime: '月最大需量发生时间',
  MonthMinDemandTime: '月最小需量发生时间',
})
define('kWh', {
  CumulChgEng: '累计充电电量',
  CumulDhgEng: '累计放电电量',
  CumulUsageEng: '累计用电量',
  HistoryInputEng: '历史输入能量',
  HistoryOutputEng: '历史输出能量',
})
define('kvar·h', {
  EngQNeg: '当前反向无功总电能',
  EngQPos: '当前正向无功总电能',
  CapacitiveQEng: '容性无功电量',
  InductiveQEng: '感性无功电量',
})
for (const phase of ['a', 'b', 'c']) {
  const label = phase.toUpperCase() + '相'
  define('A', { ['I' + phase]: label + '电流' })
  define('V', { ['U' + phase]: label + '电压' })
  define('kW', { ['P' + phase]: label + '有功功率' })
  define('kvar', { ['Q' + phase]: label + '无功功率' })
  define('kVA', { ['S' + phase]: label + '视在功率' })
  define('', { ['PF' + phase]: label + '功率因数' })
}
for (const [direction, label] of [
  ['Pos', '正向'],
  ['Neg', '反向'],
]) {
  const periods = { '': '总', PeakMax: '尖', Peak: '峰', Flat: '平', Val: '谷', DeepVal: '深谷' }
  for (const [suffix, period] of Object.entries(periods)) {
    define('kWh', { ['EngP' + direction + suffix]: '当前' + label + '有功' + period + '电能' })
  }
}

// Discrete indications, including enumerated operating modes and protection events.
define(
  '',
  {
    CommStatus: '通信状态',
    CommStatusCloud: '通信状态_云端',
    CommFault: '通讯故障',
    UniCloudST: '通用设备云端统一运行状态',
    RemoteLocalSw: '远方/就地',
    StartStopStatus: '启停状态',
    AirConditionerMode: '空调运行模式',
    WindSpeedMode: '风速模式',
    Fault: '故障',
    lightOnOff: '照明开关状态',
    BESSRunStatus: '储能系统运行状态',
    ESSStartStopStatus: '储能系统启停状态',
    BMSRunStatus: 'BMS状态',
    LocalEmsComm: '本地EMS通讯',
    LocalEmsControllerRunMode: '本地EMS控制器运行模式',
    ACPCtrlMode: '交流功率控制模式',
    ConvStopCondition: '停机状态',
    FaultClearCmdReturnValue: '故障清除命令',
    FaultClearReturn: '故障复位指令',
    GridConnectStatus: '并离网状态',
    IslandedCtrlMode: '离网控制模式',
    SysSwStatus: '系统开关状态',
    TimeSynError: '对时异常',
    AlarmTotal: '告警总',
    TotalIncident: '事故总',
    I0OverCurrProt1: '零序过流一段保护动作',
    I0OverCurrProt2: '零序过流二段保护动作',
    I0OverCurrProt3: '零序过流三段保护动作',
    ZeroCurrStg1Action: '零流一段动作',
    ZeroCurrStg2Action: '零流二段动作',
    ZeroVoltAction: '零序电压动作',
    OverCurrStg1Action: '过流一段动作',
    OverCurrStg2Action: '过流二段动作',
    OverLoadAction: '过负荷动作',
    GenOperateSignal: '保护动作',
    InstTrip: '速断动作',
    UnCmdTrip: '开关偷跳',
    PTOpenCircuit: 'PT断线',
    GndSwStatus: '地刀状态',
    QFClosePosition: '断路器合位',
    QFOpenPosition: '断路器分位',
    QFSpringUnch: '弹簧未储能',
    SecDcBrkTrip: '二次直流开关分闸动作',
    CtrlCircuitDisconnect: '控制回路断线',
    TruckStatus: '手车状态',
    TruckTestPos: '手车试验位置',
    TruckWorkPos: '手车工作位置',
    LockoutRecloser: '闭锁重合闸',
    RecloserFullyChg: '重合闸充电满',
    MicroBreakerStatus: '微断状态',
  },
  true,
)

export function point(code, kind) {
  if (kind === 'ac' && code === 'CommStatusCloud') return { name: '数据采集通道异常', unit: '', signal: true }
  if (kind === 'loadMeter' && code === 'Temp') return { name: '温度', unit: '℃', signal: false }
  return catalog.get(code) ?? { name: code, unit: '', signal: false }
}
