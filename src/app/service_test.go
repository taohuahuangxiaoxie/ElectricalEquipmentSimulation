package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"mcgrid/domain"
)

// Round-trip through JSON to catch accidentally aliased snapshots.
type memoryRepo struct {
	data []byte
	fail bool
}

func (r *memoryRepo) Load() ([]Record, error) {
	if r.data == nil {
		return nil, fs.ErrNotExist
	}
	var records []Record
	err := json.Unmarshal(r.data, &records)
	return records, err
}

func (r *memoryRepo) Save(records []Record) error {
	if r.fail {
		return fs.ErrPermission
	}
	b, err := json.Marshal(records)
	if err == nil {
		r.data = b
	}
	return err
}

type attempt struct {
	ctx    context.Context
	broker domain.Broker
	topic  string
	data   []byte
	result chan error
	closed <-chan struct{}
}

type mockProtocol struct {
	attempts   chan attempt
	failReport bool
	opens      int
}

func (p *mockProtocol) Validate(b domain.Broker) error {
	if b.URL != "tcp://test:1883" {
		return errors.New("invalid broker")
	}
	return nil
}

func (p *mockProtocol) Report(s domain.Station, st *domain.State, n int64) (string, []byte, error) {
	if p.failReport {
		return "", nil, errors.New("encode failed")
	}
	return "/" + s.SiteID + "/" + s.GatewayID, fmt.Appendf(nil, "%d@%d", n, st.Time.UnixMilli()), nil
}

func (p *mockProtocol) Open() Publisher {
	p.opens++
	return &mockPublisher{attempts: p.attempts, closed: make(chan struct{})}
}

type mockPublisher struct {
	attempts chan attempt
	closed   chan struct{}
}

func (p *mockPublisher) Publish(ctx context.Context, b domain.Broker, topic string, body []byte) error {
	a := attempt{ctx, b, topic, body, make(chan error, 1), p.closed}
	select {
	case p.attempts <- a:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-a.result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *mockPublisher) Close() { close(p.closed) }

func (p *mockProtocol) next(t *testing.T) attempt {
	t.Helper()
	select {
	case a := <-p.attempts:
		return a
	case <-time.After(3 * time.Second):
		t.Fatal("no publish attempt")
		return attempt{}
	}
}

var epoch = time.Date(2026, 8, 1, 10, 0, 0, 0, domain.China)

func fixture(online bool) domain.Station {
	s := domain.Station{
		SiteID: "demo", Name: "测试站", GatewayID: "gw",
		Broker: domain.Broker{Interval: 5},
		Units: []domain.Unit{
			{ID: "ess", Name: "储能", Kind: "storage", MinSOC: 20, MaxSOC: 80,
				Devices: []domain.Device{{ID: "battery", Name: "储能柜", Kind: "ems", RatedKW: 50, CapacityKWh: 100, InitialSOC: 50}},
				Plan:    []domain.Period{{Start: "00:00", End: "24:00", Power: 30}}},
			{ID: "load", Name: "负荷", Kind: "load",
				Devices: []domain.Device{{ID: "ac", Name: "空调", Kind: "ac", RatedKW: 10}}},
		},
	}
	if online {
		s.Broker = domain.Broker{Enabled: true, Interval: 5, URL: "tcp://test:1883", Username: "user", Password: "fake-test-password"}
	}
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, online bool) (*Service, *memoryRepo, *mockProtocol) {
	t.Helper()
	repo := &memoryRepo{data: []byte("[]")}
	proto := &mockProtocol{attempts: make(chan attempt)}
	svc, err := New(repo, proto, epoch)
	must(t, err)
	t.Cleanup(func() { repo.fail = false; must(t, svc.Close()) })
	must(t, svc.Put("", fixture(online), epoch))
	return svc, repo, proto
}

func view(t *testing.T, svc *Service) View {
	t.Helper()
	v, err := svc.Get("demo")
	must(t, err)
	return v
}

func TestFreshAndInvalidArchives(t *testing.T) {
	repo := &memoryRepo{}
	proto := &mockProtocol{}
	svc, err := New(repo, proto, epoch)
	must(t, err)
	if got := svc.List(); len(got) != 1 || got[0].SiteID != domain.Ningjia().SiteID || got[0].Running {
		t.Fatalf("unexpected initial template: %+v", got)
	}
	data, err := repo.Load()
	must(t, err)
	must(t, repo.Save(append(data, data[0])))
	if _, err := New(repo, proto, epoch); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate archive: %v", err)
	}
	data[0].State.Devices = nil
	must(t, repo.Save(data))
	if _, err := New(repo, proto, epoch); err == nil {
		t.Fatal("missing device state accepted")
	}
	repo.data = []byte("broken")
	if _, err := New(repo, proto, epoch); err == nil || string(repo.data) != "broken" {
		t.Fatal("invalid archive overwritten")
	}
}

