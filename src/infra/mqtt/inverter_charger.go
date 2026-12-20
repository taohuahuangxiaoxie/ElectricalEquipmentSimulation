package mqtt

import (
	"math"
	"strconv"

	"mcgrid/domain"
)

func (d *Device) inverter(r *domain.Reading, ratedKW float64) {
	// P and both energy registers are AC output. Model 32 equally loaded
	// strings, paired on 16 MPPT trackers, at a nominal 98% efficiency.
	generating := bit(r.Power > 0)
	const efficiency = 0.98
	const stringVoltage = 800
	dcPower := r.Power / efficiency
	current := dcPower * 1000 / stringVoltage
	voltage := generating * stringVoltage
	var utilization float64
	if ratedKW > 0 {
		utilization = r.Power / ratedKW
	}
	panelTemp := 26 + 20*utilization
	d.set(r.HourGeneration, "HourGenEng")
	d.set(amps(r.Power), "Ia", "Ib", "Ic")
	d.set(1000*utilization, "InstantIrradiance")
	d.set(26+10*utilization, "InverterTemp")
	d.set(r.Power, "P")
	d.set(1, "PF")
	d.set(r.DayGeneration, "DayGenEng")
	d.set(math.Floor(r.MonthHours*3600+1e-6), "MonthlyRunTime")
	d.set(panelTemp, "PVTemp")
	d.set(0, "Q")
	d.set(26, "Temp")
	d.voltages()
	d.set(r.Generation, "CumulGenEng")
	d.set(current, "DCI")
	d.set(dcPower, "DCP")
	d.set(voltage, "DCVolt")
	d.set(generating*efficiency*100, "Efficiency")
	d.set(50, "Freq")
	d.set(r.GenerationHours, "GenAccumTime")
	d.set(r.Power, "GenP")
	for i := 1; i <= 16; i++ {
		prefix := "MPPT" + strconv.Itoa(i)
		d.set(current/16, prefix+"Curr")
		d.set(voltage, prefix+"Volt")
	}
	for i := 1; i <= 32; i++ {
		prefix := "PV" + strconv.Itoa(i)
		d.set(current/32, prefix+"Curr")
		d.set(voltage, prefix+"Volt")
	}
	for i := 1; i <= 28; i++ {
		d.set(panelTemp, "PV"+strconv.Itoa(i)+"Temp")
	}
	d.set(0, "CommStatus")
	d.set(generating, "InerterRunStatus")
	d.set(0, "INVFaultyStop", "LowInsImpedance", "OverTempShutdown", "ACSurgeProtFault",
		"AmbientOverHumFault", "AmbientOverTempFault", "AutoLimitGridConnect", "AuxPwrFault",
		"DCCircuitArcFault", "DCInputOverVolt", "DeratedRun", "ExternalFanFault", "GridFreqAbn",
		"GridOverFreqAlarm", "GridOverVolt", "GridPhaseToPEShort", "GridPowerLossAlarm",
		"GridUnderFreqAlarm", "GridUnderVolt", "GridVoltAbn", "GridVoltImbalanceAlarm",
		"INVDoorOpen", "INVEmerShutdown")
	d.set(generating, "INVGenerating")
	d.set(1-generating, "INVStandbyCondition")
	d.set(0, "InternalFanAlarm")
	d.set(1, "InverterSwStatus")
	d.set(0, "OffGridOutputOverload", "PVAnbAlarm", "PVBackFeedAlarm", "PVLost", "PVReverseConnectAlarm",
		"PVShtOrRev", "PVsConFault", "PowerLimitShutdown", "PwrLimitOp", "ResidualCurrentAbn",
		"TotalFaultStatus", "TotalShutdownStatus", "pvVoltHigh", "ACBreakerOpened", "AmbientOverTempAlarm")
	d.set(4-3*generating, "InvCloudST")
	d.set(0, "CommStatusCloud")
	d.set(generating, "StartStopStatus")
	d.set(0, "SysOverVoltAlert", "CommAbn", "DCSurgeProtDeviceError")
	d.set(1, "GridConnectStatus")
}

func (d *Device) charger(r *domain.Reading, capacityKWh float64) {
	// One physical connector. The second set of platform points describes
	// an unavailable connector and is always zero. No reverse energy.
	active := bit(r.Power > 0)
	status := 1 + 4*active // idle=1, charging=5
	d.set(status, "PlugWorkingStatus")
	d.set(r.Power, "P")
	d.set(0, "Q")
	d.set(1, "UniCloudST")
	d.set(0, "CommStatusCloud")
	d.set(r.Power, "ChgDhgP") // kW on the charger, W on the EMS
	d.set(math.Floor(r.MonthHours*3600+1e-6), "MonthlyRunTime")
	d.set(status, "ChgPileStatus")
	d.set(0, "CommStatus")

	const volts = 400
	current := r.Power * 1000 / volts
	startMeter := max(0, r.Usage-r.SessionUsage) * active
	var remainingHours float64
	if r.Power > 0 && capacityKWh > 0 {
		remainingHours = max(0, domain.VehicleEndSOC-r.SOC) * capacityKWh / (100 * r.Power)
	}
	// The scheduled simulation is free of charge, without cards or bookings.
	plug := func(suffix string, value float64) {
		if active != 0 && capacityKWh <= 0 && (suffix == "StartSOC" || suffix == "CurrSOC" || suffix == "RemainingDuration") {
			d.VS = append(d.VS, Value{M: "Plug1" + suffix, V: "0", Q: 1})
			return
		}
		d.set(value, "Plug1"+suffix)
	}
	first := len(d.VS)
	plug("AlarmStatus", 0)
	plug("BMSCurr", current)
	plug("BMSVolt", volts*active)
	plug("ChgDhgCardNumber", 0)
	plug("ChgDhgMode", active)
	plug("ChgDhgStartStopStatus", active)
	plug("ChgDhgStrategy", 0)
	plug("ChgDhgTotalCost", 0)
	plug("Curr", current)
	plug("CurrMeter", r.Usage)
	plug("CurrNegMeter", 0)
	plug("CurrPosMeter", r.Usage)
	plug("CurrSOC", r.SOC)
	plug("Duration", math.Floor(r.SessionHours*3600+1e-6))
	plug("MeterReading", r.SessionUsage)
	plug("P", r.Power)
	plug("PreChgCurrPosMeter", startMeter)
	plug("PreDhgCurrNegMeter", 0)
	plug("RemainingDuration", remainingHours)
	plug("ReservationFlag", 0)
	plug("ReservationStartTime", 0)
	plug("ReservationTimeout", 0)
	plug("StartMeter", startMeter)
	plug("StartMethod", 0)
	plug("StartSOC", active*domain.VehicleStartSOC)
	plug("StartTime", float64(r.ChargingSince))
	plug("Status", status)
	plug("StopReason", 0)
	plug("StrategyParameters", 0)
	plug("Volt", volts*active)
	for _, v := range d.VS[first:] {
		d.set(0, "Plug2"+v.M[len("Plug1"):])
	}
}
