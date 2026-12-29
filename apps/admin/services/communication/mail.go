package communication

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// MailConfig is the SMTP settings block read from sys_config email/default.
type MailConfig struct {
	Host       string
	Port       int
	Username   string
	Password   string
	SMTPSecure string // ssl | tsl | tls (empty = plain)
	From       string
	FromName   string
}

// MailConfigFromContext reads email/default into MailConfig.
func MailConfigFromContext(ctx context.Context) MailConfig {
	return MailConfigFromMap(EmailConfig(ctx))
}

// MailConfigFromMap builds a MailConfig from the decoded email config block.
func MailConfigFromMap(config map[string]any) MailConfig {
	secure := strings.ToLower(ConfigText(config, "SMTPSecure"))
	port := IntValue(config["Port"])
	return MailConfig{
		Host:       ConfigText(config, "Host"),
		Port:       port,
		Username:   ConfigText(config, "Username"),
		Password:   ConfigText(config, "Password"),
		SMTPSecure: secure,
		From:       ConfigText(config, "From"),
		FromName:   ConfigText(config, "FromName"),
	}
}

// IsLogDriver reports whether MAIL_DRIVER=log requests the log-only stub.
func IsLogDriver() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("MAIL_DRIVER")), "log")
}

// SendSMTP delivers an HTML email through the configured SMTP server. The
// transport mirrors the PHP MailService defaults: ssl = implicit TLS (port 465
// when unset), tsl/tls = STARTTLS up front, 10s timeout, PLAIN auth when a
// password is configured, and the SMTP_HOST_OVERRIDE/SMTP_PORT_OVERRIDE local
// relay that falls back to the configured host when unreachable.
func SendSMTP(ctx context.Context, cfg MailConfig, to, subject, content, fromName string) error {
	if IsLogDriver() {
		log.Printf("mail driver=log: to=%s subject=%q content_len=%d", maskEmail(to), subject, len(content))
		return nil
	}
	if cfg.Host == "" || cfg.Username == "" {
		return errors.New("邮件服务未配置，请先保存 SMTP 参数")
	}
	if fromName == "" {
		fromName = cfg.FromName
	}

	relayHost := strings.TrimSpace(os.Getenv("SMTP_HOST_OVERRIDE"))
	relayPort := IntValue(strings.TrimSpace(os.Getenv("SMTP_PORT_OVERRIDE")))
	port := cfg.Port
	if port == 0 {
		if cfg.SMTPSecure == "ssl" {
			port = 465
		} else {
			port = 25
		}
	}

	message := buildMailMessage(cfg, to, subject, content, fromName)
	// With SMTP_HOST_OVERRIDE set the local relay is tried first, keeping the
	// configured host as the TLS peer name; if the relay is unreachable the
	// configured host is retried once, mirroring MailService::configure/send.
	if relayHost != "" {
		relayPortValue := port
		if relayPort > 0 {
			relayPortValue = relayPort
		}
		relayErr := smtpDeliver(ctx, cfg, to, relayHost, relayPortValue, message, cfg.Host)
		if relayErr == nil {
			return nil
		}
		if !strings.Contains(relayErr.Error(), "Could not connect to SMTP host") {
			return relayErr
		}
	}
	return smtpDeliver(ctx, cfg, to, cfg.Host, port, message, "")
}

func smtpDeliver(ctx context.Context, cfg MailConfig, to, host string, port int, message string, tlsServerName string) error {
	deadline := time.Now().Add(10 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	address := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	serverName := tlsServerName
	if serverName == "" {
		serverName = cfg.Host
	}

	var conn net.Conn
	var err error
	if strings.EqualFold(cfg.SMTPSecure, "ssl") {
		conn, err = tls.DialWithDialer(dialer, "tcp", address, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("Could not connect to SMTP host %s:%d: %w", host, port, err)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return err
	}

	client, err := smtp.NewClient(conn, serverName)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = client.Close() }()

	if cfg.SMTPSecure == "tsl" || cfg.SMTPSecure == "tls" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}

	if cfg.Password != "" {
		// PLAIN auth via a host-agnostic auth implementation: the PHP mailer
		// authenticates against the configured username even through a local
		// relay whose host name differs.
		if err := client.Auth(&plainAuth{username: cfg.Username, password: cfg.Password}); err != nil {
			return err
		}
	}

	from := cfg.From
	if from == "" {
		from = cfg.Username
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write([]byte(message)); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

type plainAuth struct {
	username string
	password string
}

// Start implements smtp.Auth with PLAIN credentials regardless of the server
// host advertised in ServerInfo.
func (a *plainAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	payload := "\x00" + a.username + "\x00" + a.password
	return "PLAIN", []byte(payload), nil
}

func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}
	return nil, nil
}

func buildMailMessage(cfg MailConfig, to, subject, content, fromName string) string {
	from := cfg.From
	if from == "" {
		from = cfg.Username
	}
	var builder strings.Builder
	writeHeader := func(key, value string) {
		builder.WriteString(key)
		builder.WriteString(": ")
		builder.WriteString(value)
		builder.WriteString("\r\n")
	}
	// MIME word encoding uses base64 (B) for the UTF-8 subject when needed.
	encodedSubject := subject
	if needsEncoding(subject) {
		encodedSubject = mime.BEncoding.Encode("UTF-8", subject)
	}
	fromHeader := from
	if fromName != "" {
		fromHeader = mime.BEncoding.Encode("UTF-8", fromName) + " <" + from + ">"
	}
	writeHeader("Date", time.Now().Format(time.RFC1123Z))
	writeHeader("From", fromHeader)
	writeHeader("To", to)
	writeHeader("Subject", encodedSubject)
	writeHeader("MIME-Version", "1.0")
	writeHeader("Content-Type", "text/html; charset=UTF-8")
	writeHeader("Content-Transfer-Encoding", "base64")
	builder.WriteString("\r\n")
	encodedBody := base64.StdEncoding.EncodeToString([]byte(content))
	for len(encodedBody) > 76 {
		builder.WriteString(encodedBody[:76])
		builder.WriteString("\r\n")
		encodedBody = encodedBody[76:]
	}
	builder.WriteString(encodedBody)
	builder.WriteString("\r\n")
	return builder.String()
}

func needsEncoding(text string) bool {
	for _, char := range text {
		if char > 127 {
			return true
		}
	}
	return false
}
