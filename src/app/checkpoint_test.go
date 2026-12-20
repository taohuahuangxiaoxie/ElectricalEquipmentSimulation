package app

import (
	"testing"
	"time"
)

func TestReportCadence(t *testing.T) {
	svc, _, proto := setup(t, true)
	must(t, svc.Control("demo", Command{Action: "start"}, epoch))
	for i, ms := range []int{1020, 6005, 11010, 16140, 51000} {
		svc.Tick(epoch.Add(time.Duration(ms) * time.Millisecond))
		if view(t, svc).Sequence != int64(i+1) {
			t.Fatalf("cadence drifted at tick %d", ms)
		}
		msg := proto.next(t)
		msg.result <- nil
		svc.jobs.Wait()
	}
}

func TestPlanEditPreservesInventoryAndShutdownIntegrates(t *testing.T) {
	svc, repo, _ := setup(t, false)
	must(t, svc.Control("demo", Command{Action: "step", Minutes: 30}, epoch))
	c := fixture(false)
	c.Units[0].Devices[0].Name = "新名称"
	c.Units[0].Plan[0].Power = -20
	must(t, svc.Put("demo", c, epoch))
	v := view(t, svc)
	if v.State.Storage.Discharge != 15 || v.State.Storage.SOC != 35 || v.State.Storage.Power != -20 || !v.Balance.OK {
		t.Fatalf("changed inventory or stale dispatch after plan edit: %+v", v.State.Storage)
	}
	must(t, svc.Control("demo", Command{Action: "speed", Speed: 3600}, epoch))
	must(t, svc.Control("demo", Command{Action: "start"}, epoch))
	must(t, svc.CloseAt(epoch.Add(500*time.Millisecond)))
	items, err := repo.Load()
	must(t, err)
	if items[0].State.Storage.Charge != 10 || items[0].State.Storage.SOC != 45 {
		t.Fatal("partial shutdown interval was lost")
	}
}