func TestAcceleratedClockPersistsAndRequiresResetForMQTT(t *testing.T) {
	svc, repo, proto := setup(t, false)
	command := func(after time.Duration, cmd Command) error {
		return svc.Control("demo", cmd, epoch.Add(after))
	}
	for _, cmd := range []Command{{Action: "reset", At: "24:00"}, {Action: "step", Minutes: 1441}, {Action: "speed", Speed: 5}} {
		if command(0, cmd) == nil || view(t, svc).Virtual {
			t.Fatalf("invalid command changed clock: %+v", cmd)
		}
	}
	must(t, command(0, Command{Action: "reset", At: "06:00"}))
	must(t, command(0, Command{Action: "speed", Speed: 600}))
	must(t, command(0, Command{Action: "start"}))
	svc.Tick(epoch.Add(3 * time.Second))
	v := view(t, svc)
	if !v.Running || !v.Virtual || !v.Balance.OK || v.State.Storage.Discharge != 15 {
		t.Fatalf("expected 30 simulated minutes: %+v", v.State.Storage)
	}
	v.State.Devices["battery"].SOC = 0
	v.Config.Units[0].Devices[0].InitialSOC = 80
	v.Config.Units[0].Plan[0].Power = -10
	fresh := view(t, svc)
	if fresh.State.Devices["battery"].SOC != 35 || fresh.Config.Units[0].Devices[0].InitialSOC != 50 ||
		fresh.Config.Units[0].Plan[0].Power != 30 {
		t.Fatal("client could mutate runtime readings or configuration")
	}
	if !errors.Is(svc.Put("demo", fixture(false), epoch), ErrRunning) ||
		!errors.Is(svc.Delete("demo"), ErrRunning) ||
		!errors.Is(command(0, Command{Action: "step", Minutes: 1}), ErrRunning) {
		t.Fatal("running station accepted a disruptive edit")
	}
	// 4 s at 600x and 1 s at 3600x give 100 simulated minutes.
	must(t, command(4*time.Second, Command{Action: "speed", Speed: 3600}))
	must(t, command(5*time.Second, Command{Action: "pause"}))
	must(t, command(6*time.Second, Command{Action: "step", Minutes: 30}))
	reloaded, err := New(repo, proto, epoch.Add(24*time.Hour))
	must(t, err)
	v = view(t, reloaded)
	if v.Running || !v.Virtual || v.Speed != 3600 || v.State.Time.Format("15:04") != "08:10" ||
		v.State.Storage.SOC != 20 || v.State.Storage.Power != 0 || !v.Balance.OK || proto.opens != 0 {
		t.Fatalf("bad restored state: %+v", v)
	}
	if svc.Put("demo", fixture(true), epoch) == nil {
		t.Fatal("virtual clock allowed MQTT")
	}
	must(t, command(time.Hour, Command{Action: "reset"}))
	must(t, svc.Put("demo", fixture(true), epoch.Add(time.Hour)))
	for _, cmd := range []Command{{Action: "speed", Speed: 60}, {Action: "step", Minutes: 1}, {Action: "reset", At: "10:00"}} {
		if command(time.Hour, cmd) == nil {
			t.Fatalf("MQTT station accepted virtual command: %+v", cmd)
		}
	}
}

func TestDuplicatesAndWriteRollback(t *testing.T) {
	svc, repo, _ := setup(t, false)
	if !errors.Is(svc.Put("", fixture(false), epoch), ErrDuplicate) {
		t.Fatal("duplicate site accepted")
	}
	other := fixture(false)
	other.SiteID = "other"
	other.Units[1].Devices[0].ID = "battery"
	if svc.Put("", other, epoch) == nil {
		t.Fatal("duplicate device accepted")
	}
	other.Units[1].Devices[0].ID = "ac"
	must(t, svc.Put("", other, epoch))
	other.Units[1].Devices[0].ID = "changed"
	saved, err := svc.Get("other")
	must(t, err)
	if saved.Config.Units[1].Devices[0].ID != "ac" {
		t.Fatal("caller could mutate a saved configuration")
	}
	if !errors.Is(svc.Put("demo", other, epoch), ErrDuplicate) {
		t.Fatal("rename collided with other site")
	}
	repo.fail = true
	edited := fixture(false)
	edited.Name = "changed"
	for _, err := range []error{
		svc.Put("demo", edited, epoch), svc.Delete("demo"),
		svc.Control("demo", Command{Action: "step", Minutes: 30}, epoch),
	} {
		if !errors.Is(err, ErrSave) {
			t.Fatalf("expected persistence failure, got %v", err)
		}
	}
	v := view(t, svc)
	if v.Config.Name == edited.Name || !v.State.Time.Equal(epoch) || v.Warning == "" || len(svc.List()) != 2 {
		t.Fatal("failed change persisted in memory")
	}
	repo.fail = false
	must(t, svc.Delete("other"))
	if _, err := svc.Get("other"); !errors.Is(err, ErrMissing) || view(t, svc).Warning != "" {
		t.Fatal("delete or recovery failed")
	}
}

