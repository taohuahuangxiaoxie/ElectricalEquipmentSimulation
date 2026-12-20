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
define('kW', { GenP: '发电有功功率' })
define('kWh', { HourGenEng: '小时发电量', DayGenEng: '日发电量', CumulGenEng: '累计发电量' })
define('h', { GenAccumTime: '累计发电时长' })
define('W/㎡', { InstantIrradiance: '瞬时辐照度' })
define('℃', { InverterTemp: '逆变器温度', PVTemp: '光伏组件温度' })
define('%', { Efficiency: '效率' })
for (let i = 1; i <= 32; i++) {
  const pv = 'PV' + i
  define('A', { [pv + 'Curr']: '组串' + i + '电流' })
  define('V', { [pv + 'Volt']: '组串' + i + '电压' })
  if (i <= 28) define('℃', { [pv + 'Temp']: '组串' + i + '温度' })
  if (i <= 16) {
    const mppt = 'MPPT' + i
    define('A', { [mppt + 'Curr']: mppt + '电流' })
    define('V', { [mppt + 'Volt']: mppt + '电压' })
  }
}
for (const n of [1, 2]) {
  const prefix = 'Plug' + n
  const plug = (suffix, name, unit = '', signal = false) =>
    define(unit, { [prefix + suffix]: '插枪' + n + name }, signal)
  plug('AlarmStatus', '告警状态')
  plug('BMSCurr', 'BMS需求电流', 'A')
  plug('BMSVolt', 'BMS需求电压', 'V')
  plug('ChgDhgCardNumber', '充放电/预约卡号')
  plug('ChgDhgMode', '充放电模式', '', true)
  plug('ChgDhgStartStopStatus', '充放电启停状态', '', true)
  plug('ChgDhgStrategy', '充放电策略')
  plug('ChgDhgTotalCost', '本次充放电累计费用', '元')
  plug('Curr', '充放电电流', 'A')
  plug('CurrMeter', '当前充放电电表读数', 'kWh')
  plug('CurrNegMeter', '当前直流电表反向总电量读数', 'kWh')
  plug('CurrPosMeter', '当前直流电表正向读数', 'kWh')
  plug('CurrSOC', '充放电当前SOC', '%')
  plug('Duration', '当前充放电时长', 's')
  plug('MeterReading', '电表读数（单次累计充放电电量）', 'kWh')
  plug('P', '充放电功率', 'kW')
  plug('PreChgCurrPosMeter', '充电前直流电表正向读数', 'kWh')
  plug('PreDhgCurrNegMeter', '放电前直流电表反向总电量读数', 'kWh')
  plug('RemainingDuration', '当前充放电剩余时长', 'h')
  plug('ReservationFlag', '预约标志')
  plug('ReservationStartTime', '预约充放电开始时间', 'ms')
  plug('ReservationTimeout', '预约超时时间', 's')
  plug('StartMeter', '当前充放电开始电表读数', 'kWh')
  plug('StartMethod', '充放电启动方式')
  plug('StartSOC', '充放电开始SOC', '%')
  plug('StartTime', '当前充放电开始时间', 'ms')
  plug('Status', '工作状态', '', true)
  plug('StopReason', '停止原因')
  plug('StrategyParameters', '充电策略参数')
  plug('Volt', '充放电电压', 'V')
}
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
    PlugWorkingStatus: '插枪工作状态',
    ChgPileStatus: '充电桩工作状态',
    InerterRunStatus: '逆变器运行状态',
    INVFaultyStop: '逆变器故障停机',
    LowInsImpedance: '绝缘阻抗低',
    OverTempShutdown: '过温停机',
    ACSurgeProtFault: '交流浪涌保护器故障',
    AmbientOverHumFault: '环境湿度过高故障',
    AmbientOverTempFault: '环境温度过高故障',
    AutoLimitGridConnect: '自动限功率并网',
    AuxPwrFault: '辅助电源故障',
    DCCircuitArcFault: '直流回路拉弧故障',
    DCInputOverVolt: '直流输入过压',
    DeratedRun: '降额运行',
    ExternalFanFault: '外部风扇故障',
    GridFreqAbn: '电网频率异常',
    GridOverFreqAlarm: '电网过频告警',
    GridOverVolt: '电网过压',
    GridPhaseToPEShort: '电网相线对地短路',
    GridPowerLossAlarm: '电网掉电告警',
    GridUnderFreqAlarm: '电网欠频告警',
    GridUnderVolt: '电网欠压',
    GridVoltAbn: '电网电压异常',
    GridVoltImbalanceAlarm: '电网电压不平衡告警',
    INVDoorOpen: '逆变器柜门打开',
    INVEmerShutdown: '逆变器紧急停机',
    INVGenerating: '逆变器发电中',
    INVStandbyCondition: '逆变器待机状态',
    InternalFanAlarm: '内部风扇告警',
    InverterSwStatus: '逆变器开关状态',
    OffGridOutputOverload: '离网输出过载',
    PVAnbAlarm: '光伏异常告警',
    PVBackFeedAlarm: '光伏组串反灌告警',
    PVLost: '光伏输入丢失',
    PVReverseConnectAlarm: '光伏组串反接告警',
    PVShtOrRev: '光伏组串短路或反接',
    PVsConFault: '光伏组串连接故障',
    PowerLimitShutdown: '限功率停机',
    PwrLimitOp: '限功率运行',
    ResidualCurrentAbn: '残余电流异常',
    TotalFaultStatus: '总故障状态',
    TotalShutdownStatus: '总停机状态',
    pvVoltHigh: '光伏电压高',
    ACBreakerOpened: '交流断路器分闸',
    AmbientOverTempAlarm: '环境温度过高告警',
    InvCloudST: '逆变器云端统一运行状态',
    SysOverVoltAlert: '系统过压告警',
    CommAbn: '通信异常',
    DCSurgeProtDeviceError: '直流浪涌保护器故障',
  },
  true,
)

export function point(code, kind) {
  if (kind === 'charger' && code === 'ChgDhgP') return { name: '充放电功率', unit: 'kW', signal: false }
  if (kind === 'ac' && code === 'CommStatusCloud') return { name: '数据采集通道异常', unit: '', signal: true }
  if (kind === 'loadMeter' && code === 'Temp') return { name: '温度', unit: '℃', signal: false }
  return catalog.get(code) ?? { name: code, unit: '', signal: false }
}
