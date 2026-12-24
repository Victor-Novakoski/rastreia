package notify

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Victor-Novakoski/rastreia/internal/config"
	"github.com/Victor-Novakoski/rastreia/internal/store"
)

// NewWorkerFromConfig builds the worker with the channels that are on. A
// channel that is off still empties its queue. pool is only used by Web Push
// and may be nil without it.
func NewWorkerFromConfig(cfg config.Worker, pool *pgxpool.Pool) *Worker {
	email := DiscardConsumer(EmailQueue)
	if cfg.EmailEnabled {
		email = EmailConsumer(NewSMTP(SMTPConfig{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			From: cfg.SMTPFrom, TLS: cfg.SMTPTLS,
		}), cfg.TrackingURL)
	}
	push := DiscardConsumer(PushQueue)
	if cfg.PushEnabled() {
		push = PushConsumer(store.New(pool), WebPush(VAPID{
			PublicKey: cfg.VAPIDPublicKey, PrivateKey: cfg.VAPIDPrivateKey, Subject: cfg.VAPIDSubject,
		}), cfg.TrackingURL)
	}
	return NewWorker(cfg.RabbitMQURL, email, push)
}
