package iface_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mcgrid/app"
	"mcgrid/domain"
	"mcgrid/iface"
	"mcgrid/infra"
	"mcgrid/infra/mqtt"
)

const (
	adminPassword  = "test-ui-password"
	brokerPassword = "test-broker-password"
	stations       = "/api/stations"
	site           = stations + "/demo"
)

// Use the real V2 encoder and broker address validator, without any transport.
type offlineV2 struct{ infra.V2 }

func (offlineV2) Open() app.Publisher {
	panic("no broker should be opened in HTTP-only tests")
}

func api(t *testing.T, store infra.FileStore) http.Handler {
	t.Helper()
	a, err := app.New(store, offlineV2{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return iface.Handler(a, adminPassword)
}

func fileStore(t *testing.T) infra.FileStore {
	return infra.FileStore{Path: filepath.Join(t.TempDir(), "data", "stations.json")}
}

func call(t *testing.T, h http.Handler, method, path string, body any, want int, out any) []byte {
	t.Helper()
	var b bytes.Buffer
	if raw, ok := body.([]byte); ok {
		b.Write(raw)
	} else if body != nil {
		if err := json.NewEncoder(&b).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &b)
	r.SetBasicAuth("admin", adminPassword)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	data := w.Body.Bytes()
	if bytes.Contains(data, []byte(brokerPassword)) || bytes.Contains(data, []byte(adminPassword)) {
		t.Fatalf("%s %s exposed credentials", method, path)
	}
	if w.Code != want || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s: status %d, expected %d with JSON and no-store, got %.240s", method, path, w.Code, want, data)
	}
	if want >= 400 {
		var problem struct{ Error string }
		if err := json.Unmarshal(data, &problem); err != nil || problem.Error == "" {
			t.Fatalf("expected error message for %s %s", method, path)
		}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

func config() domain.Station {
	return domain.Station{
		SiteID: "demo", Name: "测试场站", GatewayID: "gateway1",
		Broker: domain.Broker{URL: "tcp://broker.invalid:1883", Username: "tester", Password: brokerPassword, Interval: 5},
		Units: []domain.Unit{
			{ID: "ess", Name: "储能单元", Kind: "storage", MinSOC: 20, MaxSOC: 90,
				Feeder: &domain.Device{ID: "feed", Name: "储能馈线", Kind: "storageMeter"},
				Devices: []domain.Device{
					{ID: "a", Name: "储能柜 A", Kind: "ems", RatedKW: 20, CapacityKWh: 40, InitialSOC: 60},
					{ID: "b", Name: "储能柜 B", Kind: "ems", RatedKW: 30, CapacityKWh: 60, InitialSOC: 60},
				},
				Plan: []domain.Period{{Start: "00:00", End: "04:00", Power: 40}, {Start: "04:00", End: "06:00", Power: -35}}},
			{ID: "use", Name: "负荷单元", Kind: "load",
				Devices: []domain.Device{{ID: "ac", Name: "空调", Kind: "ac", RatedKW: 15}}},
		},
		Meters: []domain.Device{{ID: "line", Name: "进线", Kind: "line", Share: 1}},
	}
}

func TestBasicAuthHealthAndOrigin(t *testing.T) {
	h := api(t, fileStore(t))
	for _, c := range []struct {
		path, user, password string
		status               int
	}{
		{"/healthz", "", "", 200},
		{"/", "", "", 401},
		{stations, "", "", 401},
		{stations, "wrong", adminPassword, 401},
		{stations, "admin", "wrong", 401},
		{stations, "admin", adminPassword, 200},
	} {
		r := httptest.NewRequest("GET", c.path, nil)
		if c.user != "" {
			r.SetBasicAuth(c.user, c.password)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status || w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("access to %s returned %d, expected %d with protective headers", c.path, w.Code, c.status)
		}
		if c.status == 401 && !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Basic ") {
			t.Fatal("missing login challenge")
		}
	}
	r := httptest.NewRequest("POST", stations, nil)
	r.SetBasicAuth("admin", adminPassword)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected cross-site write rejection, got %d", w.Code)
	}
}

func TestStationCRUDAndCredentialPersistence(t *testing.T) {
	store := fileStore(t)
	h := api(t, store)
	var tmpl domain.Station
	call(t, h, "GET", "/api/template", nil, 200, &tmpl)
	if tmpl.SiteID != domain.Ningjia().SiteID || tmpl.Broker.Enabled {
		t.Fatal("unexpected default template")
	}
	var v app.View
	call(t, h, "POST", stations, config(), 200, &v)
	if !v.Config.Broker.HasPassword || v.Config.Broker.Password != "" || !v.Balance.OK {
		t.Fatal("unexpected initial redaction or balance")
	}
	call(t, h, "POST", stations, config(), 409, nil)
	edited := v.Config
	edited.SiteID = tmpl.SiteID
	call(t, h, "PUT", site, edited, 409, nil)
	edited = v.Config
	edited.Broker.URL = "tcp://other.invalid:1883"
	call(t, h, "PUT", site, edited, 400, nil)

	// Posting redacted credentials back to the same endpoint keeps the secret.
	edited = v.Config
	edited.Name = "新名称"
	edited.SiteID = "site_2"
	call(t, h, "PUT", site, edited, 200, nil)
	call(t, h, "GET", site, nil, 404, nil)
	records, err := store.Load()
	if err != nil || len(records) != 2 || records[1].Config.Broker.Password != brokerPassword {
		t.Fatal("saved credentials were lost during a redacted update")
	}
	const renamed = stations + "/site_2"
	h = api(t, store)
	var restored app.View
	call(t, h, "GET", renamed, nil, 200, &restored)
	if restored.Config.Name != edited.Name || !restored.Config.Broker.HasPassword || restored.Running {
		t.Fatal("site did not survive restart")
	}
	restored.Config.Broker.HasPassword = false
	var cleared app.View
	call(t, h, "PUT", renamed, restored.Config, 200, &cleared)
	if cleared.Config.Broker.HasPassword {
		t.Fatal("explicit password removal ignored")
	}
	call(t, h, "DELETE", renamed, nil, 200, nil)
	call(t, h, "DELETE", renamed, nil, 404, nil)
	var list []app.Summary
	call(t, api(t, store), "GET", stations, nil, 200, &list)
	if len(list) != 1 || list[0].SiteID != tmpl.SiteID {
		t.Fatal("delete affected another station or failed to persist")
	}
}

func TestStepPreviewAndForecastAreIsolated(t *testing.T) {
	store := fileStore(t)
	h := api(t, store)
	call(t, h, "POST", stations, config(), 200, nil)
	const control = site + "/control"
	call(t, h, "POST", control, app.Command{Action: "reset", At: "00:00"}, 200, nil)
	var v app.View
	call(t, h, "POST", control, app.Command{Action: "step", Minutes: 30}, 200, &v)
	if !v.Virtual || !v.Balance.OK || v.State.Storage.SOC != 40 || v.State.Storage.Discharge != 20 ||
		v.State.Load.Usage != 7.5 || v.State.Grid.Discharge != 12.5 || v.State.Devices["feed"].Power != 40 {
		t.Fatalf("unexpected initial half-hour totals: %+v", v.State)
	}
	before := call(t, h, "GET", site, nil, 200, nil)
	var forecast []app.Point
	call(t, h, "GET", site+"/forecast", nil, 200, &forecast)
	if len(forecast) != 289 || forecast[0].Time != v.State.Time.UnixMilli() ||
		forecast[288].Time != v.State.Time.Add(24*time.Hour).UnixMilli() ||
		forecast[6].SOC != 20 || forecast[6].Storage != 0 || forecast[6].Grid != 15 ||
		forecast[42].Storage != -35 || forecast[66].SOC != 90 || forecast[66].Storage != 0 {
		t.Fatal("forecast does not cover 24h with SOC saturation and direction changes")
	}
	var preview struct {
		Topic  string
		Report mqtt.Report
	}
	call(t, h, "GET", site+"/preview", nil, 200, &preview)
	r := preview.Report
	if preview.Topic != "/demo/gateway1/v2/report/publish" || r.SiteID != "demo" || r.GatewayID != "gateway1" ||
		r.Sequence != 1 || r.Time != v.State.Time.UnixMilli() || len(r.Device) != 5 {
		t.Fatal("preview does not reflect the saved simulation instant")
	}
	if after := call(t, h, "GET", site, nil, 200, nil); !bytes.Equal(before, after) {
		t.Fatal("preview or forecast advanced the live station")
	}
	h = api(t, store)
	if persisted := call(t, h, "GET", site, nil, 200, nil); !bytes.Equal(before, persisted) {
		t.Fatal("checkpoint changed after restart")
	}
	var next app.View
	call(t, h, "POST", control, app.Command{Action: "step", Minutes: 60}, 200, &next)
	if !next.Balance.OK || next.State.Storage.SOC != 20 || next.State.Grid.Usage != 7.5 || next.State.Grid.Discharge != 25 {
		t.Fatal("restored simulation failed to handle mid-step SOC floor")
	}
	call(t, h, "POST", control, app.Command{Action: "start"}, 200, nil)
	call(t, h, "PUT", site, config(), 409, nil)
	call(t, h, "DELETE", site, nil, 409, nil)
	call(t, h, "POST", control, app.Command{Action: "pause"}, 200, nil)
}

func TestRejectedFormsHaveNoSideEffects(t *testing.T) {
	h := api(t, fileStore(t))
	call(t, h, "POST", stations, config(), 200, nil)
	before := call(t, h, "GET", site, nil, 200, nil)
	for name, change := range map[string]func(*domain.Station){
		"bad site id":                 func(s *domain.Station) { s.SiteID = "invalid/segment" },
		"topic wildcard":              func(s *domain.Station) { s.GatewayID = "gw#" },
		"gateway missing for publish": func(s *domain.Station) { s.GatewayID = ""; s.Broker.Enabled = true },
		"credentials in URL":          func(s *domain.Station) { s.Broker.URL = "tcp://u:" + brokerPassword + "@broker.invalid:1883" },
		"credentials without user":    func(s *domain.Station) { s.Broker.Username = "" },
		"bad broker address":          func(s *domain.Station) { s.Broker.URL = "tcp://broker.invalid:70000" },
		"device id collision":         func(s *domain.Station) { s.Units[1].Devices[0].ID = "a" },
		"line id collision":           func(s *domain.Station) { s.Meters[0].ID = "feed" },
		"invalid feeder":              func(s *domain.Station) { s.Units[0].Feeder.Kind = "loadMeter" },
		"overlapping overnight plan":  func(s *domain.Station) { s.Units[0].Plan[1].End = "01:00" },
		"excessive power":             func(s *domain.Station) { s.Units[0].Plan[0].Power = 51 },
		"negative consumption":        func(s *domain.Station) { s.Units[1].Plan = []domain.Period{{Start: "12:00", End: "13:00", Power: -5}} },
		"initial SOC outside bounds":  func(s *domain.Station) { s.Units[0].Devices[0].InitialSOC = 10 },
	} {
		t.Run(name, func(t *testing.T) {
			c := config()
			change(&c)
			call(t, h, "PUT", site, c, 400, nil)
		})
	}
	for _, raw := range []string{
		`{"action":"start","unexpected":true}`, `{"action":"start"}{}`,
		`{"action":"step","minutes":0}`, `{"action":"reset","at":"25:00"}`,
		`{"action":"` + strings.Repeat("a", 2<<20) + `"}`,
	} {
		call(t, h, "POST", site+"/control", []byte(raw), 400, nil)
	}
	if after := call(t, h, "GET", site, nil, 200, nil); !bytes.Equal(before, after) {
		t.Fatal("invalid submission changed the stored station")
	}
}
