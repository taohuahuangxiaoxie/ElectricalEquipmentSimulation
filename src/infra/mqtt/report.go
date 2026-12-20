// Package mqtt translates station measurements into Ningjia MQTT v2 reports.
package mqtt

import (
	"math"
	"strconv"
	"strings"

	"mcgrid/domain"
)

type Report struct {
	SiteID    string   `json:"siteId"`
	GatewayID string   `json:"gatewayId"`
	Type      string   `json:"type"`
	Time      int64    `json:"time"`
	Sequence  int64    `json:"sequence"`
	Ver       string   `json:"ver"`
	Device    []Device `json:"device"`
}

type Device struct {
	ID  string  `json:"id"`
	Sta string  `json:"sta"`
	T   int64   `json:"t"`
	VS  []Value `json:"vs"`
}

type Value struct {
	M string `json:"m"`
	V string `json:"v"`
	Q int    `json:"q"`
}

func Topic(s domain.Station) string {
	return "/" + s.SiteID + "/" + s.GatewayID + "/v2/report/publish"
}

// Encode translates a single simulated instant. Units are logical aggregates,
// not additional MQTT devices. A feeder receives the whole unit's reading.
func Encode(s domain.Station, st *domain.State, sequence int64) Report {
	r := Report{
		SiteID: s.SiteID, GatewayID: s.GatewayID, Type: "report",
		Time: st.Time.UnixMilli(), Sequence: sequence, Ver: "2.0",
	}
	add := func(id string) *Device {
		r.Device = append(r.Device, Device{ID: id, Sta: "1", T: r.Time})
		return &r.Device[len(r.Device)-1]
	}
	for _, unit := range s.Units {
		for _, device := range unit.Devices {
			add(device.ID).measure(device, &unit, st.Devices[device.ID])
		}
		if f := unit.Feeder; f != nil {
			add(f.ID).measure(*f, &unit, st.Units[unit.ID])
		}
	}
	if s.GridDisabled {
		return r
	}
	var totalWeight float64
	for _, meter := range s.Meters {
		totalWeight += lineWeight(meter)
	}
	for _, meter := range s.Meters {
		share := lineWeight(meter) / totalWeight
		add(meter.ID).line(st, share)
	}
	return r
}

func lineWeight(meter domain.Device) float64 {
	if meter.Share > 0 {
		return meter.Share
	}
	return 1
}

// Codes returns the ordered platform telemetry and indication codes used in a
// report. It follows the encoder directly, including codes with nominal values.
func Codes(kind string) []string {
	var d Device
	if kind == "line" {
		d.line(&domain.State{}, 1)
	} else {
		d.measure(domain.Device{Kind: kind}, &domain.Unit{}, &domain.Reading{})
	}
	codes := make([]string, len(d.VS))
	for i, value := range d.VS {
		codes[i] = value.M
	}
	return codes
}

func (d *Device) set(value float64, codes ...string) {
	v := strconv.FormatFloat(value, 'f', 9, 64)
	v = strings.TrimSuffix(strings.TrimRight(v, "0"), ".")
	if v == "-0" {
		v = "0"
	}
	for _, code := range codes {
		d.VS = append(d.VS, Value{M: code, V: v, Q: 0})
	}
}

func bit(on bool) float64 {
	if on {
		return 1
	}
	return 0
}

const (
	lineVoltage = 400
	dcVoltage   = 750
)

var phaseVoltage = lineVoltage / math.Sqrt(3)

// Balanced three-phase AC, unity power factor, no reactive power.
func amps(p float64) float64 {
	return math.Abs(p) * 1000 / (3 * phaseVoltage)
}

