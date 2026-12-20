// Package app orchestrates independent station clocks, checkpoints and delivery.
// Configuration is immutable after insertion. Each read gets its own state copy.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"mcgrid/domain"
)

type Repository interface {
	Load() ([]Record, error)
	Save([]Record) error
}
type Publisher interface {
	Publish(context.Context, domain.Broker, string, []byte) error
	Close()
}
type Protocol interface {
	Validate(domain.Broker) error
	Report(domain.Station, *domain.State, int64) (string, []byte, error)
	Open() Publisher
}

type Record struct {
	Version  int            `json:"version,omitempty"`
	Config   domain.Station `json:"config"`
	State    *domain.State  `json:"state"`
	Sequence int64          `json:"sequence"`
	Speed    int            `json:"speed"`
	Virtual  bool           `json:"virtual"`
}
type Delivery struct {
	Sent      int    `json:"sent"`
	Failed    int    `json:"failed"`
	LastError string `json:"lastError"`
	LastSent  int64  `json:"lastSent"`
	Sending   bool   `json:"sending"`
}
type View struct {
	Record
	Running  bool                `json:"running"`
	Delivery Delivery            `json:"delivery"`
	Balance  domain.BalanceCheck `json:"balance"`
	Warning  string              `json:"warning,omitempty"`
}

type runtime struct {
	Record
	running              bool
	lastTick, nextReport time.Time
	delivery             Delivery
	publisher            Publisher
	cancel               context.CancelFunc
}
type Service struct {
	mu       sync.Mutex
	repo     Repository
	protocol Protocol
	entries  []*runtime
	saved    time.Time
	warning  string
	jobs     sync.WaitGroup
}

var ErrMissing = errors.New("找不到场站")
var ErrRunning = errors.New("请先暂停仿真")
var ErrDuplicate = errors.New("站点 ID 已存在")
var ErrSave = errors.New("数据保存失败，请检查数据目录权限及空间")

func New(repo Repository, proto Protocol, now time.Time) (*Service, error) {
	a := &Service{repo: repo, protocol: proto, saved: now}
	data, err := repo.Load()
	checkpoint := errors.Is(err, fs.ErrNotExist)
	if checkpoint {
		s := domain.Ningjia()
		data = []Record{{Version: recordVersion, Config: s, State: domain.NewState(s, now), Speed: 1}}
	} else if err != nil {
		return nil, err
	}
	for _, item := range data {
		if item.Version < 0 || item.Version > recordVersion {
			return nil, fmt.Errorf("不支持的场站存档版本 %d", item.Version)
		}
		if err := a.validate(item.Config); err != nil {
			return nil, err
		}
		if a.find(item.Config.SiteID) != nil {
			return nil, ErrDuplicate
		}
		if !validSpeed(item.Speed) || item.State == nil || item.State.Time.IsZero() {
			return nil, errors.New("存档时间或倍率损坏")
		}
		for _, u := range item.Config.Units {
			if item.State.Units[u.ID] == nil {
				return nil, errors.New("存档缺少单元")
			}
			for _, d := range u.Devices {
				if item.State.Devices[d.ID] == nil {
					return nil, errors.New("存档缺少设备")
				}
			}
		}
		if item.Version == 0 {
			if item.extendLegacyNingjia() {
				if err := item.Config.Validate(); err != nil {
					return nil, fmt.Errorf("宁家存档升级失败: %w", err)
				}
				checkpoint = true
			}
			// A skipped archive needs no eager write. Its next normal save
			// records that this topology decision has already been made.
			item.Version = recordVersion
		}
		domain.Advance(item.Config, item.State, item.State.Time)
		a.entries = append(a.entries, &runtime{Record: item})
	}
	if checkpoint {
		if err := a.save(); err != nil {
			return nil, err
		}
	}
	return a, nil
}
func (a *Service) validate(c domain.Station) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if c.Broker.Enabled || c.Broker.URL != "" {
		return a.protocol.Validate(c.Broker)
	}
	return nil
}
func (a *Service) find(id string) *runtime {
	for _, e := range a.entries {
		if e.Config.SiteID == id {
			return e
		}
	}
	return nil
}

func (a *Service) save() error {
	records := make([]Record, 0, len(a.entries))
	for _, e := range a.entries {
		records = append(records, e.Record)
	}
	if err := a.repo.Save(records); err != nil {
		a.warning = ErrSave.Error()
		return fmt.Errorf("%w (%w)", ErrSave, err)
	}
	a.warning = ""
	return nil
}