func TestDeliveryRedactionSequenceAndRecovery(t *testing.T) {
	svc, repo, proto := setup(t, true)
	secret := fixture(true).Broker.Password
	v := view(t, svc)
	if !v.Config.Broker.HasPassword || v.Config.Broker.Password != "" {
		t.Fatal("password was not redacted")
	}
	v.Config.Broker.Username = "other"
	if svc.Put("demo", v.Config, epoch) == nil {
		t.Fatal("new user inherited old credentials")
	}
	v.Config.Broker.Username = "user"
	must(t, svc.Put("demo", v.Config, epoch))
	topic, payload, err := svc.Preview("demo")
	must(t, err)
	if topic != "/demo/gw" || view(t, svc).Sequence != 0 || proto.opens != 0 {
		t.Fatal("preview performed IO or advanced sequence")
	}
	must(t, svc.Control("demo", Command{Action: "start"}, epoch))
	svc.Tick(epoch)
	first := proto.next(t)
	if first.broker.Password != secret || first.topic != topic || string(first.data) != string(payload) {
		t.Fatal("unexpected credentials or message")
	}
	data, err := repo.Load()
	must(t, err)
	if data[0].Sequence != 1 || !view(t, svc).Delivery.Sending {
		t.Fatal("sequence was not reserved before delivery")
	}
	svc.Tick(epoch.Add(5 * time.Second))
	if view(t, svc).Sequence != 1 {
		t.Fatal("overlapping publish")
	}
	first.result <- fmt.Errorf("broker refused %s", secret)
	svc.jobs.Wait()
	v = view(t, svc)
	if v.Delivery.Failed != 1 || v.Delivery.Sending || v.Delivery.LastError == "" || strings.Contains(v.Delivery.LastError, secret) {
		t.Fatal("delivery failure was not recorded safely")
	}
	svc.Tick(epoch.Add(6 * time.Second))
	second := proto.next(t)
	second.result <- nil
	svc.jobs.Wait()
	svc.Tick(epoch.Add(7 * time.Second))
	v = view(t, svc)
	if v.Sequence != 2 || !strings.HasPrefix(string(second.data), "2@") || proto.opens != 1 ||
		v.Delivery.Sent != 1 || v.Delivery.LastError != "" || v.Delivery.LastSent == 0 {
		t.Fatalf("delivery did not recover: %+v", v.Delivery)
	}
}

func TestPauseCancelsPublishAndResumeSkipsIdleTime(t *testing.T) {
	svc, _, proto := setup(t, true)
	must(t, svc.Control("demo", Command{Action: "start"}, epoch))
	svc.Tick(epoch.Add(time.Minute))
	send := proto.next(t)
	must(t, svc.Control("demo", Command{Action: "pause"}, epoch.Add(time.Minute)))
	if send.ctx.Err() == nil {
		t.Fatal("publisher not cancelled")
	}
	select {
	case <-send.closed:
	default:
		t.Fatal("publisher not closed")
	}
	svc.jobs.Wait()
	v := view(t, svc)
	if v.Running || v.Delivery.Sending || v.Delivery.Failed != 0 || v.Delivery.Sent != 0 {
		t.Fatal("cancelled request affected delivery statistics")
	}
	must(t, svc.Control("demo", Command{Action: "start"}, epoch.Add(time.Hour)))
	resumed := view(t, svc)
	if resumed.State.Storage.Discharge != v.State.Storage.Discharge || !resumed.State.Time.Equal(epoch.Add(time.Hour)) {
		t.Fatal("paused interval accumulated energy")
	}
}

func TestPublishBlockedBeforeNetwork(t *testing.T) {
	svc, repo, proto := setup(t, true)
	must(t, svc.Control("demo", Command{Action: "start"}, epoch))
	proto.failReport = true
	svc.Tick(epoch)
	proto.failReport = false
	repo.fail = true
	svc.Tick(epoch.Add(5 * time.Second))
	repo.fail = false
	// Simulate drift in a persisted import counter independently of the load.
	svc.mu.Lock()
	svc.find("demo").State.Grid.Usage++
	svc.mu.Unlock()
	svc.Tick(epoch.Add(10 * time.Second))
	v := view(t, svc)
	if v.Balance.OK || v.Delivery.Failed != 3 || v.Delivery.Sending || proto.opens != 0 {
		t.Fatalf("failed checks allowed network IO: %+v", v.Delivery)
	}
}

func TestShutdownCancelsAndRestoresPausedWithNextSequence(t *testing.T) {
	svc, repo, proto := setup(t, true)
	must(t, svc.Control("demo", Command{Action: "start"}, epoch))
	svc.Tick(epoch.Add(time.Minute))
	request := proto.next(t)
	must(t, svc.Close())
	if request.ctx.Err() == nil {
		t.Fatal("shutdown left publish in flight")
	}
	restored, err := New(repo, proto, epoch.Add(24*time.Hour))
	must(t, err)
	v := view(t, restored)
	if v.Running || v.Sequence != 1 || v.Delivery.Sending || v.State.Storage.Discharge != 0.5 {
		t.Fatalf("unexpected recovery: %+v", v)
	}
	_, payload, err := restored.Preview("demo")
	must(t, err)
	if !strings.HasPrefix(string(payload), "2@") {
		t.Fatal("recovery would reuse a reserved message sequence")
	}
}
