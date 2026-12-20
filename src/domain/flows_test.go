package domain

import (
	"testing"
	"time"
)

func mixedStation() Station {
	return Station{
		SiteID: "mixed", Name: "光储充站", Broker: Broker{Interval: 5},
		Units: []Unit{
			{ID: "ess", Name: "储能", Kind: "storage", MinSOC: 20, MaxSOC: 90,
				Devices: []Device{{ID: "battery", Name: "EMS", Kind: "ems", RatedKW: 50, CapacityKWh: 100, InitialSOC: 50}},
				Plan:    []Period{{"00:00", "02:00", 50}}},
			{ID: "load", Name: "负荷", Kind: "load",
				Devices: []Device{{ID: "ac", Name: "空调", Kind: "ac", RatedKW: 20}}},
			{ID: "pv", Name: "光伏", Kind: "pv",
				Devices: []Device{{ID: "i1", Name: "逆变器1", Kind: "inverter", RatedKW: 20},
					{ID: "i2", Name: "逆变器2", Kind: "inverter", RatedKW: 60}},
				Plan: []Period{{"00:15", "00:45", 30}, {"01:00", "01:30", 80}}},
			{ID: "ev", Name: "充电", Kind: "charger",
				Devices: []Device{{ID: "c1", Name: "充电桩1", Kind: "charger", RatedKW: 20},
					{ID: "c2", Name: "充电桩2", Kind: "charger", RatedKW: 60}},
				Plan: []Period{{"00:30", "01:15", 40}, {"01:15", "01:45", 20}}},
		},
	}
}

func TestPVAndChargerGridReversals(t *testing.T) {
	s := mixedStation()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, China)
	st, coarse := NewState(s, start), NewState(s, start)
	// The 00:36 SOC event reverses export before either schedule changes.
	for _, point := range []struct {
		minutes                    int
		grid, pv, charger, storage float64
	}{
		{0, -30, 0, 0, 50}, {15, -60, 30, 0, 50}, {30, -20, 30, 40, 50}, {36, 30, 30, 40, 0},
		{45, 60, 0, 40, 0}, {60, -20, 80, 40, 0}, {75, -40, 80, 20, 0}, {90, 40, 0, 20, 0},
		{105, 20, 0, 0, 0}, {120, 20, 0, 0, 0},
	} {
		Advance(s, st, start.Add(time.Duration(point.minutes)*time.Minute))
		checkNumber(t, st.Grid.Power, point.grid)
		checkNumber(t, st.Storage.Power, point.storage)
		checkNumber(t, st.PV.Power, point.pv)
		checkNumber(t, st.Charger.Power, point.charger)
		checkNumber(t, st.Devices["i1"].Power, point.pv/4)
		checkNumber(t, st.Devices["c2"].Power, point.charger*3/4)
		if b := Balance(s, st); !b.OK {
			t.Fatalf("minute %d: %+v", point.minutes, b)
		}
	}
	Advance(s, coarse, start.Add(2*time.Hour))
	for _, v := range []*State{st, coarse} {
		checkNumber(t, v.Storage.SOC, 20)
		checkNumber(t, v.Storage.Discharge, 30)
		checkNumber(t, v.PV.Generation, 55)
		checkNumber(t, v.PV.DayGeneration, 55)
		checkNumber(t, v.Devices["i1"].Generation, 13.75)
		checkNumber(t, v.Charger.Usage, 40)
		checkNumber(t, v.Charger.DayUsage, 40)
		checkNumber(t, v.Devices["c2"].Usage, 30)
		checkNumber(t, v.Charger.Discharge, 0)
		checkNumber(t, v.Load.Usage, 40)
		checkNumber(t, v.Grid.Discharge, 39.5)
		checkNumber(t, v.Grid.Usage, 34.5)
		checkNumber(t, v.MonthMaxDemand, 60)
		if !Balance(s, v).OK {
			t.Fatal("invalid balance after grid flow reversal")
		}
	}
	st.PV.DayGeneration++
	if b := Balance(s, st); b.OK || b.DayEnergyError != 1 || b.EnergyError != 0 {
		t.Fatalf("daily generation error undetected: %+v", b)
	}
}

