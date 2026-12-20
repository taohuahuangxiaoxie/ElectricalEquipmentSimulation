package domain

import "math"

type BalanceCheck struct {
	PowerError  float64 `json:"powerError"`  // signed kW
	EnergyError float64 `json:"energyError"` // signed kWh
	SOCError    float64 `json:"socError"`    // worst absolute device error, kWh
	OK          bool    `json:"ok"`
}

// Balance checks instantaneous and accumulated site flows as well as each
// battery's own energy inventory. Opposite battery errors must never cancel.
func Balance(s Station, st *State) BalanceCheck {
	if st == nil {
		return BalanceCheck{}
	}
	grid, storage, load := &st.Grid, &st.Storage, &st.Load
	b := BalanceCheck{
		PowerError:  grid.Power + storage.Power - load.Power,
		EnergyError: grid.Usage - grid.Discharge + storage.Discharge - storage.Charge - load.Usage,
	}
	b.OK = withinTolerance(b.PowerError, math.Abs(grid.Power)+math.Abs(storage.Power)+load.Power) &&
		withinTolerance(b.EnergyError, grid.Usage+grid.Discharge+storage.Discharge+storage.Charge+load.Usage)
	for _, u := range s.Units {
		if u.Kind != "storage" {
			continue
		}
		for _, d := range u.Devices {
			r := st.Devices[d.ID]
			if r == nil {
				b.OK = false
				continue
			}
			delta := d.CapacityKWh * (r.SOC - d.InitialSOC) / 100
			residual := math.Abs(delta - r.Charge + r.Discharge)
			b.SOCError = max(b.SOCError, residual)
			b.OK = b.OK && withinTolerance(residual, r.Charge+r.Discharge)
		}
	}
	return b
}

// Repeated small integrations into large cumulative counters lose precision.
func withinTolerance(residual, flow float64) bool {
	return math.Abs(residual) <= max(1e-6, 1e-9*flow)
}
