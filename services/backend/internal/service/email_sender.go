package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/smtp"
	"net/url"
	"strings"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
)

// VerificationEmailSender sends email-verification links. Implementations
// must not log or persist the raw token except as part of the intended
// delivery channel.
type VerificationEmailSender interface {
	SendVerificationEmail(ctx context.Context, toEmail, displayName, rawToken string) error
}

type verificationEmailSender struct {
	cfg    *config.Config
	logger *slog.Logger
	queue  chan verificationEmailJob
}

type verificationEmailJob struct {
	toEmail     string
	displayName string
	rawToken    string
}

// ErrEmailQueueFull is returned when the verification email delivery queue is full.
var ErrEmailQueueFull = errors.New("email delivery queue full")

// NewVerificationEmailSender creates a queued verification email sender.
func NewVerificationEmailSender(cfg *config.Config, logger *slog.Logger) VerificationEmailSender {
	s := &verificationEmailSender{
		cfg: cfg, logger: logger,
		queue: make(chan verificationEmailJob, cfg.Email.QueueSize),
	}
	go s.run()
	return s
}

func (s *verificationEmailSender) SendVerificationEmail(ctx context.Context, toEmail, displayName, rawToken string) error {
	job := verificationEmailJob{toEmail: toEmail, displayName: displayName, rawToken: rawToken}
	select {
	case s.queue <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return ErrEmailQueueFull
	}
}

func (s *verificationEmailSender) run() {
	for job := range s.queue {
		ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Email.SendTimeout)
		if err := s.deliver(ctx, job.toEmail, job.displayName, job.rawToken); err != nil {
			s.logger.WarnContext(ctx, "email verification delivery failed",
				slog.String("email", job.toEmail),
				slog.Any("error", err))
		}
		cancel()
	}
}

func (s *verificationEmailSender) deliver(ctx context.Context, toEmail, displayName, rawToken string) error {
	verifyURL, err := verificationURL(s.cfg, rawToken)
	if err != nil {
		return err
	}
	if !s.cfg.Email.SMTPEnabled() {
		s.logger.InfoContext(ctx, "email verification link issued",
			slog.String("email", toEmail),
			slog.String("verification_url", verifyURL))
		return nil
	}

	from := strings.TrimSpace(s.cfg.Email.From)
	addr := fmt.Sprintf("%s:%d", strings.TrimSpace(s.cfg.Email.SMTPHost), s.cfg.Email.SMTPPort)
	subject := "Verify your Flodraw email"
	body := verificationEmailBody(displayName, verifyURL)
	message := strings.Join([]string{
		"From: " + from,
		"To: " + toEmail,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")

	var auth smtp.Auth
	if username := strings.TrimSpace(s.cfg.Email.SMTPUsername); username != "" {
		auth = smtp.PlainAuth("", username, s.cfg.Email.SMTPPassword, strings.TrimSpace(s.cfg.Email.SMTPHost))
	}
	if err := sendMail(ctx, addr, strings.TrimSpace(s.cfg.Email.SMTPHost), auth, from, []string{toEmail}, []byte(message)); err != nil {
		return fmt.Errorf("send verification email: %w", err)
	}
	s.logger.InfoContext(ctx, "email verification sent", slog.String("email", toEmail))
	return nil
}

func sendMail(ctx context.Context, addr, host string, auth smtp.Auth, from string, to []string, msg []byte) error {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer func() {
		_ = conn.Close()
	}()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer func() {
		_ = c.Close()
	}()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(auth); err != nil {
				return err
			}
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	for _, addr := range to {
		if err := c.Rcpt(addr); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return c.Quit()
}

func verificationURL(cfg *config.Config, rawToken string) (string, error) {
	base := strings.TrimSpace(cfg.Email.VerificationURL)
	if base == "" {
		base = strings.TrimRight(cfg.HTTP.PublicOrigin, "/") + "/auth/email/verify"
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("email.verification-url must be an absolute URL")
	}
	q := u.Query()
	q.Set("token", rawToken)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func verificationEmailBody(displayName, verifyURL string) string {
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = "there"
	}
	return fmt.Sprintf("Hi %s,\n\nVerify your Flodraw email address by opening this link:\n\n%s\n\nIf you did not create this account, you can ignore this email.\n", name, verifyURL)
}
