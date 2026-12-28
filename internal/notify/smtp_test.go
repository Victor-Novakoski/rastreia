package notify_test

import (
	"bufio"
	"bytes"
	"context"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Victor-Novakoski/rastreia/internal/notify"
)

// refusingSMTP is a mail server that refuses every recipient and repeats the
// address in the reply, as real servers often do.
func refusingSMTP(t *testing.T) notify.SMTPConfig {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	serve := func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		reply := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		reply("220 fake ESMTP")
		lines := bufio.NewScanner(conn)
		for lines.Scan() {
			switch line := strings.ToUpper(lines.Text()); {
			case strings.HasPrefix(line, "RCPT"):
				reply("550 5.1.1 <maria@example.com>: recipient address rejected")
			case strings.HasPrefix(line, "QUIT"):
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	addr := l.Addr().(*net.TCPAddr)
	return notify.SMTPConfig{Host: "127.0.0.1", Port: addr.Port, From: "avisos@example.com"}
}

func TestSMTP_ErrorHidesTheRecipient(t *testing.T) {
	err := notify.NewSMTP(refusingSMTP(t)).Send(context.Background(),
		notify.Email{To: "maria@example.com", Subject: "Oi", Text: "Oi", HTML: "<p>Oi</p>"})
	require.Error(t, err)
	assert.Equal(t, "smtp: sending SMTP RCPT TO command: code 550 (permanent)", err.Error())
}

func TestSMTP_InvalidAddressHidesTheRecipient(t *testing.T) {
	err := notify.NewSMTP(notify.SMTPConfig{From: "avisos@example.com"}).Send(context.Background(),
		notify.Email{To: "maria@@example.com"})
	var bad notify.ErrBadMessage
	require.ErrorAs(t, err, &bad)
	assert.NotContains(t, err.Error(), "maria")
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestWorker_RefusedRecipientStaysOutOfLogAndHeader(t *testing.T) {
	url := rabbit(t)
	purge(t, url)
	logs := &syncBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	c := notify.EmailConsumer(notify.NewSMTP(refusingSMTP(t)), "http://localhost:5173/rastreio")
	c.MaxAttempts = 1
	startWorker(t, notify.NewWorker(url, c))
	publish(t, url, fresh("delivered"))

	conn, err := amqp.Dial(url)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	ch, err := conn.Channel()
	require.NoError(t, err)
	var parked amqp.Delivery
	require.Eventually(t, func() bool {
		d, ok, err := ch.Get(notify.EmailDeadQueue, true)
		parked = d
		return err == nil && ok
	}, 10*time.Second, 100*time.Millisecond)

	header, _ := parked.Headers["x-error"].(string)
	assert.Contains(t, header, "code 550")
	assert.NotContains(t, header, "maria@example.com")
	assert.Contains(t, logs.String(), "code 550")
	assert.NotContains(t, logs.String(), "maria@example.com")
}

func TestDeclare_DeadQueuesExpire(t *testing.T) {
	url := rabbit(t)
	purge(t, url)
	conn, err := amqp.Dial(url)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	for _, q := range []string{notify.EmailDeadQueue, notify.PushDeadQueue} {
		ch, err := conn.Channel()
		require.NoError(t, err)
		// RabbitMQ refuses a declaration whose arguments differ from the queue's.
		_, err = ch.QueueDeclare(q, true, false, false, false, amqp.Table{"x-message-ttl": int32(7 * 24 * 60 * 60 * 1000)})
		assert.NoError(t, err, q)
	}
}