func TestChargingSessionAndDayRollover(t *testing.T) {
	s := mixedStation()
	s.Units[2].Plan = []Period{{"23:00", "23:30", 10}, {"00:00", "01:00", 10}}
	s.Units[3].Plan = []Period{{"23:30", "00:05", 40}, {"00:05", "00:30", 20}}
	start := time.Date(2026, 1, 31, 23, 0, 0, 0, China)
	st := NewState(s, start)
	Advance(s, st, start.Add(75*time.Minute))
	c := st.Devices["c1"]
	if c.ChargingSince != start.Add(30*time.Minute).UnixMilli() {
		t.Fatal("continuous session lost across midnight or setpoint change")
	}
	checkNumber(t, c.SessionHours, 0.75)
	checkNumber(t, c.MonthHours, 0.25)
	checkNumber(t, c.SessionUsage, (35*10+10*5)/60.0)
	checkNumber(t, st.Charger.DayUsage, (5*40+10*20)/60.0)
	checkNumber(t, st.PV.DayGeneration, 2.5)
	checkNumber(t, st.PV.Generation, 7.5)
	if !Balance(s, st).OK {
		t.Fatal("daily balance failed across midnight")
	}
	previous := c.Usage
	Resume(s, st, start.Add(80*time.Minute))
	if c.ChargingSince != st.Time.UnixMilli() || c.SessionUsage != 0 || c.Usage != previous {
		t.Fatal("a real-time pause should interrupt the ongoing session without billing the gap")
	}
	Advance(s, st, start.Add(90*time.Minute))
	checkNumber(t, c.Usage, previous+5.0/6)
	if c.Power != 0 || c.ChargingSince != 0 || c.SessionUsage != 0 || c.SessionHours != 0 {
		t.Fatal("stale session on idle charger")
	}
}

func TestGridDisabledKeepsStorageChecks(t *testing.T) {
	s := mixedStation()
	off := s.Clone()
	off.GridDisabled = true
	if s.Compatible(off) || off.Compatible(s) {
		t.Fatal("changed grid mode retained previous grid counters")
	}
	if !off.Compatible(off.Clone()) {
		t.Fatal("identical topology triggered reset")
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, China)
	st := NewState(off, start)
	Advance(off, st, start.Add(90*time.Minute))
	if st.Grid != (Reading{}) || st.MonthMaxDemand != 0 || !Balance(off, st).OK {
		t.Fatal("disabled grid must neither meter nor validate site flows")
	}
	checkNumber(t, st.Storage.SOC, 20)
	checkNumber(t, st.Charger.Usage, 35)
	checkNumber(t, st.PV.Generation, 55)
	st.Devices["battery"].SOC++
	if b := Balance(off, st); b.OK || b.SOCError != 1 {
		t.Fatalf("missed storage inventory fault: %+v", b)
	}
}

func TestPVAndChargerValidationAndIdleDefaults(t *testing.T) {
	for _, i := range []int{2, 3} {
		s := mixedStation()
		u := &s.Units[i]
		u.Feeder = &Device{ID: "feed", Name: "额外馈线", Kind: u.Kind + "Meter"}
		if s.Validate() == nil {
			t.Errorf("accepted %s feeder", u.Kind)
		}
		u.Feeder = nil
		deviceKind := u.Devices[0].Kind
		u.Devices[0].Kind = "ems"
		if s.Validate() == nil {
			t.Errorf("accepted EMS on %s", u.Kind)
		}
		u.Devices[0].Kind = deviceKind
		start := time.Date(2026, 1, 1, 0, 0, 0, 0, China)
		for _, plan := range [][]Period{nil, {{"00:00", "24:00", -10}}} {
			u.Plan = plan
			if (s.Validate() == nil) != (plan == nil) {
				t.Errorf("incorrect plan validation for %s", u.Kind)
			}
			// Defense in depth: even an unvalidated negative plan cannot
			// turn a charger into a source or an inverter into a load.
			st := NewState(s, start)
			Advance(s, st, start.Add(time.Hour))
			r := st.Units[u.ID]
			if r.Power != 0 || r.Target != 0 || r.Generation != 0 || r.Usage != 0 || r.Discharge != 0 {
				t.Errorf("%s flowed without a valid positive plan: %+v", u.Kind, r)
			}
		}
	}
}

