package notify

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"time"

	"github.com/wneessen/go-mail"
)

// SMTPConfig points at the mail server. In development it is Mailpit, which
// takes anything without TLS or login.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	// TLS requires STARTTLS. Production always sets it.
	TLS bool
}

// SMTP sends e-mails through a mail server.
type SMTP struct {
	cfg SMTPConfig
}

func NewSMTP(cfg SMTPConfig) *SMTP {
	return &SMTP{cfg: cfg}
}

// ErrBadMessage marks an e-mail that will never send, such as an invalid
// address, so the worker parks it instead of retrying.
type ErrBadMessage struct{ Err error }

func (e ErrBadMessage) Error() string { return "bad message: " + e.Err.Error() }
func (e ErrBadMessage) Unwrap() error { return e.Err }

// Errors returned by Send end up in the log and in the x-error header of a
// parked message, so they never carry an address or what the server answered:
// servers often repeat the recipient in the reply.

// sendError is what is left of a delivery error: what was being done, the
// SMTP code and whether it is temporary. It does not wrap the original error.
type sendError struct {
	reason    string
	code      int // 0 when the server did not answer with one
	temporary bool
}

func (e sendError) Error() string {
	if e.code == 0 {
		return "smtp: " + e.reason
	}
	kind := "permanent"
	if e.temporary {
		kind = "temporary"
	}
	return fmt.Sprintf("smtp: %s: code %d (%s)", e.reason, e.code, kind)
}

func redact(reason string, err error) error {
	var failed *mail.SendError
	if errors.As(err, &failed) {
		return sendError{failed.Reason.String(), failed.ErrorCode(), failed.IsTemp()}
	}
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return sendError{reason, reply.Code, reply.Code < 500}
	}
	return sendError{reason: reason}
}

// Send delivers one e-mail.
func (s *SMTP) Send(ctx context.Context, e Email) error {
	m := mail.NewMsg()
	// The parse errors of go-mail quote the address.
	if err := m.From(s.cfg.From); err != nil {
		return ErrBadMessage{errors.New("invalid sender address")}
	}
	if err := m.To(e.To); err != nil {
		return ErrBadMessage{errors.New("invalid recipient address")}
	}
	m.Subject(e.Subject)
	m.SetBodyString(mail.TypeTextPlain, e.Text)
	m.AddAlternativeString(mail.TypeTextHTML, e.HTML)

	opts := []mail.Option{mail.WithPort(s.cfg.Port), mail.WithTimeout(15 * time.Second)}
	if s.cfg.TLS {
		opts = append(opts, mail.WithTLSPolicy(mail.TLSMandatory))
	} else {
		opts = append(opts, mail.WithTLSPolicy(mail.NoTLS))
	}
	if s.cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain),
			mail.WithUsername(s.cfg.Username), mail.WithPassword(s.cfg.Password))
	}
	c, err := mail.NewClient(s.cfg.Host, opts...)
	if err != nil {
		return err
	}
	client, err := c.DialToSMTPClientWithContext(ctx)
	if err != nil {
		// The recipient was not sent yet, so a network or TLS error is safe
		// to keep and says what is wrong. A server reply is still cut.
		var reply *textproto.Error
		if errors.As(err, &reply) {
			return redact("connecting to the server", err)
		}
		return fmt.Errorf("smtp: connecting to the server: %w", err)
	}
	var sendErr, closeErr error
	if err := c.SendWithSMTPClient(client, m); err != nil {
		sendErr = redact("sending the message", err)
	}
	if err := c.CloseWithSMTPClient(client); err != nil {
		closeErr = redact("closing the connection", err)
	}
	return errors.Join(sendErr, closeErr)
}