type Summary struct {
	SiteID  string `json:"siteId"`
	Name    string `json:"name"`
	Running bool   `json:"running"`
}

func (a *Service) List() []Summary {
	a.mu.Lock()
	defer a.mu.Unlock()
	list := make([]Summary, 0, len(a.entries))
	for _, e := range a.entries {
		list = append(list, Summary{e.Config.SiteID, e.Config.Name, e.running})
	}
	return list
}
func (a *Service) Get(id string) (View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.find(id)
	if e == nil {
		return View{}, ErrMissing
	}
	v := View{e.Record, e.running, e.delivery, domain.Balance(e.Config, e.State), a.warning}
	v.State = e.State.Clone()
	v.Config = e.Config.Clone()
	b := &v.Config.Broker
	b.HasPassword = b.Password != ""
	b.Password = ""
	return v, nil
}
func (a *Service) Preview(id string) (string, []byte, error) {
	v, err := a.Get(id)
	if err != nil {
		return "", nil, err
	}
	return a.protocol.Report(v.Config, v.State, v.Sequence+1)
}

// Put is a create when oldID is empty. Persist the proposed change before acknowledging it.
func (a *Service) Put(oldID string, c domain.Station, now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	old := a.find(oldID)
	if oldID != "" && old == nil {
		return ErrMissing
	}
	if old != nil && old.running {
		return ErrRunning
	}
	if other := a.find(c.SiteID); other != nil && other != old {
		return ErrDuplicate
	}
	c = c.Clone()
	b := &c.Broker
	if b.HasPassword && b.Password == "" {
		if old == nil || old.Config.Broker.URL != b.URL || old.Config.Broker.Username != b.Username {
			return errors.New("连接信息已改变，请重新设置密码")
		}
		b.Password = old.Config.Broker.Password
	}
	b.HasPassword = false
	if err := a.validate(c); err != nil {
		return err
	}
	n := &runtime{Record: Record{Version: recordVersion, Config: c, Speed: 1}}
	if old != nil {
		n.Sequence = old.Sequence
		if old.Config.Compatible(c) {
			n.State = old.State.Clone()
			domain.Advance(c, n.State, n.State.Time)
			n.Virtual = old.Virtual
			n.Speed = old.Speed
		}
	}
	if n.State == nil {
		n.State = domain.NewState(c, now)
	}
	if c.Broker.Enabled && n.Virtual {
		return errors.New("加速或手动推演后，请先重置为当前时间，再启用上报")
	}
	idx := slices.Index(a.entries, old)
	if old == nil {
		a.entries = append(a.entries, n)
	} else {
		a.entries[idx] = n
	}
	if err := a.save(); err != nil {
		if old == nil {
			a.entries = a.entries[:len(a.entries)-1]
		} else {
			a.entries[idx] = old
		}
		return err
	}
	return nil
}
func (a *Service) Delete(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.find(id)
	if e == nil {
		return ErrMissing
	}
	if e.running {
		return ErrRunning
	}
	i := slices.Index(a.entries, e)
	a.entries = slices.Delete(a.entries, i, i+1)
	if err := a.save(); err != nil {
		a.entries = slices.Insert(a.entries, i, e)
		return err
	}
	return nil
}

type Command struct {
	Action  string `json:"action"`
	Speed   int    `json:"speed"`
	Minutes int    `json:"minutes"`
	At      string `json:"at"`
}

