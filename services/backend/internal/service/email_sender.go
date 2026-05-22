package service

import (
	"context"
	"fmt"
	"log/slog"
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
}

func NewVerificationEmailSender(cfg *config.Config, logger *slog.Logger) VerificationEmailSender {
	return &verificationEmailSender{cfg: cfg, logger: logger}
}

func (s *verificationEmailSender) SendVerificationEmail(ctx context.Context, toEmail, displayName, rawToken string) error {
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
	if err := smtp.SendMail(addr, auth, from, []string{toEmail}, []byte(message)); err != nil {
		return fmt.Errorf("send verification email: %w", err)
	}
	s.logger.InfoContext(ctx, "email verification sent", slog.String("email", toEmail))
	return nil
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
