package mqtt

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"mcgrid/domain"
)

func exampleStation() (domain.Station, *domain.State) {
	s := domain.Station{
		SiteID: "TESTSITE", GatewayID: "TESTGW01",
		Units: []domain.Unit{
			{
				ID: "ess", Kind: "storage", MinSOC: 20, MaxSOC: 90,
				Devices: []domain.Device{
					{ID: "a", Kind: "ems", RatedKW: 10, CapacityKWh: 20, InitialSOC: 60},
					{ID: "b", Kind: "ems", RatedKW: 10, CapacityKWh: 20, InitialSOC: 60},
				},
				Feeder: &domain.Device{ID: "storageMeter", Kind: "storageMeter"},
				Plan: []domain.Period{
					{Start: "00:00", End: "01:00", Power: 10},
					{Start: "01:00", End: "03:00", Power: -20},
				},
			},
			{
				ID: "load", Kind: "load",
				Devices: []domain.Device{
					{ID: "ac", Kind: "ac", RatedKW: 3},
					{ID: "light", Kind: "light", RatedKW: 1},
				},
				Feeder: &domain.Device{ID: "loadMeter", Kind: "loadMeter"},
			},
		},
		Meters: []domain.Device{{ID: "line", Kind: "line"}},
	}
	return s, domain.NewState(s, time.Date(2026, 1, 1, 0, 0, 0, 0, domain.China))
}

func TestReportJSON(t *testing.T) {
	s, st := exampleStation()
	if got := Topic(s); got != "/TESTSITE/TESTGW01/v2/report/publish" {
		t.Errorf("unexpected topic %q", got)
	}
	body, err := json.Marshal(Encode(s, st, 123))
	if err != nil {
		t.Fatal(err)
	}
	// Assert exact wire names and types independently of the encoding structs.
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatal(err)
	}
	if len(root) != 7 || root["siteId"] != s.SiteID || root["gatewayId"] != s.GatewayID ||
		root["type"] != "report" || root["time"] != float64(st.Time.UnixMilli()) ||
		root["sequence"] != float64(123) || root["ver"] != "2.0" {
		t.Fatalf("unexpected report metadata: %s", body)
	}
	nodes := root["device"].([]any)
	if len(nodes) != 7 {
		t.Fatalf("expected only physical devices, feeders and meters, got %d", len(nodes))
	}
	for _, node := range nodes {
		d := node.(map[string]any)
		if len(d) != 4 || d["t"] != root["time"] || d["sta"] != "1" || d["id"].(string) == "" {
			t.Fatalf("invalid device %v", d)
		}
		for _, raw := range d["vs"].([]any) {
			v := raw.(map[string]any)
			if len(v) != 3 || v["m"].(string) == "" || v["v"].(string) == "" || v["q"] != float64(0) {
				t.Fatalf("invalid measurement %v", v)
			}
		}
	}
}

func valuesFor(s domain.Station, st *domain.State) map[string]string {
	values := map[string]string{}
	for _, d := range Encode(s, st, 1).Device {
		for _, m := range d.VS {
			values[d.ID+"."+m.M] = m.V
		}
	}
	return values
}