func validSpeed(n int) bool { return n == 1 || n == 60 || n == 600 || n == 3600 }
func (a *Service) Control(id string, cmd Command, now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.find(id)
	if e == nil {
		return ErrMissing
	}
	if e.running && cmd.Action != "pause" && cmd.Action != "speed" {
		return ErrRunning
	}
	b := e.Config.Broker
	if b.Enabled && ((cmd.Action == "speed" && cmd.Speed != 1) || cmd.Action == "step" || cmd.At != "") {
		return errors.New("启用 MQTT 时请使用实时时钟")
	}
	before := e.Record
	switch cmd.Action {
	case "start":
		if b.Enabled && (e.Virtual || e.Speed != 1 || e.Config.GatewayID == "") {
			return errors.New("上报需要实时时钟和网关 ID")
		}
		e.State = e.State.Clone()
		if !e.Virtual {
			domain.Resume(e.Config, e.State, now)
		}
		e.lastTick = now
		e.nextReport = now
	case "pause":
		if !e.running {
			return nil
		}
		e.advance(now)
		e.stop()
		return a.save()
	case "speed":
		if !validSpeed(cmd.Speed) {
			return errors.New("不支持的仿真倍率")
		}
		if e.running {
			e.advance(now)
		}
		e.Speed = cmd.Speed
		if e.Speed != 1 {
			e.Virtual = true
		}
	case "step":
		if cmd.Minutes < 1 || cmd.Minutes > 1440 {
			return errors.New("单次推进范围为 1 至 1440 分钟")
		}
		e.State = e.State.Clone()
		domain.Advance(e.Config, e.State, e.State.Time.Add(time.Duration(cmd.Minutes)*time.Minute))
		e.Virtual = true
	case "reset":
		if cmd.At != "" {
			minute := domain.Minute(cmd.At)
			if minute < 0 || minute >= 1440 {
				return errors.New("请填写有效的起点时间")
			}
			t := now.In(domain.China)
			now = time.Date(t.Year(), t.Month(), t.Day(), 0, minute, 0, 0, domain.China)
		}
		e.Virtual = cmd.At != ""
		e.State = domain.NewState(e.Config, now)
		e.Speed = 1
	default:
		return errors.New("未知的仿真指令")
	}
	if err := a.save(); err != nil {
		e.Record = before
		return err
	}
	if cmd.Action == "start" {
		e.running = true
	}
	if cmd.Action == "reset" {
		e.delivery = Delivery{}
	}
	return nil
}

func (e *runtime) advance(now time.Time) {
	delta := now.Sub(e.lastTick)
	if delta <= 0 {
		return
	}
	e.lastTick = now
	target := now
	if e.Virtual {
		target = e.State.Time.Add(delta * time.Duration(e.Speed))
	}
	domain.Advance(e.Config, e.State, target)
}
func (e *runtime) stop() {
	e.running = false
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	if e.publisher != nil {
		e.publisher.Close()
		e.publisher = nil
	}
	e.delivery.Sending = false
}

func (a *Service) Tick(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	dirty := false
	for _, e := range a.entries {
		if !e.running {
			continue
		}
		dirty = true
		e.advance(now)
		if !e.Config.Broker.Enabled || e.delivery.Sending || now.Before(e.nextReport) {
			continue
		}
		// Anchor to the scheduled time so tick jitter does not accumulate.
		// Skip missed intervals instead of flooding the broker after a delay.
		period := time.Duration(e.Config.Broker.Interval) * time.Second
		e.nextReport = e.nextReport.Add((now.Sub(e.nextReport)/period + 1) * period)
		if !domain.Balance(e.Config, e.State).OK {
			e.delivery.LastError = "能量校验未通过，已阻止本次上报"
			e.delivery.Failed++
			continue
		}
		e.Sequence++
		topic, payload, err := a.protocol.Report(e.Config, e.State, e.Sequence)
		if err == nil {
			err = a.save()
		} // reserve sequence and its exact energy checkpoint before IO
		if err != nil {
			e.delivery.LastError = "报文生成或存档失败"
			e.delivery.Failed++
			continue
		}
		if e.publisher == nil {
			e.publisher = a.protocol.Open()
		}
		ctx, cancel := context.WithCancel(context.Background())
		e.cancel = cancel
		e.delivery.Sending = true
		a.jobs.Add(1)
		go a.send(ctx, cancel, e, e.publisher, e.Config.Broker, topic, payload)
	}
	if dirty && now.Sub(a.saved) >= 10*time.Second {
		if a.save() == nil {
			a.saved = now
		}
	}
}
func (a *Service) send(ctx context.Context, cancel context.CancelFunc, e *runtime, pub Publisher, b domain.Broker, topic string, payload []byte) {
	defer a.jobs.Done()
	defer cancel()
	err := pub.Publish(ctx, b, topic, payload)
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	e.delivery.Sending = false
	e.cancel = nil
	if err != nil {
		e.delivery.Failed++
		msg := err.Error()
		if b.Password != "" {
			msg = strings.ReplaceAll(msg, b.Password, "***")
		}
		e.delivery.LastError = msg
		return
	}
	e.delivery.LastError = ""
	e.delivery.Sent++
	e.delivery.LastSent = time.Now().UnixMilli()
}
func (a *Service) Close() error {
	return a.CloseAt(time.Time{})
}

// CloseAt integrates through the shutdown instant. A zero time checkpoints
// the last explicit tick, useful for callers that drive a manual clock.
func (a *Service) CloseAt(now time.Time) error {
	a.mu.Lock()
	for _, e := range a.entries {
		if e.running && !now.IsZero() {
			e.advance(now)
		}
		e.stop()
	}
	err := a.save()
	a.mu.Unlock()
	a.jobs.Wait()
	return err
}
