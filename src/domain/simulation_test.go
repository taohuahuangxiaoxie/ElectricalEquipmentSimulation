package domain

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestMinute(t *testing.T) {
	for s, want := range map[string]int{
		"00:00": 0, "04:15": 255, "23:59": 1439, "24:00": 1440,
		"": -1, "24:01": -1, "03:60": -1, "0:20": -1, "08.15": -1,
	} {
		if got := Minute(s); got != want {
			t.Errorf("Minute(%q) = %d, want %d", s, got, want)
		}
	}
}

func testStation() Station {
	return Station{Units: []Unit{
		{
			ID: "ess", Kind: "storage", MinSOC: 20, MaxSOC: 90,
			Devices: []Device{{ID: "a", Kind: "ems", RatedKW: 50, CapacityKWh: 100, InitialSOC: 50}},
			Feeder:  &Device{ID: "storageMeter", Kind: "storageMeter"},
			Plan:    []Period{{Start: "00:00", End: "24:00", Power: 50}},
		},
		{
			ID: "demand", Kind: "load",
			Devices: []Device{{ID: "ac", Kind: "ac", RatedKW: 15}, {ID: "lamp", Kind: "light", RatedKW: 5}},
			Feeder:  &Device{ID: "loadMeter", Kind: "loadMeter"},
		},
	}}
}

func checkNumber(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > 1e-8 {
		t.Errorf("got %.12f, want %.12f", got, want)
	}
}

func TestSOCFloorInsideStepReversesGridFlow(t *testing.T) {
	s := testStation()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, China)
	st := NewState(s, start)
	checkNumber(t, st.Grid.Power, -30)
	checkNumber(t, st.Load.Power, 20)
	// 36 minutes at 50 kW discharge against 20 kW load. After the lower
	// bound is reached the remaining 84 minutes import at 20 kW.
	Advance(s, st, start.Add(2*time.Hour))
	checkNumber(t, st.Storage.Power, 0)
	checkNumber(t, st.Storage.Target, 50)
	checkNumber(t, st.Storage.SOC, 20)
	checkNumber(t, st.Storage.Discharge, 30)
	checkNumber(t, st.Storage.DischargeBands[4], 30)
	checkNumber(t, st.Storage.MonthHours, 0.6)
	checkNumber(t, st.Grid.Power, 20)
	checkNumber(t, st.Grid.Discharge, 18)
	checkNumber(t, st.Grid.Usage, 28)
	checkNumber(t, st.MonthMaxDemand, 20)
	checkNumber(t, st.Grid.MonthMinDemand, 0)
	checkNumber(t, st.Grid.MonthMaxDemand, 20)
	if st.Grid.MonthMinDemandTime != start.UnixMilli() ||
		st.Grid.MonthMaxDemandTime != start.Add(36*time.Minute).UnixMilli() {
		t.Fatalf("grid demand timestamps must reflect the actual SOC limit event: %+v", st.Grid)
	}
	checkNumber(t, st.Load.DayUsage, 40)
	checkNumber(t, st.Devices["ac"].Usage, 30)
	checkNumber(t, st.Devices["lamp"].Usage, 10)
	if *st.Devices["storageMeter"] != st.Storage || *st.Devices["loadMeter"] != st.Load {
		t.Fatal("a feeder must match its entire unit")
	}
	held := st.Storage
	Advance(s, st, start.Add(3*time.Hour))
	if held != st.Storage {
		t.Fatal("battery must remain idle at its SOC floor")
	}
}

