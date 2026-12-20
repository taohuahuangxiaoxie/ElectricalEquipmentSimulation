package infra_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"

	"mcgrid/app"
	"mcgrid/domain"
	"mcgrid/iface"
	"mcgrid/infra"
	"mcgrid/infra/mqtt"
)

const ningjiaTopic = "/TT3nQawN/EIBjNE93/v2/report/publish"

type testAccess struct{ mochi.HookBase }

func (*testAccess) Provides(event byte) bool {
	return event == mochi.OnConnectAuthenticate || event == mochi.OnACLCheck
}

func (*testAccess) OnConnectAuthenticate(_ *mochi.Client, p packets.Packet) bool {
	return string(p.Connect.Username) == "simulator" && string(p.Connect.Password) == "local-testing"
}

func (*testAccess) OnACLCheck(_ *mochi.Client, topic string, write bool) bool {
	return write && topic == ningjiaTopic
}

// Exercise the HTTP configuration, station clock, balance check, durable
// sequence reservation, MQTT connection and delivery to a real subscription.
// Only the test calls Tick, so several simulated hours need no wall-clock wait.
func TestNingjiaHTTPToMQTT(t *testing.T) {
	broker := mochi.New(&mochi.Options{InlineClient: true, Logger: slog.New(slog.DiscardHandler)})
	listener := listeners.NewTCP(listeners.Config{ID: "local", Address: "127.0.0.1:0"})
	if err := broker.AddHook(&testAccess{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := broker.AddListener(listener); err != nil {
		t.Fatal(err)
	}
	if err := broker.Serve(); err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	inbox := make(chan packets.Packet, 4)
	if err := broker.Subscribe(ningjiaTopic, 1, func(_ *mochi.Client, _ packets.Subscription, pk packets.Packet) {
		inbox <- pk
	}); err != nil {
		t.Fatal(err)
	}

	store := infra.FileStore{Path: filepath.Join(t.TempDir(), "stations.json")}
	a, err := app.New(store, infra.V2{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	httpServer := httptest.NewServer(iface.Handler(a, ""))
	defer httpServer.Close()
	request := func(method, suffix string, body any) app.View {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, httpServer.URL+"/api/stations/TT3nQawN"+suffix, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := httpServer.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s returned %s", method, suffix, resp.Status)
		}
		var view app.View
		if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
			t.Fatal(err)
		}
		return view
	}

	const fullPointCount = 2135
	receive := func(now time.Time, seq int64, sent, devices, points int) map[string]string {
		t.Helper()
		a.Tick(now)
		var report mqtt.Report
		select {
		case pk := <-inbox:
			if pk.TopicName != ningjiaTopic || pk.FixedHeader.Qos != 1 || pk.FixedHeader.Retain {
				t.Fatal("unexpected MQTT topic or delivery flags")
			}
			if err := json.Unmarshal(pk.Payload, &report); err != nil {
				t.Fatal(err)
			}
		case <-time.After(4 * time.Second):
			t.Fatalf("missing report %d, status %+v", seq, request("GET", "", nil).Delivery)
		}
		if report.SiteID != "TT3nQawN" || report.GatewayID != "EIBjNE93" || report.Type != "report" || report.Ver != "2.0" ||
			report.Time != now.UnixMilli() || report.Sequence != seq || len(report.Device) != devices {
			t.Fatalf("bad report envelope at sequence %d", seq)
		}
		v := map[string]string{}
		for _, d := range report.Device {
			if d.T != report.Time || d.Sta != "1" {
				t.Fatalf("bad device timestamp/status for %s", d.ID)
			}
			for _, m := range d.VS {
				v[d.ID+"."+m.M] = m.V
			}
		}
		if len(v) != points {
			t.Fatalf("unexpected number of unique data points: %d", len(v))
		}
		// The broker can deliver to a subscriber before the client gets PUBACK.
		deadline := time.Now().Add(3 * time.Second)
		for {
			view := request("GET", "", nil)
			if !view.Delivery.Sending {
				if view.Delivery.Sent != sent || view.Delivery.Failed != 0 || !view.Balance.OK {
					t.Fatalf("delivery %+v, balance %+v", view.Delivery, view.Balance)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("waiting for MQTT acknowledgement")
			}
			time.Sleep(2 * time.Millisecond)
		}
		records, err := store.Load()
		if err != nil || len(records) != 1 || records[0].Sequence != report.Sequence || !records[0].State.Time.Equal(now) {
			t.Fatalf("missing checkpoint for sequence %d, err=%v", report.Sequence, err)
		}
		return v
	}

	config := request("GET", "", nil).Config
	if config.Broker.Enabled || len(config.Units) != 6 || len(config.Meters) != 4 {
		t.Fatal("unexpected initial template")
	}
	// Retain the complete Ningjia inventory. Fixed plans isolate SOC limits
	// from the wall-clock time at which the HTTP start command was accepted.
	config.Broker = domain.Broker{Enabled: true, URL: "tcp://" + listener.Address(), Username: "simulator", Password: "local-testing", Interval: 5}
	for i, power := range []float64{60, -20, 24, 6, 8, 3} {
		config.Units[i].Plan = []domain.Period{{Start: "00:00", End: "24:00", Power: power}}
	}
	saved := request("PUT", "", config)
	if saved.Config.Broker.Password != "" || !saved.Config.Broker.HasPassword {
		t.Fatal("configuration response did not mask password")
	}
	start := request("POST", "/control", app.Command{Action: "start"})
	if !start.Running {
		t.Fatal("simulation did not start")
	}

	// Load 30 + charger 3 - PV 8 = 25 kW before storage. As A reaches its
	// lower bound the grid reverses from 15 kW export to 45 kW import.
	// A: 232.96 kWh, reaches 10% after 93.184 kWh discharged.
	// B: 206 kWh, reaches 90% after 82.4 kWh charged.
	for i, tc := range []struct {
		minutes                                                             int
		aP, bP, aEnergy, bEnergy, gridPerLine, importPerLine, exportPerLine string
	}{
		{30, "60", "-20", "30", "10", "-3.75", "0", "1.875"},
		{120, "0", "-20", "93.184", "40", "11.25", "5.028", "5.824"},
		{300, "0", "0", "93.184", "82.4", "6.25", "34.378", "5.824"},
	} {
		now := start.State.Time.Add(time.Duration(tc.minutes) * time.Minute)
		v := receive(now, int64(i+1), i+1, 110, fullPointCount)
		check := func(key, want string) {
			t.Helper()
			if v[key] != want {
				t.Errorf("minute %d %s = %q, want %q", tc.minutes, key, v[key], want)
			}
		}
		check("fYMuFAsN.P", tc.aP)
		check("fYMuFAsN.CumulDhgEng", tc.aEnergy)
		check("dCmzGvv4.P", tc.aP)
		check("dCmzGvv4.EngPPos", tc.aEnergy)
		check("bQWkMcVv.P", tc.bP)
		check("bQWkMcVv.CumulChgEng", tc.bEnergy)
		check("4EAUp9sP.P", tc.bP)
		check("4EAUp9sP.EngPNeg", tc.bEnergy)
		if tc.minutes >= 120 {
			check("fYMuFAsN.SOC", "10")
		}
		if tc.minutes == 300 {
			check("bQWkMcVv.SOC", "90")
		}
		check("BHMbZqSW.P", "24")
		check("Up0GN08f.P", "6")
		check("hgUyP0OA.GenP", "8")
		check("hgUyP0OA.CumulGenEng", strconv.Itoa(8*tc.minutes/60))
		check("jdPHRtEO.ChgDhgP", "3")
		check("jdPHRtEO.Plug1CurrPosMeter", strconv.FormatFloat(float64(tc.minutes)/20, 'f', -1, 64))
		check("jdPHRtEO.Plug1CurrNegMeter", "0")
		check("jdPHRtEO.Plug2P", "0")
		for _, id := range []string{"nmuIx7tN", "wyyfRXMI", "VXrLkkd1", "NKjLfKv8"} {
			check(id+".P", tc.gridPerLine)
			check(id+".Payload", tc.gridPerLine)
			check(id+".DESLoadP", "7.5")
			check(id+".EngPNeg", tc.exportPerLine)
			check(id+".EngPPos", tc.importPerLine)
		}

		t.Logf("report %d at +%d min, EMS %s/%s kW, grid %s kW per line", i+1, tc.minutes, tc.aP, tc.bP, tc.gridPerLine)
	}
	paused := request("POST", "/control", app.Command{Action: "pause"})
	if paused.Running || paused.Delivery.Sent != 3 {
		t.Fatal("unexpected pause status")
	}

	// Suppressing incoming lines must not suppress PV, storage or loads.
	config.GridDisabled = true
	request("PUT", "", config)
	resumed := request("POST", "/control", app.Command{Action: "start"})
	values := receive(resumed.State.Time.Add(5*time.Second), 4, 1, 106, fullPointCount-4*78)
	if values["hgUyP0OA.GenP"] != "8" || values["jdPHRtEO.Plug1P"] != "3" {
		t.Fatalf("missing PV or charging output with grid disabled")
	}
	for _, line := range config.Meters {
		if _, found := values[line.ID+".P"]; found {
			t.Fatalf("disabled line %s was published", line.ID)
		}
	}
}