func (d *Device) measure(cfg domain.Device, u *domain.Unit, r *domain.Reading) {
	switch cfg.Kind {
	case "ems":
		d.ems(r, u, cfg.RatedKW)
	case "storageMeter":
		d.set(r.Charge, "EngPNeg")
		d.set(r.Discharge, "EngPPos")
		d.set(amps(r.Power), "Ia")
		d.set(r.Power, "P")
		d.set(1, "PF")
		d.set(0, "Q")
		d.set(math.Abs(r.Power), "S")
		d.set(phaseVoltage, "Ua")
	case "ac":
		on := bit(r.Power > 0)
		d.set(1, "AirConditionerMode")
		d.set(26-10*on, "OutletTemp")
		d.set(0, "CommStatusCloud")
		d.set(1, "UniCloudST")
		d.set(math.Floor(r.MonthHours*3600+1e-6), "MonthlyRunTime")
		d.set(55, "AtmosphericHumidity")
		d.set(r.Power, "P")
		d.set(0, "Q")
		d.set(r.Usage, "CumulUsageEng")
		d.set(0, "CommStatus")
		d.set(26, "EnvTemp")
		d.set(0, "Fault")
		d.set(on, "StartStopStatus")
		d.set(26-2*on, "Temp")
		d.set(0, "WindSpeedMode")
	case "light":
		d.set(0, "CommStatus", "CommStatusCloud")
		d.set(bit(r.Power > 0), "lightOnOff")
	case "loadMeter":
		d.loadMeter(r)
	case "inverter":
		d.inverter(r, cfg.RatedKW)
	case "charger":
		d.charger(r, cfg.CapacityKWh)
	}
}

func (d *Device) ems(r *domain.Reading, u *domain.Unit, rated float64) {
	// Simulated run state: idle=0, charging=1, discharging=2. Power and
	// DC current have the same sign, positive on discharge.
	mode := bit(r.Power < 0) + 2*bit(r.Power > 0)
	running := bit(r.Power != 0)
	d.set(r.SOC, "SOC")
	d.set(r.Power, "P")
	d.set(r.Charge, "CumulChgEng")
	d.set(r.Discharge, "CumulDhgEng")
	d.set(r.Target, "PSetReturn")
	d.set(rated*bit(r.SOC > u.MinSOC), "MaxDhgP")
	d.set(rated*bit(r.SOC < u.MaxSOC), "MaxChgP")
	d.set(mode, "BESSRunStatus")
	d.set(running, "ESSStartStopStatus")
	d.set(0, "LocalEmsComm")
	d.set(1, "LocalEmsControllerRunMode", "RemoteLocalSw", "UniCloudST")
	d.set(0, "CommStatusCloud")
	d.set(1, "ACPCtrlMode", "BMSRunStatus")
	d.set(r.Power*1000, "ChgDhgP")
	d.set(0, "CommStatus", "ConvStopCondition")
	d.set(r.Power*1000/dcVoltage, "DCI")
	d.set(r.Power, "DCP")
	d.set(dcVoltage, "DCVolt")
	d.set(0, "FaultClearCmdReturnValue", "FaultClearReturn")
	d.set(1, "GridConnectStatus")
	d.set(50, "GridFreq")
	d.set(r.Charge, "HistoryInputEng")
	d.set(r.Discharge, "HistoryOutputEng")
	d.set(amps(r.Power), "I")
	d.set(0, "IslandedCtrlMode")
	d.set(1, "PF", "PFSetReturn")
	d.set(0, "Q")
	d.set(98.5, "SOH")
	d.set(running, "StartStopStatus")
	d.set(1, "SysSwStatus")
	d.set(0, "TimeSynError")
	d.set(lineVoltage, "U")
}

func (d *Device) loadMeter(r *domain.Reading) {
	d.set(r.DischargeBands[4], "EngPNegDeepVal")
	d.set(r.ChargeBands[4], "EngPPosDeepVal")
	d.set(r.MonthMaxDemand, "MonthMaxDemand")
	d.set(r.Power, "PDemand")
	d.set(1, "UniCloudST")
	d.set(0, "CommStatusCloud")
	d.bands("EngPNeg", r.DischargeBands, 1, false)
	d.bands("EngPPos", r.ChargeBands, 1, false)
	d.set(0, "CapacitiveQEng", "CommFault", "CommStatus")
	d.energy(r, 1)
	d.set(0, "I0")
	d.set(amps(r.Power), "Ia", "Ib", "Ic")
	d.set(0, "InductiveQEng")
	d.set(r.MonthMaxDemand, "MaxPDemand")
	d.set(float64(r.MonthMaxDemandTime), "MaxPDemandTime")
	d.set(r.Power, "P")
	d.phasePower(r.Power, false)
}