func TestOvernightChargeCeilingAndDirectionChange(t *testing.T) {
	s := testStation()
	s.Units[0].Plan = []Period{
		{Start: "23:30", End: "00:30", Power: -50},
		{Start: "00:30", End: "01:00", Power: 30},
	}
	s.Units[1].Plan = []Period{{Start: "23:00", End: "24:00", Power: 20}}
	// UTC input: check that plans and counters use Beijing local time.
	start := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	st := NewState(s, start)
	checkNumber(t, st.Storage.Power, 0)
	Advance(s, st, start.Add(30*time.Minute))
	checkNumber(t, st.Storage.Power, -50)
	checkNumber(t, st.Storage.Charge, 0)
	checkNumber(t, st.MonthMaxDemand, 70)
	Advance(s, st, start.Add(time.Hour))
	checkNumber(t, st.Load.DayUsage, 0)
	checkNumber(t, st.Load.Usage, 20)
	checkNumber(t, st.Devices["ac"].MonthHours, 0)
	checkNumber(t, st.Storage.DayCharge, 0)
	checkNumber(t, st.Storage.ChargeBands[2], 25)
	checkNumber(t, st.MonthMaxDemand, 50)
	checkNumber(t, st.Grid.MonthMinDemand, 50)
	checkNumber(t, st.Load.MonthMaxDemand, 0)
	if st.Grid.MonthMaxDemandTime != st.Time.UnixMilli() || st.Load.MonthMinDemandTime != st.Time.UnixMilli() {
		t.Fatal("demand timestamps did not reset at local midnight on the first of the month")
	}
	Advance(s, st, start.Add(78*time.Minute))
	checkNumber(t, st.Storage.Power, 0)
	checkNumber(t, st.Storage.SOC, 90)
	checkNumber(t, st.Storage.Charge, 40)
	checkNumber(t, st.Storage.DayCharge, 15)
	checkNumber(t, st.Storage.ChargeBands[4], 15)
	Advance(s, st, start.Add(90*time.Minute))
	checkNumber(t, st.Storage.Power, 30)
	checkNumber(t, st.Storage.SOC, 90)
	Advance(s, st, start.Add(2*time.Hour))
	checkNumber(t, st.Storage.Power, 0)
	checkNumber(t, st.Storage.Discharge, 15)
	checkNumber(t, st.Storage.SOC, 75)
	checkNumber(t, st.Storage.MonthHours, 0.8)
	checkNumber(t, st.Grid.Usage, 60)
	checkNumber(t, st.Grid.DayUsage, 15)
	checkNumber(t, st.Grid.DayDischarge, 15)
}

func TestRedistributeAndWeightByCapacity(t *testing.T) {
	s := testStation()
	s.Units[0].MinSOC = 25
	s.Units[0].Devices = []Device{
		{ID: "a", Kind: "ems", RatedKW: 2, CapacityKWh: 4, InitialSOC: 50},
		{ID: "b", Kind: "ems", RatedKW: 6, CapacityKWh: 24, InitialSOC: 50},
	}
	s.Units[0].Plan[0].Power = 4
	s.Units = append(s.Units, Unit{
		ID: "reserve", Kind: "storage", MinSOC: 20, MaxSOC: 90,
		Devices: []Device{{ID: "c", Kind: "ems", RatedKW: 10, CapacityKWh: 12, InitialSOC: 75}},
	})
	start := time.Date(2026, 1, 1, 17, 30, 0, 0, China)
	st := NewState(s, start)
	checkNumber(t, st.Devices["a"].Power, 1)
	checkNumber(t, st.Devices["b"].Power, 3)
	checkNumber(t, st.Devices["c"].Power, 0)
	Advance(s, st, start.Add(90*time.Minute))
	checkNumber(t, st.Devices["a"].Power, 0)
	checkNumber(t, st.Devices["a"].SOC, 25)
	checkNumber(t, st.Devices["a"].Discharge, 1)
	checkNumber(t, st.Devices["b"].Power, 4)
	checkNumber(t, st.Devices["b"].Discharge, 5)
	checkNumber(t, st.Units["ess"].SOC, 100.0*8/28)
	checkNumber(t, st.Storage.SOC, 100.0*17/40)
	checkNumber(t, st.Storage.DischargeBands[1], 2)
	checkNumber(t, st.Storage.DischargeBands[0], 4)
	if *st.Devices["storageMeter"] != *st.Units["ess"] {
		t.Fatal("storage feeder must exclude the second unit")
	}
	// Same-time reconfiguration refreshes power but never changes counters.
	s.Units[0].Plan[0].Power = 8
	Advance(s, st, st.Time)
	checkNumber(t, st.Storage.Power, 6)
	checkNumber(t, st.Storage.Discharge, 6)
	Advance(s, st, start)
	checkNumber(t, st.Storage.Discharge, 6)
	if st.Time.Before(start.Add(90 * time.Minute)) {
		t.Fatal("clock moved backwards")
	}
}

