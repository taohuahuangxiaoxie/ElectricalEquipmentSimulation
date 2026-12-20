package domain

import (
	"slices"
	"time"
)

func (s Station) Clone() Station {
	s.Units = slices.Clone(s.Units)
	s.Meters = slices.Clone(s.Meters)
	for i := range s.Units {
		u := &s.Units[i]
		u.Devices = slices.Clone(u.Devices)
		u.Plan = slices.Clone(u.Plan)
		if u.Feeder != nil {
			f := *u.Feeder
			u.Feeder = &f
		}
	}
	return s
}

// Resume jumps over paused wall time without producing any power or energy in the gap.
func Resume(s Station, st *State, now time.Time) {
	prev, t := st.Time.In(China), now.In(China)
	month := t.Month() != prev.Month() || t.Year() != prev.Year()
	if month || t.Day() != prev.Day() {
		rollover(st, month)
	}
	st.Time = t
	dispatch(s, st, st.Time)
}

func (st State) Clone() *State {
	dup := func(m map[string]*Reading) map[string]*Reading {
		c := make(map[string]*Reading, len(m))
		for k, r := range m {
			v := *r
			c[k] = &v
		}
		return c
	}
	st.Devices = dup(st.Devices)
	st.Units = dup(st.Units)
	return &st
}

// Compatible reports whether old meter readings are valid under a new
// configuration. User-facing names, daily schedules and connectivity can
// change without resetting the battery or any cumulative meter.
func (s Station) Compatible(next Station) bool {
	equalDevice := func(a, b Device) bool {
		a.Name, b.Name = "", ""
		return a == b
	}
	if s.SiteID != next.SiteID || !slices.EqualFunc(s.Meters, next.Meters, equalDevice) {
		return false
	}
	return slices.EqualFunc(s.Units, next.Units, func(a, b Unit) bool {
		if a.ID != b.ID || a.Kind != b.Kind || a.MinSOC != b.MinSOC || a.MaxSOC != b.MaxSOC || !slices.EqualFunc(a.Devices, b.Devices, equalDevice) {
			return false
		}
		if a.Feeder == nil || b.Feeder == nil {
			return a.Feeder == b.Feeder
		}
		return equalDevice(*a.Feeder, *b.Feeder)
	})
}