func TestPVGenerationTracksLocalClockHour(t *testing.T) {
	s := mixedStation()
	s.Units[2].Plan = []Period{{"23:30", "02:00", 40}}
	start := time.Date(2026, 1, 31, 23, 30, 0, 0, China)
	st := NewState(s, start)
	Advance(s, st, start.Add(45*time.Minute))
	checkNumber(t, st.PV.Generation, 30)
	checkNumber(t, st.PV.DayGeneration, 10)
	checkNumber(t, st.PV.HourGeneration, 10)
	checkNumber(t, st.PV.GenerationHours, 0.75)
	checkNumber(t, st.PV.MonthHours, 0.25)
	Advance(s, st, start.Add(90*time.Minute))
	checkNumber(t, st.PV.DayGeneration, 40)
	checkNumber(t, st.PV.HourGeneration, 0)
	checkNumber(t, st.Devices["i1"].GenerationHours, 1.5)
	Advance(s, st, start.Add(105*time.Minute))
	checkNumber(t, st.PV.HourGeneration, 10)
	checkNumber(t, st.Units["pv"].HourGeneration, 10)
	checkNumber(t, st.Devices["i1"].HourGeneration, 2.5)
	Resume(s, st, start.Add(170*time.Minute))
	checkNumber(t, st.PV.HourGeneration, 0)
	checkNumber(t, st.PV.GenerationHours, 1.75)
	checkNumber(t, st.PV.Generation, 70)
	checkNumber(t, st.PV.DayGeneration, 50)
}

func TestChargerTurnoverDoesNotResetMeter(t *testing.T) {
	s := mixedStation()
	s.Units[3].Devices = []Device{{ID: "evse", Name: "单枪充电桩", Kind: "charger", RatedKW: 120, CapacityKWh: 20}}
	s.Units[3].Plan = []Period{{"00:00", "01:00", 120}, {"01:00", "02:00", 60}}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, China)
	st := NewState(s, start)
	r := st.Devices["evse"]
	checkNumber(t, r.SOC, 20)
	Advance(s, st, start.Add(3*time.Minute))
	checkNumber(t, r.SessionUsage, 6)
	checkNumber(t, r.SOC, 50)
	Advance(s, st, start.Add(450*time.Second))
	checkNumber(t, r.SOC, 20)
	checkNumber(t, r.Usage, 15)
	checkNumber(t, r.SessionUsage, 0)
	if r.ChargingSince != st.Time.UnixMilli() {
		t.Fatal("incorrect start time at exact turnover")
	}
	// Multiple turnovers in one tick must match many small steps.
	bulk := NewState(s, start)
	end := start.Add(93 * time.Minute)
	Advance(s, bulk, end)
	for st.Time.Before(end) {
		Advance(s, st, st.Time.Add(10*time.Second))
	}
	for _, item := range []*State{st, bulk} {
		r := item.Devices["evse"]
		checkNumber(t, r.Usage, 153)
		checkNumber(t, r.SessionUsage, 3)
		checkNumber(t, r.SessionHours, 0.05)
		checkNumber(t, r.SOC, 35)
		checkNumber(t, item.Charger.Usage, 153)
		checkNumber(t, item.Charger.Discharge, 0)
		if r.ChargingSince != start.Add(90*time.Minute).UnixMilli() || !Balance(s, item).OK {
			t.Fatalf("unexpected active vehicle: %+v", r)
		}
	}
	Advance(s, st, start.Add(2*time.Hour))
	checkNumber(t, r.Usage, 180)
	checkNumber(t, r.SOC, 0)
	checkNumber(t, r.SessionHours, 0)
	s.Units[3].Devices[0].CapacityKWh = -1
	if s.Validate() == nil {
		t.Fatal("accepted negative vehicle capacity")
	}
}