func TestCoarseAdvanceMatchesShortTicksAndPersistedState(t *testing.T) {
	s := testStation()
	s.Units[0].Plan = []Period{
		{Start: "22:30", End: "01:10", Power: -32.8},
		{Start: "02:21", End: "05:45", Power: 28.3},
		{Start: "12:15", End: "13:27", Power: -26.9},
		{Start: "18:00", End: "20:00", Power: 20.8},
	}
	s.Units[1].Plan = []Period{{Start: "07:27", End: "22:00", Power: 12.3}}
	start := time.Date(2026, 3, 31, 11, 32, 22, 871000000, China)
	end := start.Add(52*time.Hour + 13*time.Minute)
	chunk, tick := NewState(s, start), NewState(s, start)
	Advance(s, chunk, end)
	for at := start.Add(37 * time.Second); at.Before(end); at = at.Add(37 * time.Second) {
		Advance(s, tick, at)
	}
	data, err := json.Marshal(tick)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	Advance(s, &restored, end)
	checkNumber(t, restored.Storage.SOC, chunk.Storage.SOC)
	checkNumber(t, restored.Storage.Charge, chunk.Storage.Charge)
	checkNumber(t, restored.Storage.Discharge, chunk.Storage.Discharge)
	checkNumber(t, restored.Storage.MonthHours, chunk.Storage.MonthHours)
	checkNumber(t, restored.Storage.DayDischarge, chunk.Storage.DayDischarge)
	checkNumber(t, restored.Load.Usage, chunk.Load.Usage)
	checkNumber(t, restored.Grid.Usage, chunk.Grid.Usage)
	checkNumber(t, restored.Grid.Discharge, chunk.Grid.Discharge)
	checkNumber(t, restored.Grid.DayUsage, chunk.Grid.DayUsage)
	checkNumber(t, restored.MonthMaxDemand, chunk.MonthMaxDemand)
	checkNumber(t, chunk.Grid.Usage+chunk.Storage.Discharge,
		chunk.Load.Usage+chunk.Storage.Charge+chunk.Grid.Discharge)
	if *restored.Devices["storageMeter"] != *restored.Units["ess"] {
		t.Fatal("restoring JSON must preserve feeder aggregation")
	}
}

// Multiple units can be simultaneously charging and discharging. Grid metering
// must first net all instantaneous power, then integrate import/export separately.
func TestEnergyConservationAcrossMonth(t *testing.T) {
	s := testStation()
	s.Units[0].Plan = []Period{
		{Start: "00:30", End: "05:30", Power: -47.8},
		{Start: "07:00", End: "13:00", Power: 38},
		{Start: "16:00", End: "18:00", Power: -25},
		{Start: "18:00", End: "22:00", Power: 46.32},
	}
	s.Units = append(s.Units, Unit{
		ID: "second", Kind: "storage", MinSOC: 15, MaxSOC: 95,
		Devices: []Device{
			{ID: "b", Kind: "ems", RatedKW: 13, CapacityKWh: 40, InitialSOC: 80},
			{ID: "c", Kind: "ems", RatedKW: 17, CapacityKWh: 28, InitialSOC: 21},
		},
		Plan: []Period{
			{Start: "22:35", End: "01:45", Power: 12.2},
			{Start: "07:30", End: "12:20", Power: -27.6},
			{Start: "14:30", End: "16:50", Power: 29.8},
			{Start: "18:20", End: "21:55", Power: -19.1},
		},
	})
	start := time.Date(2026, 1, 30, 23, 45, 4, 700000000, China)
	end := start.AddDate(0, 0, 35)
	full, steps := NewState(s, start), NewState(s, start)
	Advance(s, full, end)
	for n := 0; steps.Time.Before(end); n++ {
		next := steps.Time.Add(time.Duration(1+(n*491)%2431) * time.Second)
		if next.After(end) {
			next = end
		}
		before := steps.Grid
		Advance(s, steps, next)
		if b := Balance(s, steps); !b.OK {
			t.Fatalf("balance failed at %v: %+v", next, b)
		}
		storage, load, grid := steps.Storage, steps.Load, steps.Grid
		if grid.Usage < before.Usage || grid.Discharge < before.Discharge {
			t.Fatalf("non-monotonic grid meter at %v", next)
		}
		checkNumber(t, grid.Power+storage.Power, load.Power)
		checkNumber(t, grid.Usage+storage.Discharge, load.Usage+storage.Charge+grid.Discharge)
		checkNumber(t, grid.DayUsage+storage.DayDischarge, load.DayUsage+storage.DayCharge+grid.DayDischarge)
		for i := range grid.ChargeBands {
			checkNumber(t, grid.ChargeBands[i]+storage.DischargeBands[i],
				load.ChargeBands[i]+storage.ChargeBands[i]+grid.DischargeBands[i])
		}
		for _, u := range s.Units {
			for _, d := range u.Devices {
				r := steps.Devices[d.ID]
				if math.Abs(r.Power) > d.RatedKW {
					t.Fatalf("%s exceeds rating at %v", d.ID, next)
				}
				if u.Kind == "storage" {
					checkNumber(t, (r.SOC-d.InitialSOC)*d.CapacityKWh/100, r.Charge-r.Discharge)
					if r.SOC < u.MinSOC || r.SOC > u.MaxSOC {
						t.Fatalf("%s exceeds SOC range at %v", d.ID, next)
					}
				}
			}
		}
		if t.Failed() {
			t.Fatalf("balance failed at %v", next)
		}
	}
	if full.Grid.Discharge <= 0 || full.Grid.Usage <= 0 {
		t.Fatal("expected both export and import")
	}
	checkNumber(t, steps.Grid.Discharge, full.Grid.Discharge)
	checkNumber(t, steps.Grid.Usage, full.Grid.Usage)
	checkNumber(t, steps.Storage.SOC, full.Storage.SOC)
	checkNumber(t, steps.MonthMaxDemand, full.MonthMaxDemand)
	checkNumber(t, steps.Grid.DayUsage, full.Grid.DayUsage)
	checkNumber(t, steps.Grid.DayDischarge, full.Grid.DayDischarge)
	var imports, exports float64
	for i := range full.Grid.ChargeBands {
		checkNumber(t, steps.Grid.ChargeBands[i], full.Grid.ChargeBands[i])
		checkNumber(t, steps.Grid.DischargeBands[i], full.Grid.DischargeBands[i])
		imports += full.Grid.ChargeBands[i]
		exports += full.Grid.DischargeBands[i]
	}
	checkNumber(t, imports, full.Grid.Usage)
	checkNumber(t, exports, full.Grid.Discharge)
}

