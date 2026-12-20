package domain

import (
	"math"
	"time"
)

// Minute parses HH:mm in [00:00,24:00]. The end of the day is only valid
// as the end of a plan. Validation of that context belongs to the caller.
func Minute(s string) int {
	if s == "24:00" {
		return 1440
	}
	if len(s) != 5 {
		return -1
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

// NewState initializes a validated station at the chosen simulation time.
// Initial SOC is the SOC at that instant, with no inferred historical energy.
func NewState(s Station, at time.Time) *State {
	st := &State{
		Time:    at.In(China),
		Devices: make(map[string]*Reading),
		Units:   make(map[string]*Reading),
	}
	for _, u := range s.Units {
		st.Units[u.ID] = &Reading{}
		for _, d := range u.Devices {
			st.Devices[d.ID] = &Reading{SOC: d.InitialSOC}
		}
	}
	dispatch(s, st, st.Time)
	return st
}

// Advance integrates [st.Time, to) and refreshes instantaneous readings at to.
// A backwards clock adjustment never subtracts from a cumulative meter.
func Advance(s Station, st *State, to time.Time) {
	if to.Before(st.Time) {
		return
	}
	st.Time = st.Time.In(China)
	to = to.In(China)
	for st.Time.Before(to) {
		end, band := nextBoundary(s, st.Time)
		if end.After(to) {
			end = to
		}
		// Between timetable changes, the only events are batteries reaching
		// a limit. Re-dispatch immediately then: net grid flow can reverse.
		for left := end.Sub(st.Time).Hours(); left > 0; {
			// The demand extremum may be reached partway through this step.
			at := end.Add(-time.Duration(math.Round(left * float64(time.Hour))))
			hours := min(left, dispatch(s, st, at))
			integrate(s, st, hours, band)
			left -= hours
		}
		if end.Day() != st.Time.Day() {
			rollover(st, end.Month() != st.Time.Month())
		}
		st.Time = end
	}
	dispatch(s, st, st.Time)
}

// Simulation-only tariff example, one entry per two hours from local midnight.
// 0 尖, 1 峰, 2 平, 3 谷, 4 深谷.
func nextBoundary(s Station, at time.Time) (time.Time, int) {
	bands := [...]int{4, 4, 3, 3, 2, 1, 2, 2, 1, 0, 1, 2}
	slot := at.Hour() / 2
	now, next := at.Hour()*60+at.Minute(), (slot+1)*120
	for _, u := range s.Units {
		for _, p := range u.Plan {
			for _, minute := range [...]int{Minute(p.Start), Minute(p.End)} {
				if minute > now && minute < next {
					next = minute
				}
			}
		}
	}
	return time.Date(at.Year(), at.Month(), at.Day(), 0, next, 0, 0, China), bands[slot]
}

func requestedPower(u Unit, minute int, rated float64) float64 {
	if u.Kind == "load" && len(u.Plan) == 0 {
		return rated
	}
	for _, p := range u.Plan {
		a, b := Minute(p.Start), Minute(p.End)
		if (a <= minute && minute < b) || (b < a && (a <= minute || minute < b)) {
			return p.Power
		}
	}
	return 0
}

func canRun(u Unit, target, soc float64) bool {
	if u.Kind == "load" {
		return target > 0
	}
	return (target > 0 && soc > u.MinSOC) || (target < 0 && soc < u.MaxSOC)
}

// timeToLimit is only called for a battery with nonzero actual power.
func timeToLimit(u Unit, d Device, r *Reading) float64 {
	limit := u.MinSOC
	if r.Power < 0 {
		limit = u.MaxSOC
	}
	return (r.SOC - limit) * d.CapacityKWh / (100 * r.Power)
}

// Dispatch a unit target in proportion to eligible ratings. An idle battery at
// a limit remains available to a subsequent plan in the opposite direction.
func dispatch(s Station, st *State, at time.Time) float64 {
	st.Storage.resetAggregate()
	st.Load.resetAggregate()
	minute := at.Hour()*60 + at.Minute()
	untilLimit, siteCapacity := math.Inf(1), 0.0
	for _, u := range s.Units {
		var rated, available, capacity float64
		for _, d := range u.Devices {
			rated += d.RatedKW
		}
		target := requestedPower(u, minute, rated)
		for _, d := range u.Devices {
			if canRun(u, target, st.Devices[d.ID].SOC) {
				available += d.RatedKW
			}
		}

		unit := st.Units[u.ID]
		unit.resetAggregate()
		unit.Target = target
		for _, d := range u.Devices {
			r := st.Devices[d.ID]
			r.Power, r.Target = 0, 0
			if rated > 0 {
				r.Target = target * (d.RatedKW / rated)
			}
			if available > 0 && canRun(u, target, r.SOC) {
				fraction := min(1, math.Abs(target)/available)
				r.Power = math.Copysign(d.RatedKW*fraction, target)
			}
			if u.Kind == "storage" {
				capacity += d.CapacityKWh
				unit.SOC += r.SOC * d.CapacityKWh
				if r.Power != 0 {
					untilLimit = min(untilLimit, timeToLimit(u, d, r))
				}
			} else {
				r.observeDemand(at)
			}
			unit.sum(r)
		}
		if u.Kind == "storage" {
			st.Storage.SOC += unit.SOC
			siteCapacity += capacity
			if capacity > 0 {
				unit.SOC /= capacity
			}
			st.Storage.sum(unit)
			st.Storage.Target += target
		} else {
			unit.observeDemand(at)
			st.Load.sum(unit)
			st.Load.Target += target
		}
		if u.Feeder != nil {
			// A feeder measures the entire unit. It is never another participant.
			st.Devices[u.Feeder.ID] = unit
		}
	}
	if siteCapacity > 0 {
		st.Storage.SOC /= siteCapacity
	}
	st.Grid.Power = st.Load.Power - st.Storage.Power
	st.Grid.Target = st.Load.Target - st.Storage.Target
	st.Load.observeDemand(at)
	st.Grid.observeDemand(at)
	st.MonthMaxDemand = st.Grid.MonthMaxDemand
	return untilLimit
}

// Device totals can be added directly. Operating hours and demand extrema
// belong to the aggregate meter and have to be tracked independently.
func (r *Reading) resetAggregate() {
	*r = Reading{
		MonthHours:         r.MonthHours,
		MonthMaxDemand:     r.MonthMaxDemand,
		MonthMinDemand:     r.MonthMinDemand,
		MonthMaxDemandTime: r.MonthMaxDemandTime,
		MonthMinDemandTime: r.MonthMinDemandTime,
	}
}

func (r *Reading) observeDemand(at time.Time) {
	demand := max(0, r.Power)
	if r.MonthMaxDemandTime == 0 || demand > r.MonthMaxDemand {
		r.MonthMaxDemand, r.MonthMaxDemandTime = demand, at.UnixMilli()
	}
	if r.MonthMinDemandTime == 0 || demand < r.MonthMinDemand {
		r.MonthMinDemand, r.MonthMinDemandTime = demand, at.UnixMilli()
	}
}

func (r *Reading) sum(other *Reading) {
	r.Power += other.Power
	r.Charge += other.Charge
	r.Discharge += other.Discharge
	r.Usage += other.Usage
	r.DayCharge += other.DayCharge
	r.DayDischarge += other.DayDischarge
	r.DayUsage += other.DayUsage
	for i := range r.ChargeBands {
		r.ChargeBands[i] += other.ChargeBands[i]
		r.DischargeBands[i] += other.DischargeBands[i]
	}
}

func integrate(s Station, st *State, hours float64, band int) {
	storageActive := false
	for _, u := range s.Units {
		unit := st.Units[u.ID]
		if unit.Power == 0 {
			continue
		}
		unit.MonthHours += hours
		for _, d := range u.Devices {
			r := st.Devices[d.ID]
			if r.Power == 0 {
				continue
			}
			r.MonthHours += hours
			kwh := r.Power * hours
			if u.Kind == "load" {
				r.recordUsage(kwh, band)
				continue
			}
			storageActive = true
			// At a limit event, mark the device as blocked even if that last
			// interval was too small to represent as a positive float. Snap
			// near-bound SOC to remove roundoff from many short ticks.
			reached := hours >= timeToLimit(u, d, r)
			r.SOC -= 100 * kwh / d.CapacityKWh
			const epsilon = 1e-9
			if r.Power > 0 {
				if reached || r.SOC <= u.MinSOC+epsilon {
					r.SOC = u.MinSOC
				}
				r.recordDischarge(kwh, band)
			} else {
				if reached || r.SOC >= u.MaxSOC-epsilon {
					r.SOC = u.MaxSOC
				}
				r.Charge -= kwh
				r.DayCharge -= kwh
				r.ChargeBands[band] -= kwh
			}
		}
	}
	if storageActive {
		st.Storage.MonthHours += hours
	}
	if st.Load.Power > 0 {
		st.Load.MonthHours += hours
	}
	if st.Grid.Power != 0 {
		st.Grid.MonthHours += hours
		if st.Grid.Power > 0 {
			st.Grid.recordUsage(st.Grid.Power*hours, band)
		} else {
			st.Grid.recordDischarge(-st.Grid.Power*hours, band)
		}
	}
}

func (r *Reading) recordUsage(kwh float64, band int) {
	r.Usage += kwh
	r.DayUsage += kwh
	r.ChargeBands[band] += kwh
}

func (r *Reading) recordDischarge(kwh float64, band int) {
	r.Discharge += kwh
	r.DayDischarge += kwh
	r.DischargeBands[band] += kwh
}

func rollover(st *State, newMonth bool) {
	reset := func(r *Reading) {
		r.DayUsage, r.DayCharge, r.DayDischarge = 0, 0, 0
		if newMonth {
			r.MonthHours = 0
			r.MonthMaxDemand, r.MonthMaxDemandTime = 0, 0
			r.MonthMinDemand, r.MonthMinDemandTime = 0, 0
		}
	}
	for _, r := range st.Devices {
		reset(r)
	}
	for _, r := range st.Units {
		reset(r)
	}
	reset(&st.Storage)
	reset(&st.Load)
	reset(&st.Grid)
	if newMonth {
		st.MonthMaxDemand = 0
	}
}