func assertValues(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestEnergyFlowsAndLimits(t *testing.T) {
	s, st := exampleStation()
	start := st.Time
	domain.Advance(s, st, start.Add(30*time.Minute))
	assertValues(t, valuesFor(s, st), map[string]string{
		"a.SOC": "47.5", "a.P": "5", "b.P": "5", "a.CumulDhgEng": "2.5", "a.HistoryOutputEng": "2.5",
		"a.ChgDhgP": "5000", "a.MaxDhgP": "10", "a.BESSRunStatus": "2", "a.DCP": "5",
		"storageMeter.EngPPos": "5", "storageMeter.EngPNeg": "0", "storageMeter.P": "10",
		"ac.MonthlyRunTime": "1800", "ac.StartStopStatus": "1", "ac.CumulUsageEng": "1.5",
		"light.lightOnOff": "1", "loadMeter.P": "4", "loadMeter.EngPPos": "2",
		"loadMeter.EngPPosDeepVal": "2", "loadMeter.EngPPosVal": "0",
		"line.P": "-6", "line.Payload": "-6", "line.DESLoadP": "4", "line.EngPNeg": "3", "line.EngPNegVal": "3",
		"line.BESChgDhgP": "10", "line.PNeg": "6", "line.PPos": "0", "line.Pa": "-2",
	})
	domain.Advance(s, st, start.Add(90*time.Minute))
	assertValues(t, valuesFor(s, st), map[string]string{
		"a.SOC": "60", "a.P": "-10", "a.CumulChgEng": "5", "a.ChgDhgP": "-10000",
		"a.BESSRunStatus": "1", "a.HistoryInputEng": "5", "storageMeter.P": "-20",
		"line.P": "24", "line.EngPPos": "12", "line.EngPNeg": "6", "line.MonthMaxDemand": "24",
		"line.MonthMaxDemandTime": strconv.FormatInt(start.Add(time.Hour).UnixMilli(), 10),
	})
	domain.Advance(s, st, start.Add(150*time.Minute))
	assertValues(t, valuesFor(s, st), map[string]string{
		"a.SOC": "90", "a.P": "0", "b.P": "0", "a.PSetReturn": "-10", "a.CumulChgEng": "11",
		"a.ChgDhgP": "0", "a.MaxChgP": "0", "a.DCI": "0", "a.BESSRunStatus": "0",
		"storageMeter.P": "0", "storageMeter.EngPPos": "10", "storageMeter.EngPNeg": "22",
		"line.P": "4", "line.EngPPos": "28", "line.EngPNeg": "6", "line.BESChgDhgP": "0",
	})
}

func TestIncomingLineShares(t *testing.T) {
	s, st := exampleStation()
	s.Meters = append(s.Meters, domain.Device{ID: "line2", Kind: "line", Share: 3})
	domain.Advance(s, st, st.Time.Add(90*time.Minute))
	assertValues(t, valuesFor(s, st), map[string]string{
		"line.P": "6", "line2.P": "18", "line2.PPos": "18", "line.Payload": "6", "line2.Payload": "18",
		"line.EngPNeg": "1.5", "line2.EngPNeg": "4.5", "line2.EngPNegVal": "4.5",
		"line.EngPPos": "3", "line2.EngPPos": "9", "line2.EngPPosVal": "9",
		"line.PDemand": "6", "line2.MonthMaxDemand": "18",
		"line.DESLoadP": "1", "line2.DESLoadP": "3", "line2.BESChgDhgP": "-15",
	})
}

func TestDisabledGridSkipsOnlyLineMeters(t *testing.T) {
	s := domain.Ningjia()
	st := domain.NewState(s, time.Date(2026, 1, 1, 12, 0, 0, 0, domain.China))
	domain.Advance(s, st, st.Time.Add(time.Hour))
	full := valuesFor(s, st)
	for _, line := range s.Meters {
		for _, code := range Codes("line") {
			delete(full, line.ID+"."+code)
		}
	}
	s.GridDisabled = true
	got := valuesFor(s, st)
	if len(got) != len(full) {
		t.Fatalf("grid disabled: got %d points, want %d", len(got), len(full))
	}
	assertValues(t, got, full)
}

func TestInverterAndChargingSessions(t *testing.T) {
	s := domain.Station{Units: []domain.Unit{
		{ID: "array", Kind: "pv", Devices: []domain.Device{{ID: "pv", Kind: "inverter", RatedKW: 400}}, Plan: []domain.Period{{Start: "08:00", End: "10:00", Power: 196}}},
		{ID: "pile", Kind: "charger", Devices: []domain.Device{{ID: "c", Kind: "charger", RatedKW: 120, CapacityKWh: 20}}, Plan: []domain.Period{{Start: "08:00", End: "10:00", Power: 20}}},
	}}
	start := time.Date(2026, 1, 1, 8, 0, 0, 0, domain.China)
	st := domain.NewState(s, start)
	domain.Advance(s, st, start.Add(90*time.Minute))
	// Two vehicles have each received 15 kWh. A third session starts
	// immediately, leaving the lifetime charging meter at 30 kWh.
	assertValues(t, valuesFor(s, st), map[string]string{
		"pv.P": "196", "pv.GenP": "196", "pv.DCP": "200", "pv.DCVolt": "800", "pv.DCI": "250",
		"pv.MPPT16Curr": "15.625", "pv.PV32Curr": "7.8125", "pv.MPPT1Volt": "800", "pv.PV1Volt": "800",
		"pv.CumulGenEng": "294", "pv.HourGenEng": "98", "pv.DayGenEng": "294",
		"pv.GenAccumTime": "1.5", "pv.MonthlyRunTime": "5400", "pv.INVGenerating": "1",
		"c.P": "20", "c.ChgDhgP": "20", "c.Plug1P": "20", "c.Plug1Volt": "400", "c.Plug1Curr": "50",
		"c.Plug1CurrNegMeter": "0", "c.Plug1CurrPosMeter": "30", "c.Plug1StartMeter": "30",
		"c.Plug1StartTime": strconv.FormatInt(st.Time.UnixMilli(), 10), "c.Plug1CurrSOC": "20",
		"c.Plug1MeterReading": "0", "c.Plug1Duration": "0", "c.Plug1RemainingDuration": "0.75",
	})
	domain.Advance(s, st, start.Add(105*time.Minute))
	active := valuesFor(s, st)
	assertValues(t, active, map[string]string{
		"c.Plug1CurrPosMeter": "35", "c.Plug1CurrNegMeter": "0", "c.Plug1Duration": "900",
		"c.Plug1CurrSOC": "45", "c.Plug1StartSOC": "20", "c.Plug1MeterReading": "5",
		"c.Plug1RemainingDuration": "0.5", "c.Plug1StartMeter": "30", "c.Plug1Status": "5",
	})
	for k, v := range active {
		if strings.HasPrefix(k, "c.Plug2") && v != "0" {
			t.Errorf("unavailable connector %s reported %s", k, v)
		}
	}
	domain.Advance(s, st, start.Add(3*time.Hour))
	assertValues(t, valuesFor(s, st), map[string]string{
		"pv.GenP": "0", "pv.HourGenEng": "0", "pv.CumulGenEng": "392", "pv.INVStandbyCondition": "1",
		"c.ChgDhgP": "0", "c.Plug1Status": "1", "c.Plug1CurrPosMeter": "40", "c.Plug1CurrNegMeter": "0",
		"c.Plug1MeterReading": "0", "c.Plug1Duration": "0", "c.Plug1Curr": "0",
	})
}

func TestUnknownVehicleCapacity(t *testing.T) {
	d := Device{}
	d.charger(&domain.Reading{Power: 12, Usage: 7}, 0)
	var unavailable []string
	for _, v := range d.VS {
		if v.Q != 0 {
			unavailable = append(unavailable, v.M)
		}
	}
	if !slices.Equal(unavailable, []string{"Plug1CurrSOC", "Plug1RemainingDuration", "Plug1StartSOC"}) {
		t.Fatalf("unexpected charger quality flags %v", unavailable)
	}
}

// Ordered 遥测 and 遥信 lists read from Ningjia device configuration.
// Deliberately exclude writable 遥调 and 遥控 controls.
func TestNingjiaPlatformMapping(t *testing.T) {
	want := map[string]string{
		"inverter": `HourGenEng Ia Ib Ic InstantIrradiance InverterTemp P PF DayGenEng
			MonthlyRunTime PVTemp Q Temp Ua Uab Ub Ubc Uc
			Uca CumulGenEng DCI DCP DCVolt Efficiency Freq GenAccumTime GenP
			MPPT1Curr MPPT1Volt MPPT2Curr MPPT2Volt MPPT3Curr MPPT3Volt MPPT4Curr MPPT4Volt MPPT5Curr
			MPPT5Volt MPPT6Curr MPPT6Volt MPPT7Curr MPPT7Volt MPPT8Curr MPPT8Volt MPPT9Curr MPPT9Volt
			MPPT10Curr MPPT10Volt MPPT11Curr MPPT11Volt MPPT12Curr MPPT12Volt MPPT13Curr MPPT13Volt MPPT14Curr
			MPPT14Volt MPPT15Curr MPPT15Volt MPPT16Curr MPPT16Volt PV1Curr PV1Volt PV2Curr PV2Volt
			PV3Curr PV3Volt PV4Curr PV4Volt PV5Curr PV5Volt PV6Curr PV6Volt PV7Curr
			PV7Volt PV8Curr PV8Volt PV9Curr PV9Volt PV10Curr PV10Volt PV11Curr PV11Volt
			PV12Curr PV12Volt PV13Curr PV13Volt PV14Curr PV14Volt PV15Curr PV15Volt PV16Curr
			PV16Volt PV17Curr PV17Volt PV18Curr PV18Volt PV19Curr PV19Volt PV20Curr PV20Volt
			PV21Curr PV21Volt PV22Curr PV22Volt PV23Curr PV23Volt PV24Curr PV24Volt PV25Curr
			PV25Volt PV26Curr PV26Volt PV27Curr PV27Volt PV28Curr PV28Volt PV29Curr PV29Volt
			PV30Curr PV30Volt PV31Curr PV31Volt PV32Curr PV32Volt PV1Temp PV2Temp PV3Temp
			PV4Temp PV5Temp PV6Temp PV7Temp PV8Temp PV9Temp PV10Temp PV11Temp PV12Temp
			PV13Temp PV14Temp PV15Temp PV16Temp PV17Temp PV18Temp PV19Temp PV20Temp PV21Temp
			PV22Temp PV23Temp PV24Temp PV25Temp PV26Temp PV27Temp PV28Temp CommStatus InerterRunStatus
			INVFaultyStop LowInsImpedance OverTempShutdown ACSurgeProtFault AmbientOverHumFault AmbientOverTempFault AutoLimitGridConnect AuxPwrFault DCCircuitArcFault
			DCInputOverVolt DeratedRun ExternalFanFault GridFreqAbn GridOverFreqAlarm GridOverVolt GridPhaseToPEShort GridPowerLossAlarm GridUnderFreqAlarm
			GridUnderVolt GridVoltAbn GridVoltImbalanceAlarm INVDoorOpen INVEmerShutdown INVGenerating INVStandbyCondition InternalFanAlarm InverterSwStatus
			OffGridOutputOverload PVAnbAlarm PVBackFeedAlarm PVLost PVReverseConnectAlarm PVShtOrRev PVsConFault PowerLimitShutdown PwrLimitOp
			ResidualCurrentAbn TotalFaultStatus TotalShutdownStatus pvVoltHigh ACBreakerOpened AmbientOverTempAlarm InvCloudST CommStatusCloud StartStopStatus
			SysOverVoltAlert CommAbn DCSurgeProtDeviceError GridConnectStatus`,
		"charger": `PlugWorkingStatus P Q UniCloudST CommStatusCloud ChgDhgP MonthlyRunTime ChgPileStatus CommStatus
			Plug1AlarmStatus Plug1BMSCurr Plug1BMSVolt Plug1ChgDhgCardNumber Plug1ChgDhgMode Plug1ChgDhgStartStopStatus Plug1ChgDhgStrategy Plug1ChgDhgTotalCost Plug1Curr
			Plug1CurrMeter Plug1CurrNegMeter Plug1CurrPosMeter Plug1CurrSOC Plug1Duration Plug1MeterReading Plug1P Plug1PreChgCurrPosMeter Plug1PreDhgCurrNegMeter
			Plug1RemainingDuration Plug1ReservationFlag Plug1ReservationStartTime Plug1ReservationTimeout Plug1StartMeter Plug1StartMethod Plug1StartSOC Plug1StartTime Plug1Status
			Plug1StopReason Plug1StrategyParameters Plug1Volt Plug2AlarmStatus Plug2BMSCurr Plug2BMSVolt Plug2ChgDhgCardNumber Plug2ChgDhgMode Plug2ChgDhgStartStopStatus
			Plug2ChgDhgStrategy Plug2ChgDhgTotalCost Plug2Curr Plug2CurrMeter Plug2CurrNegMeter Plug2CurrPosMeter Plug2CurrSOC Plug2Duration Plug2MeterReading
			Plug2P Plug2PreChgCurrPosMeter Plug2PreDhgCurrNegMeter Plug2RemainingDuration Plug2ReservationFlag Plug2ReservationStartTime Plug2ReservationTimeout Plug2StartMeter Plug2StartMethod
			Plug2StartSOC Plug2StartTime Plug2Status Plug2StopReason Plug2StrategyParameters Plug2Volt`,
		"ems": `SOC P CumulChgEng CumulDhgEng PSetReturn MaxDhgP MaxChgP BESSRunStatus ESSStartStopStatus
			LocalEmsComm LocalEmsControllerRunMode RemoteLocalSw UniCloudST CommStatusCloud ACPCtrlMode BMSRunStatus ChgDhgP CommStatus
			ConvStopCondition DCI DCP DCVolt FaultClearCmdReturnValue FaultClearReturn GridConnectStatus GridFreq HistoryInputEng
			HistoryOutputEng I IslandedCtrlMode PF PFSetReturn Q SOH StartStopStatus SysSwStatus
			TimeSynError U`,
		"ac": `AirConditionerMode OutletTemp CommStatusCloud UniCloudST MonthlyRunTime AtmosphericHumidity P Q CumulUsageEng
			CommStatus EnvTemp Fault StartStopStatus Temp WindSpeedMode`,
		"light":        `CommStatus CommStatusCloud lightOnOff`,
		"storageMeter": `EngPNeg EngPPos Ia P PF Q S Ua`,
		"line": `PDemand P I0OverCurrProt1 I0OverCurrProt2 AlarmTotal GenOperateSignal GndSwStatus I0OverCurrProt3 InstTrip
			OverCurrStg1Action OverCurrStg2Action OverLoadAction PTOpenCircuit QFClosePosition QFSpringUnch SecDcBrkTrip TotalIncident TruckStatus
			UnCmdTrip ZeroCurrStg1Action ZeroCurrStg2Action ZeroVoltAction DESLoadP UniCloudST CommStatusCloud QFOpenPosition EngPNegFlat
			EngPNegPeak EngPNegPeakMax EngPNegVal EngPPosFlat EngPPosPeak EngPPosPeakMax EngPPosVal BESChgDhgP CommStatus
			CtrlCircuitDisconnect EngPNeg EngPPos EngQNeg EngQPos Freq Ia Ib Ic
			LockoutRecloser MicroBreakerStatus MonthMaxDemand MonthMaxDemandTime MonthMinDemand MonthMinDemandTime Pa Payload Pb
			Pc PF PFa PFb PFc PNeg PPos Q Qa
			Qb Qc RecloserFullyChg S Sa Sb Sc TruckTestPos TruckWorkPos
			Ua Uab Ub Ubc Uc Uca`,
		"loadMeter": `EngPNegDeepVal EngPPosDeepVal MonthMaxDemand PDemand UniCloudST CommStatusCloud EngPNegFlat EngPNegPeak EngPNegPeakMax
			EngPNegVal EngPPosFlat EngPPosPeak EngPPosPeakMax EngPPosVal CapacitiveQEng CommFault CommStatus EngPNeg
			EngPPos EngQNeg EngQPos Freq I0 Ia Ib Ic InductiveQEng
			MaxPDemand MaxPDemandTime P Pa Pb Pc PF PFa PFb
			PFc PNeg PPos Q Qa Qb Qc RTPDemand S
			Sa Sb Sc Temp Ua Uab Ub Ubc Uc
			Uca`,
	}
	for kind, list := range want {
		if got := Codes(kind); !slices.Equal(got, strings.Fields(list)) {
			t.Errorf("%s codes = %v, want %v", kind, got, list)
		}
	}
	s := domain.Ningjia()
	if got := Topic(s); got != "/TT3nQawN/EIBjNE93/v2/report/publish" {
		t.Fatalf("Ningjia topic %s", got)
	}
	kinds := map[string]string{}
	for _, unit := range s.Units {
		for _, device := range unit.Devices {
			kinds[device.ID] = device.Kind
		}
		if unit.Feeder != nil {
			kinds[unit.Feeder.ID] = unit.Feeder.Kind
		}
	}
	for _, line := range s.Meters {
		kinds[line.ID] = line.Kind
	}
	st := domain.NewState(s, time.Date(2026, 1, 1, 0, 0, 0, 0, domain.China))
	domain.Advance(s, st, st.Time.Add(19*time.Hour))
	report := Encode(s, st, 1)
	points := 0
	for _, d := range report.Device {
		kind := kinds[d.ID]
		expected := strings.Fields(want[kind])
		if len(expected) == 0 || len(d.VS) != len(expected) {
			t.Fatalf("unknown/duplicate ID %s or wrong measurement count (%d)", d.ID, len(d.VS))
		}
		for i, v := range d.VS {
			if v.M != expected[i] {
				t.Errorf("device %s code[%d] = %q, want %q", d.ID, i, v.M, expected[i])
			}
		}
		delete(kinds, d.ID)
		points += len(d.VS)
	}
	if len(kinds) != 0 || len(report.Device) != 110 || points != 2135 {
		t.Fatalf("missing devices %v, got %d devices with %d data points", kinds, len(report.Device), points)
	}
	t.Logf("Ningjia: %d devices, %d data points", len(report.Device), points)
}
