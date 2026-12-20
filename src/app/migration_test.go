package app

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"mcgrid/domain"
)

func legacyNingjia() domain.Station {
	s := domain.Ningjia()
	s.Units = s.Units[:4:4]
	return s
}

func TestLegacyNingjiaExtendsAtSavedInstantOnce(t *testing.T) {
	s := legacyNingjia()
	s.Name, s.GatewayID = "已改名站点", "newgw"
	s.Broker = fixture(true).Broker
	s.Broker.Enabled = false
	s.Units[0].Name = "用户的储能"
	s.Units[0].Devices[0].RatedKW = 110
	s.Units[0].Plan[0].Power = -20
	s.Units[0].Feeder.Name = "用户的馈线"
	s.Meters[0].Share = 3
	slices.Reverse(s.Meters)
	slices.Reverse(s.Units[2].Devices)
	slices.Reverse(s.Units)
	noon := epoch.Add(2 * time.Hour)
	st := domain.NewState(s, noon.Add(-12*time.Hour))
	domain.Advance(s, st, noon)
	if st.Storage.Charge == 0 || st.Storage.Discharge == 0 || st.Load.Usage == 0 || st.Grid.Usage == 0 {
		t.Fatal("fixture must exercise nonzero historical energy")
	}
	repo := &memoryRepo{}
	must(t, repo.Save([]Record{{Config: s, State: st, Sequence: 98, Speed: 600, Virtual: true}}))
	if bytes.Contains(repo.data, []byte(`"version"`)) {
		t.Fatal("fixture must have no version")
	}
	protocol := &mockProtocol{}
	restart := noon.Add(48 * time.Hour)
	svc, err := New(repo, protocol, restart)
	must(t, err)
	items, err := repo.Load()
	must(t, err)
	got := items[0]
	if got.Version != recordVersion || got.Sequence != 98 || got.Speed != 600 || !got.Virtual ||
		!got.State.Time.Equal(noon) || protocol.opens != 0 {
		t.Fatal("saved clock, sequence or offline mode changed")
	}
	want := s.Clone()
	want.Units = append(want.Units, domain.Ningjia().Units[4:]...)
	if !reflect.DeepEqual(got.Config, want) {
		t.Fatal("existing configuration changed or template additions are incomplete")
	}
	for id, before := range st.Devices {
		if !reflect.DeepEqual(got.State.Devices[id], before) {
			t.Fatalf("old device %s changed", id)
		}
	}
	for id, before := range st.Units {
		if !reflect.DeepEqual(got.State.Units[id], before) {
			t.Fatalf("old unit %s changed", id)
		}
	}
	g, old := got.State.Grid, st.Grid
	if got.State.Storage != st.Storage || got.State.Load != st.Load ||
		g.Usage != old.Usage || g.Discharge != old.Discharge || g.DayUsage != old.DayUsage ||
		g.DayDischarge != old.DayDischarge || g.ChargeBands != old.ChargeBands || g.DischargeBands != old.DischargeBands {
		t.Fatal("historical storage, load or grid readings changed")
	}
	for _, u := range want.Units[4:] {
		for _, r := range []*domain.Reading{got.State.Units[u.ID], got.State.Devices[u.Devices[0].ID]} {
			if r == nil || r.Power <= 0 || r.Usage != 0 || r.Generation != 0 || r.MonthHours != 0 {
				t.Fatalf("%s not initialized at noon without backfill: %+v", u.Kind, r)
			}
		}
	}
	v, err := svc.Get(s.SiteID)
	must(t, err)
	if !v.Balance.OK || v.Running || v.State.Grid.Power == st.Grid.Power {
		t.Fatal("expected updated grid dispatch and balanced, paused station")
	}
	// Refuse writes to ensure that a second start does not even try to migrate.
	repo.fail = true
	_, err = New(repo, protocol, restart)
	must(t, err)
	repo.fail = false

	must(t, svc.Put(s.SiteID, s, restart))
	svc, err = New(repo, protocol, restart)
	must(t, err)
	v, err = svc.Get(s.SiteID)
	must(t, err)
	if len(v.Config.Units) != 4 || v.Version != recordVersion {
		t.Fatal("reintroduced deliberately removed units")
	}
}

func TestLegacyNingjiaSkipsOtherTopologiesAndEnabledMQTT(t *testing.T) {
	for name, change := range map[string]func(*domain.Station){
		"other site":     func(s *domain.Station) { s.SiteID = "other" },
		"enabled broker": func(s *domain.Station) { s.Broker = fixture(true).Broker },
		"changed unit":   func(s *domain.Station) { s.Units[0].ID = "changed" },
		"changed device": func(s *domain.Station) { s.Units[2].Devices[77].ID = "changed" },
		"changed kind":   func(s *domain.Station) { s.Units[2].Devices[77].Kind = "light" },
		"missing feeder": func(s *domain.Station) { s.Units[0].Feeder = nil },
		"changed feeder": func(s *domain.Station) { s.Units[0].Feeder.ID = "changed" },
		"changed line":   func(s *domain.Station) { s.Meters[3].ID = "changed" },
		"moved device": func(s *domain.Station) {
			a, b := &s.Units[0].Devices[0], &s.Units[1].Devices[0]
			a.ID, b.ID = b.ID, a.ID
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := legacyNingjia()
			change(&s)
			repo := &memoryRepo{}
			must(t, repo.Save([]Record{{Config: s, State: domain.NewState(s, epoch), Speed: 1}}))
			repo.fail = true
			svc, err := New(repo, &mockProtocol{}, epoch)
			must(t, err)
			v, err := svc.Get(s.SiteID)
			must(t, err)
			if len(v.Config.Units) != 4 || v.Running {
				t.Fatal("unrelated or publishing station modified")
			}
		})
	}
}

func TestMigrationDoesNotOverwriteArchiveOnFailure(t *testing.T) {
	s := legacyNingjia()
	old := Record{Config: s, State: domain.NewState(s, epoch), Speed: 1}
	repo := &memoryRepo{}
	must(t, repo.Save([]Record{old}))
	original := bytes.Clone(repo.data)
	repo.fail = true
	if _, err := New(repo, &mockProtocol{}, epoch); !errors.Is(err, ErrSave) || !bytes.Equal(repo.data, original) {
		t.Fatalf("failed migration must leave checkpoint intact: %v", err)
	}
	repo.fail = false
	other := fixture(false)
	for _, invalid := range []Record{
		{Config: other, Speed: 1},
		{Config: other, Speed: 1, State: domain.NewState(other, epoch), Version: recordVersion + 1},
	} {
		must(t, repo.Save([]Record{old, invalid}))
		original = bytes.Clone(repo.data)
		if _, err := New(repo, &mockProtocol{}, epoch); err == nil || !bytes.Equal(repo.data, original) {
			t.Fatal("detected invalid archive after a partial migration write")
		}
	}
}