func (d *Device) line(st *domain.State, share float64) {
	r := &st.Grid
	p := r.Power * share
	d.set(max(p, 0), "PDemand")
	d.set(p, "P")
	d.set(0, "I0OverCurrProt1", "I0OverCurrProt2", "AlarmTotal", "GenOperateSignal",
		"GndSwStatus", "I0OverCurrProt3", "InstTrip", "OverCurrStg1Action",
		"OverCurrStg2Action", "OverLoadAction", "PTOpenCircuit")
	d.set(1, "QFClosePosition")
	d.set(0, "QFSpringUnch", "SecDcBrkTrip", "TotalIncident")
	d.set(1, "TruckStatus")
	d.set(0, "UnCmdTrip", "ZeroCurrStg1Action", "ZeroCurrStg2Action", "ZeroVoltAction")
	d.set(st.Load.Power*share, "DESLoadP")
	d.set(1, "UniCloudST")
	d.set(0, "CommStatusCloud", "QFOpenPosition")
	d.bands("EngPNeg", r.DischargeBands, share, true)
	d.bands("EngPPos", r.ChargeBands, share, true)
	d.set(st.Storage.Power*share, "BESChgDhgP")
	d.set(0, "CommStatus", "CtrlCircuitDisconnect")
	d.energy(r, share)
	d.set(amps(p), "Ia", "Ib", "Ic")
	d.set(0, "LockoutRecloser")
	d.set(1, "MicroBreakerStatus")
	d.set(r.MonthMaxDemand*share, "MonthMaxDemand")
	d.set(float64(r.MonthMaxDemandTime), "MonthMaxDemandTime")
	d.set(r.MonthMinDemand*share, "MonthMinDemand")
	d.set(float64(r.MonthMinDemandTime), "MonthMinDemandTime")
	d.phasePower(p, true)
}

func (d *Device) energy(r *domain.Reading, share float64) {
	d.set(r.Discharge*share, "EngPNeg")
	d.set(r.Usage*share, "EngPPos")
	d.set(0, "EngQNeg", "EngQPos")
	d.set(50, "Freq")
}

func (d *Device) bands(prefix string, bands [5]float64, share float64, combineValleys bool) {
	d.set(bands[2]*share, prefix+"Flat")
	d.set(bands[1]*share, prefix+"Peak")
	d.set(bands[0]*share, prefix+"PeakMax")
	if combineValleys {
		// Incoming meters have one valley register for both tariff periods.
		bands[3] += bands[4]
	}
	d.set(bands[3]*share, prefix+"Val")
}

func (d *Device) phasePower(p float64, line bool) {
	d.set(p/3, "Pa")
	if line {
		d.set(p, "Payload") // 净负荷 (kW)
	}
	d.set(p/3, "Pb", "Pc")
	d.set(1, "PF", "PFa", "PFb", "PFc")
	d.set(max(-p, 0), "PNeg")
	d.set(max(p, 0), "PPos")
	d.set(0, "Q", "Qa", "Qb", "Qc")
	if line {
		d.set(1, "RecloserFullyChg")
	} else {
		d.set(p, "RTPDemand")
	}
	d.set(math.Abs(p), "S")
	d.set(math.Abs(p)/3, "Sa", "Sb", "Sc")
	if line {
		d.set(0, "TruckTestPos")
		d.set(1, "TruckWorkPos")
	} else {
		d.set(26, "Temp")
	}
	d.voltages()
}

func (d *Device) voltages() {
	d.set(phaseVoltage, "Ua")
	d.set(lineVoltage, "Uab")
	d.set(phaseVoltage, "Ub")
	d.set(lineVoltage, "Ubc")
	d.set(phaseVoltage, "Uc")
	d.set(lineVoltage, "Uca")
}