func TestDemandExtremaTrackFirstOccurrenceAndCoincidentLoad(t *testing.T) {
	s := testStation()
	s.Units[0].Plan = nil
	s.Units[1].Plan = []Period{
		{Start: "00:00", End: "01:30", Power: 12},
		{Start: "01:30", End: "02:20", Power: 20},
		{Start: "02:20", End: "03:00", Power: 8},
		{Start: "03:00", End: "04:00", Power: 20},
	}
	s.Units = append(s.Units, Unit{
		ID: "extra", Kind: "load",
		Devices: []Device{{ID: "secondary", Kind: "loadMeter", RatedKW: 10}},
		Plan:    []Period{{Start: "01:00", End: "01:30", Power: 10}},
	})
	start := time.Date(2026, 8, 1, 0, 0, 0, 0, China)
	st := NewState(s, start)
	Advance(s, st, start.Add(225*time.Minute))
	check := func(r *Reading, high, low float64, highMinute, lowMinute int) {
		t.Helper()
		checkNumber(t, r.MonthMaxDemand, high)
		checkNumber(t, r.MonthMinDemand, low)
		if r.MonthMaxDemandTime != start.Add(time.Duration(highMinute)*time.Minute).UnixMilli() ||
			r.MonthMinDemandTime != start.Add(time.Duration(lowMinute)*time.Minute).UnixMilli() {
			t.Errorf("unexpected timing: %+v", r)
		}
	}
	check(st.Devices["ac"], 15, 6, 90, 140)
	check(st.Devices["loadMeter"], 20, 8, 90, 140)
	check(st.Units["demand"], 20, 8, 90, 140)
	check(st.Devices["secondary"], 10, 0, 60, 0)
	check(&st.Load, 22, 8, 60, 140)
	check(&st.Grid, 22, 8, 60, 140)
}

