package domain

import (
	"math"
	"testing"
)

func TestAdjacentPlansAroundMidnight(t *testing.T) {
	s := Ningjia()
	u := &s.Units[0]
	kw := u.Devices[0].RatedKW
	u.Plan = []Period{
		{Start: "22:00", End: "03:00", Power: -kw},
		{Start: "03:00", End: "22:00", Power: kw},
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("adjacent daily intervals should be valid: %v", err)
	}
	u.Plan[1].Start = "02:59"
	if s.Validate() == nil {
		t.Fatal("a one-minute overnight overlap was accepted")
	}
	u.Plan = []Period{{Start: "00:00", End: "24:00", Power: kw}}
	if err := s.Validate(); err != nil {
		t.Fatalf("full-day plan: %v", err)
	}
}

func TestStationRejectsInvalidTopologyAndLimits(t *testing.T) {
	for name, mutate := range map[string]func(*Station){
		"empty units":           func(s *Station) { s.Units = nil },
		"unsupported unit":      func(s *Station) { s.Units[0].Kind = "other" },
		"missing device":        func(s *Station) { s.Units[0].Devices = nil },
		"empty name":            func(s *Station) { s.Units[0].Devices[0].Name = " " },
		"duplicate feeder":      func(s *Station) { s.Units[0].Feeder.ID = s.Units[1].Feeder.ID },
		"non-storage device":    func(s *Station) { s.Units[0].Devices[0].Kind = "ac" },
		"non-load device":       func(s *Station) { s.Units[2].Devices[0].Kind = "ems" },
		"zero rating":           func(s *Station) { s.Units[0].Devices[0].RatedKW = 0 },
		"zero capacity":         func(s *Station) { s.Units[0].Devices[0].CapacityKWh = 0 },
		"nonfinite rating":      func(s *Station) { s.Units[0].Devices[0].RatedKW = math.Inf(1) },
		"SOC below minimum":     func(s *Station) { s.Units[0].Devices[0].InitialSOC = s.Units[0].MinSOC - 1 },
		"inverted SOC limits":   func(s *Station) { s.Units[0].MinSOC = s.Units[0].MaxSOC },
		"nonfinite power":       func(s *Station) { s.Units[0].Plan[0].Power = math.NaN() },
		"24h start":             func(s *Station) { s.Units[0].Plan[0].Start = "24:00" },
		"empty interval":        func(s *Station) { s.Units[0].Plan[0].End = s.Units[0].Plan[0].Start },
		"too many periods":      func(s *Station) { s.Units[0].Plan = make([]Period, 97) },
		"negative line share":   func(s *Station) { s.Meters[0].Share = -1 },
		"zero publish interval": func(s *Station) { s.Broker.Interval = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			s := Ningjia()
			mutate(&s)
			if s.Validate() == nil {
				t.Fatal("invalid station was accepted")
			}
		})
	}
}
