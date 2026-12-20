package app

import (
	"mcgrid/domain"
	"time"
)

type Point struct {
	Time    int64   `json:"time"`
	Grid    float64 `json:"grid"`
	Load    float64 `json:"load"`
	Storage float64 `json:"storage"`
	SOC     float64 `json:"soc"`
	Target  float64 `json:"target"`
}

// Forecast runs a separate snapshot forward. It never ticks a publisher.
func (a *Service) Forecast(id string) ([]Point, error) {
	v, err := a.Get(id)
	if err != nil {
		return nil, err
	}
	const intervals = 288
	result := make([]Point, 0, intervals+1)
	st := v.State
	for i := 0; i <= intervals; i++ {
		if i != 0 {
			domain.Advance(v.Config, st, st.Time.Add(5*time.Minute))
		}
		result = append(result, Point{st.Time.UnixMilli(), st.Grid.Power, st.Load.Power, st.Storage.Power, st.Storage.SOC, st.Storage.Target})
	}
	return result, nil
}
