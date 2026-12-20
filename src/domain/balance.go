package domain

import "math"

type BalanceCheck struct {
	PowerError     float64 `json:"powerError"`     // signed kW
	EnergyError    float64 `json:"energyError"`    // signed kWh
	DayEnergyError float64 `json:"dayEnergyError"` // signed kWh since local midnight
	SOCError       float64 `json:"socError"`       // worst absolute device error, kWh
	OK             bool    `json:"ok"`
}

// Balance checks instantaneous and accumulated site flows as well as each
// battery's own energy inventory. Opposite battery errors must never cancel.
func Balance(s Station, st *State) BalanceCheck {
	if st == nil {
		return BalanceCheck{}
	}
	// Without a grid meter there is no independent site flow to compare.
	// The battery inventory checks still run in that mode.
	b := BalanceCheck{OK: true}
	if !s.GridDisabled {
		grid, storage, load, pv, charger := &st.Grid, &st.Storage, &st.Load, &st.PV, &st.Charger
		supply := grid.Usage + storage.Discharge + pv.Generation
		usage := grid.Discharge + storage.Charge + load.Usage + charger.Usage
		daySupply := grid.DayUsage + storage.DayDischarge + pv.DayGeneration
		dayUsage := grid.DayDischarge + storage.DayCharge + load.DayUsage + charger.DayUsage
		b.PowerError = grid.Power + storage.Power + pv.Power - load.Power - charger.Power
		b.EnergyError = supply - usage
		b.DayEnergyError = daySupply - dayUsage
		b.OK = withinTolerance(b.PowerError, math.Abs(grid.Power)+math.Abs(storage.Power)+pv.Power+load.Power+charger.Power) &&
			withinTolerance(b.EnergyError, supply+usage) &&
			withinTolerance(b.DayEnergyError, daySupply+dayUsage)
	}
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