func TestBalanceDetectsIndependentErrors(t *testing.T) {
	s := testStation()
	s.Units[0].Devices = append(s.Units[0].Devices,
		Device{ID: "b", Kind: "ems", RatedKW: 50, CapacityKWh: 50, InitialSOC: 70})
	start := time.Date(2026, 8, 1, 0, 0, 0, 0, China)
	st := NewState(s, start)
	Advance(s, st, start.Add(30*time.Minute))
	if b := Balance(s, st); !b.OK {
		t.Fatalf("expected balanced state: %+v", b)
	}
	st.Grid.Power -= 3.5
	if b := Balance(s, st); b.OK || b.PowerError != -3.5 {
		t.Fatalf("undetected power mismatch: %+v", b)
	}
	st.Grid.Power += 3.5
	st.Grid.Usage += 2.75
	if b := Balance(s, st); b.OK || b.EnergyError != 2.75 {
		t.Fatalf("undetected meter mismatch: %+v", b)
	}
	st.Grid.Usage -= 2.75
	st.Devices["a"].SOC += 1
	st.Devices["b"].SOC -= 2
	b := Balance(s, st)
	if b.OK {
		t.Fatal("battery errors of equal and opposite energy cancelled")
	}
	checkNumber(t, b.SOCError, 1)
	st.Devices["a"].SOC -= 1
	st.Devices["b"].SOC += 2
	st.Grid.Usage += 1e-9
	if !Balance(s, st).OK {
		t.Fatal("roundoff should not fail the check")
	}
	delete(st.Devices, "b")
	if Balance(s, st).OK || Balance(s, nil).OK {
		t.Fatal("incomplete state passed balance check")
	}
}

func TestNingjiaBalanceEveryMinute(t *testing.T) {
	s := Ningjia()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(s.Units) != 6 || s.Units[4].Kind != "pv" || s.Units[5].Kind != "charger" {
		t.Fatal("expected six Ningjia units, including solar and vehicle charging")
	}
	start := time.Date(2026, 12, 20, 0, 0, 0, 0, China)
	st := NewState(s, start)
	for minute := 1; minute <= 1440; minute++ {
		Advance(s, st, start.Add(time.Duration(minute)*time.Minute))
		if b := Balance(s, st); !b.OK {
			t.Fatalf("Ningjia at %v: %+v", st.Time, b)
		}
		// Independent check against physical devices only, excluding all
		// feeders and derived unit readings to catch any double counting.
		var netPower, netEnergy float64
		for _, u := range s.Units {
			for _, d := range u.Devices {
				r := st.Devices[d.ID]
				switch u.Kind {
				case "storage":
					netPower -= r.Power
					netEnergy += (r.SOC - d.InitialSOC) * d.CapacityKWh / 100
				case "pv":
					netPower -= r.Power
					netEnergy -= r.Generation
				case "load", "charger":
					netPower += r.Power
					netEnergy += r.Usage
				}
			}
		}
		checkNumber(t, st.Grid.Power, netPower)
		checkNumber(t, st.Grid.Usage-st.Grid.Discharge, netEnergy)
		if t.Failed() {
			t.Fatalf("grid and equipment disagree at %v", st.Time)
		}
	}
	// Independent integrals of the default daily plans. At 14:44:48 the
	// 206 kWh battery fills and the grid reverses from import to export
	// within the same hourly PV interval.
	checkNumber(t, st.Load.Usage, 2344.24)
	checkNumber(t, st.PV.Generation, 2228)
	checkNumber(t, st.PV.GenerationHours, 12)
	checkNumber(t, st.Charger.Usage, 315)
	checkNumber(t, st.Storage.Charge, 520.384)
	checkNumber(t, st.Storage.Discharge, 671.168)
	checkNumber(t, st.Grid.Usage, 858.650666666667)
	checkNumber(t, st.Grid.Discharge, 578.194666666667)
	day := NewState(s, start)
	Advance(s, day, start.Add(24*time.Hour))
	checkNumber(t, st.Grid.Usage, day.Grid.Usage)
	checkNumber(t, st.Grid.Discharge, day.Grid.Discharge)
	checkNumber(t, st.Storage.SOC, day.Storage.SOC)
	checkNumber(t, st.Load.Usage, day.Load.Usage)
	checkNumber(t, st.PV.Generation, day.PV.Generation)
	checkNumber(t, st.Charger.Usage, day.Charger.Usage)
	t.Logf("Ningjia 24 h: load %.6f, PV %.6f, EV %.6f, charge %.6f, discharge %.6f, import %.6f, export %.6f kWh",
		st.Load.Usage, st.PV.Generation, st.Charger.Usage, st.Storage.Charge, st.Storage.Discharge, st.Grid.Usage, st.Grid.Discharge)
}
