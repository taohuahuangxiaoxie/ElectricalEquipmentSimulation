package mqtt

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"mcgrid/domain"
)

// Publisher owns one station's connection. Failed connections are discarded;
// the next scheduled report will reconnect with the latest configuration.
type Publisher struct {
	mu     sync.Mutex
	broker domain.Broker
	client paho.Client
}

func NewPublisher() *Publisher { return &Publisher{} }

func (p *Publisher) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.disconnect()
}

func (p *Publisher) disconnect() {
	if p.client != nil {
		p.client.Disconnect(100)
		p.client = nil
		p.broker = domain.Broker{}
	}
}

func (p *Publisher) Publish(ctx context.Context, b domain.Broker, topic string, payload []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !b.Enabled {
		p.disconnect()
		return errors.New("MQTT 上报未启用")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	if p.client == nil || p.broker != b || !p.client.IsConnectionOpen() {
		p.disconnect()
		opts, err := options(b)
		if err != nil {
			return err
		}
		p.client = paho.NewClient(opts)
		p.broker = b
		if err = wait(ctx, p.client.Connect()); err != nil {
			p.disconnect()
			return fmt.Errorf("MQTT 连接失败：%w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// QoS 1 waits for PUBACK. Never retain simulated values on the broker.
	if err := wait(ctx, p.client.Publish(topic, 1, false, payload)); err != nil {
		p.disconnect()
		return fmt.Errorf("MQTT 发布失败：%w", err)
	}
	return nil
}

func wait(ctx context.Context, token paho.Token) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	}
}

// ValidateBroker checks a broker address without opening a connection.
func ValidateBroker(b domain.Broker) error {
	_, err := parseBroker(b.URL)
	return err
}

func parseBroker(address string) (*url.URL, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" ||
		u.Fragment != "" || u.ForceQuery || (u.Scheme != "tcp" && u.Scheme != "ssl") {
		return nil, errors.New("MQTT 地址格式应为 tcp://主机:端口 或 ssl://主机:端口")
	}
	if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
		return nil, errors.New("MQTT 端口无效")
	}
	return u, nil
}

func options(b domain.Broker) (*paho.ClientOptions, error) {
	u, err := parseBroker(b.URL)
	if err != nil {
		return nil, err
	}
	if b.Username == "" && b.Password != "" {
		return nil, errors.New("密码非空时需要填写 MQTT 用户名")
	}

	opts := paho.NewClientOptions().AddBroker(u.String()).
		SetClientID("mcgrid-" + rand.Text()[:16]).
		SetProtocolVersion(4).SetAutoReconnect(false).SetCleanSession(true).
		SetUsername(b.Username).SetPassword(b.Password).
		SetConnectTimeout(4 * time.Second).SetWriteTimeout(4 * time.Second).
		SetKeepAlive(30 * time.Second).SetPingTimeout(5 * time.Second)
	if u.Scheme == "ssl" {
		opts.SetTLSConfig(&tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
	}
	return opts, nil
}
