package mqtt

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"

	"mcgrid/domain"
)

type localAuth struct{ mochi.HookBase }

func (*localAuth) Provides(event byte) bool {
	return event == mochi.OnConnectAuthenticate || event == mochi.OnACLCheck
}

func (*localAuth) OnACLCheck(_ *mochi.Client, topic string, write bool) bool {
	return write && strings.HasSuffix(topic, "/v2/report/publish")
}

func (*localAuth) OnConnectAuthenticate(_ *mochi.Client, pkt packets.Packet) bool {
	return string(pkt.Connect.Username) == "tester" && string(pkt.Connect.Password) == "local-only"
}

// Real broker, bound to a random loopback port only. Inspect the actual
// protocol frames after MQTT authentication and the broker's topic matching.
func localBroker(t *testing.T, security *tls.Config) (domain.Broker, <-chan packets.Packet) {
	t.Helper()
	server := mochi.New(&mochi.Options{InlineClient: true, Logger: slog.New(slog.DiscardHandler)})
	listener := listeners.NewTCP(listeners.Config{ID: "local", Address: "127.0.0.1:0", TLSConfig: security})
	if err := server.AddHook(&localAuth{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := server.AddListener(listener); err != nil {
		t.Fatal(err)
	}
	if err := server.Serve(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	received := make(chan packets.Packet, 4)
	if err := server.Subscribe("/+/+/v2/report/publish", 1, func(_ *mochi.Client, _ packets.Subscription, pk packets.Packet) {
		received <- pk
	}); err != nil {
		t.Fatal(err)
	}

	scheme := "tcp://"
	if security != nil {
		scheme = "ssl://"
	}
	return domain.Broker{Enabled: true, URL: scheme + listener.Address(), Username: "tester", Password: "local-only"}, received
}

func TestPublishToLocalBroker(t *testing.T) {
	s := domain.Ningjia()
	st := domain.NewState(s, time.Date(2026, 1, 1, 8, 0, 0, 0, domain.China))
	b, received := localBroker(t, nil)
	pub := NewPublisher()
	defer pub.Close()
	var clientID string
	for seq := int64(100); seq < 103; seq++ {
		domain.Advance(s, st, st.Time.Add(15*time.Minute))
		body, err := json.Marshal(Encode(s, st, seq))
		if err != nil {
			t.Fatal(err)
		}
		if err = pub.Publish(t.Context(), b, Topic(s), body); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-received:
			if got.FixedHeader.Qos != 1 || got.FixedHeader.Retain || got.TopicName != Topic(s) ||
				!bytes.Equal(got.Payload, body) {
				t.Fatalf("unexpected message for sequence %d: %+v", seq, got)
			}
			if seq == 101 && got.Origin != clientID {
				t.Error("publisher did not reuse connection")
			}
			clientID = got.Origin
			t.Logf("%s sequence=%d bytes=%d QoS=%d", got.TopicName, seq, len(body), got.FixedHeader.Qos)
		case <-time.After(2 * time.Second):
			t.Fatal("broker did not receive report")
		}
		if seq == 101 {
			bad := b
			bad.Password = "invalid-test-credential"
			err := pub.Publish(t.Context(), bad, Topic(s), body)
			if err == nil || strings.Contains(err.Error(), bad.Password) {
				t.Fatalf("expected authentication failure without leaking password, got %v", err)
			}
		}
	}
	b.Enabled = false
	if err := pub.Publish(t.Context(), b, Topic(s), nil); err == nil || pub.client != nil {
		t.Fatal("disabled publisher should disconnect and return an error")
	}
}

func TestLocalBrokerTLS(t *testing.T) {
	// Use Go's loopback test certificate and leave the system trust store untouched.
	fixture := httptest.NewTLSServer(nil)
	fixture.Close()
	b, received := localBroker(t, &tls.Config{Certificates: fixture.TLS.Certificates})
	s, st := exampleStation()
	body, err := json.Marshal(Encode(s, st, 100))
	if err != nil {
		t.Fatal(err)
	}
	pub := NewPublisher()
	defer pub.Close()
	if err := pub.Publish(t.Context(), b, Topic(s), body); err == nil {
		t.Fatal("trusted an unknown certificate")
	}
	opts, err := options(b)
	if err != nil {
		t.Fatal(err)
	}
	opts.TLSConfig.RootCAs = x509.NewCertPool()
	opts.TLSConfig.RootCAs.AddCert(fixture.Certificate())
	client := paho.NewClient(opts)
	defer client.Disconnect(100)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if err := wait(ctx, client.Connect()); err != nil {
		t.Fatal(err)
	}
	if err := wait(ctx, client.Publish(Topic(s), 1, false, body)); err != nil {
		t.Fatal(err)
	}
	select {
	case pk := <-received:
		if !bytes.Equal(pk.Payload, body) {
			t.Error("unexpected TLS payload")
		}
	case <-ctx.Done():
		t.Fatal("missing TLS report")
	}
}

func TestBrokerOptions(t *testing.T) {
	for _, address := range []string{
		"tcp://localhost", "tcp://localhost:0", "ssl://localhost:65536", "unix:///tmp/test",
		"tcp://user:pass@localhost:1234", "tcp://localhost:1234/foo", "tcp://localhost:1234?unused",
	} {
		if err := ValidateBroker(domain.Broker{URL: address}); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
	opts, err := options(domain.Broker{URL: "ssl://localhost:8883"})
	if err != nil || opts.TLSConfig == nil || opts.TLSConfig.ServerName != "localhost" ||
		opts.TLSConfig.InsecureSkipVerify {
		t.Fatalf("expected verified TLS options, err=%v", err)
	}
}

func TestPublishCancellation(t *testing.T) {
	// A valid TCP endpoint that never provides CONNACK.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	b := domain.Broker{Enabled: true, URL: "tcp://" + ln.Addr().String()}
	pub := NewPublisher()
	defer pub.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err = pub.Publish(ctx, b, "test", nil)
	if !errors.Is(err, context.DeadlineExceeded) || pub.client != nil {
		t.Fatalf("publish cancellation did not discard client, err=%v", err)
	}
}
