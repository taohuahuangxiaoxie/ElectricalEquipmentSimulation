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

// Ordered 遥测 and 遥信 lists read from Ningjia device configuration.
// Deliberately exclude writable 遥调 and 遥控 controls.
func TestNingjiaPlatformMapping(t *testing.T) {
	want := map[string]string{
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
		kinds[unit.Feeder.ID] = unit.Feeder.Kind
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
	if len(kinds) != 0 || len(report.Device) != 108 || points != 1864 {
		t.Fatalf("missing devices %v, got %d devices with %d data points", kinds, len(report.Device), points)
	}
	t.Logf("Ningjia: %d devices, %d data points", len(report.Device), points)
}
