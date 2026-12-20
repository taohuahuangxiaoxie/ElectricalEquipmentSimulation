package app

import (
	"math"
	"reflect"
	"testing"
	"time"

	"mcgrid/domain"
)

func TestNingjiaForecastFlows(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, domain.China)
	svc, err := New(&memoryRepo{}, &mockProtocol{}, at)
	must(t, err)
	const id = "TT3nQawN"
	for _, disabled := range []bool{false, true} {
		s := domain.Ningjia()
		s.GridDisabled = disabled
		must(t, svc.Put(id, s, at))
		before, err := svc.Get(id)
		must(t, err)
		series, err := svc.Forecast(id)
		must(t, err)
		if len(series) != 289 {
			t.Fatalf("got %d points", len(series))
		}
		for i, p := range series {
			want := p.Load + p.Charger - p.PV - p.Storage
			if disabled {
				want = 0
			}
			if math.Abs(p.Grid-want) > 1e-8 || p.Time != at.Add(time.Duration(5*i)*time.Minute).UnixMilli() {
				t.Fatalf("invalid forecast at index %d: %+v", i, p)
			}
		}
		// At noon both storage systems are charging, while surplus PV
		// still flows to the grid. Vehicles never contribute to supply.
		if noon := series[144]; noon.PV != 360 || noon.Charger != 60 || math.Abs(noon.Load-176) > 1e-8 ||
			noon.Storage != -120 || (!disabled && math.Abs(noon.Grid+4) > 1e-8) {
			t.Fatalf("unexpected noon power flows: %+v", noon)
		}
		after, err := svc.Get(id)
		must(t, err)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("forecast changed live station state")
		}
	}
}
