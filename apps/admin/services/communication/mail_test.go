package communication

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTPServer speaks just enough SMTP to verify the client transcript.
type fakeSMTPServer struct {
	listener net.Listener
	mu       sync.Mutex
	lines    []string
	data     string
}

func newFakeSMTPServer(t *testing.T) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := &fakeSMTPServer{listener: listener}
	go server.serve()
	return server
}

func (server *fakeSMTPServer) addr() (string, int) {
	host, portText, _ := net.SplitHostPort(server.listener.Addr().String())
	port := 0
	for _, char := range portText {
		port = port*10 + int(char-'0')
	}
	return host, port
}

func (server *fakeSMTPServer) record(line string) {
	server.mu.Lock()
	defer server.mu.Unlock()
	server.lines = append(server.lines, line)
}

func (server *fakeSMTPServer) serve() {
	for {
		conn, err := server.listener.Accept()
		if err != nil {
			return
		}
		go server.handle(conn)
	}
}

func (server *fakeSMTPServer) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	write := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	write("220 fake.smtp ESMTP")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		server.record(line)
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			write("250-fake.smtp")
			write("250 AUTH PLAIN")
		case strings.HasPrefix(upper, "AUTH PLAIN "):
			// stdlib net/smtp may send the initial response on the same line or
			// after a 334 challenge; handle both.
			if strings.HasPrefix(upper, "AUTH PLAIN ") && len(line) > len("AUTH PLAIN ") {
				write("235 Authentication successful")
				break
			}
			write("334 ")
		case upper == "AUTH PLAIN":
			write("334 ")
		case upper == "":
			// continuation line of an AUTH PLAIN exchange
			write("235 Authentication successful")
		case strings.HasPrefix(upper, "MAIL FROM"):
			write("250 OK")
		case strings.HasPrefix(upper, "RCPT TO"):
			write("250 OK")
		case upper == "DATA":
			write("354 End data with <CR><LF>.<CR><LF>")
			var builder strings.Builder
			for {
				dataLine, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimRight(dataLine, "\r\n") == "." {
					break
				}
				builder.WriteString(dataLine)
			}
			server.mu.Lock()
			server.data = builder.String()
			server.mu.Unlock()
			write("250 OK queued")
		case upper == "QUIT":
			write("221 Bye")
			return
		default:
			write("250 OK")
		}
	}
}

func TestSendSMTPTranscriptAndMessage(t *testing.T) {
	server := newFakeSMTPServer(t)
	defer func() { _ = server.listener.Close() }()
	host, port := server.addr()
	t.Setenv("MAIL_DRIVER", "")
	t.Setenv("SMTP_HOST_OVERRIDE", "")
	t.Setenv("SMTP_PORT_OVERRIDE", "")

	cfg := MailConfig{
		Host: host, Port: port, Username: "user@example.com", Password: "secret",
		SMTPSecure: "", From: "sender@example.com", FromName: "测试发件人",
	}
	subject := "测试主题"
	content := "<p>您好，测试验证码 <b>123456</b></p>"
	if err := SendSMTP(context.Background(), cfg, "rcpt@example.com", subject, content, cfg.FromName); err != nil {
		t.Fatalf("SendSMTP: %v", err)
	}

	server.mu.Lock()
	lines := append([]string(nil), server.lines...)
	rawData := server.data
	server.mu.Unlock()

	joined := strings.Join(lines, "\n")
	for _, expected := range []string{
		"EHLO", "AUTH PLAIN ", "MAIL FROM:<sender@example.com>", "RCPT TO:<rcpt@example.com>", "DATA", "QUIT",
	} {
		if !strings.Contains(joined, expected) {
			t.Errorf("SMTP transcript missing %q:\n%s", expected, joined)
		}
	}
	// PLAIN payload: \0user\0password base64 encoded.
	decodedAuth, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(
		firstLineWithPrefix(lines, "AUTH PLAIN "), "AUTH PLAIN ")))
	if string(decodedAuth) != "\x00user@example.com\x00secret" {
		t.Errorf("AUTH PLAIN payload = %q", decodedAuth)
	}

	// Data headers: MIME-encoded subject/from-name, base64 body.
	if !strings.Contains(rawData, "Subject: =?UTF-8?b?") {
		t.Errorf("subject was not MIME B-encoded: %s", rawData)
	}
	if !strings.Contains(rawData, "From: =?UTF-8?b?") || !strings.Contains(rawData, "<sender@example.com>") {
		t.Errorf("from header wrong: %s", rawData)
	}
	if !strings.Contains(rawData, "Content-Type: text/html; charset=UTF-8") ||
		!strings.Contains(rawData, "Content-Transfer-Encoding: base64") {
		t.Errorf("content headers wrong: %s", rawData)
	}
	headerEnd := strings.Index(rawData, "\r\n\r\n")
	bodyEncoded := strings.ReplaceAll(strings.TrimSpace(rawData[headerEnd+4:]), "\r\n", "")
	bodyDecoded, err := base64.StdEncoding.DecodeString(bodyEncoded)
	if err != nil || string(bodyDecoded) != content {
		t.Errorf("body roundtrip failed: %v %q", err, string(bodyDecoded))
	}
	for _, line := range strings.Split(strings.TrimSpace(rawData[headerEnd+4:]), "\r\n") {
		if len(line) > 76 {
			t.Errorf("base64 body line longer than 76 chars: %d", len(line))
		}
	}
}

func firstLineWithPrefix(lines []string, prefix string) string {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func TestSendSMTPMissingConfigAndLogDriver(t *testing.T) {
	t.Setenv("MAIL_DRIVER", "")
	if err := SendSMTP(context.Background(), MailConfig{}, "a@example.com", "s", "c", ""); err == nil ||
		err.Error() != "邮件服务未配置，请先保存 SMTP 参数" {
		t.Errorf("expected config error, got %v", err)
	}

	t.Setenv("MAIL_DRIVER", "log")
	if err := SendSMTP(context.Background(), MailConfig{}, "a@example.com", "s", "c", ""); err != nil {
		t.Errorf("log driver should succeed without config, got %v", err)
	}
}

func TestSendSMTPRelayOverrideFallback(t *testing.T) {
	relay := newFakeSMTPServer(t)
	defer func() { _ = relay.listener.Close() }()
	relayHost, relayPort := relay.addr()
	t.Setenv("MAIL_DRIVER", "")
	t.Setenv("SMTP_HOST_OVERRIDE", relayHost)
	t.Setenv("SMTP_PORT_OVERRIDE", "")

	// Primary host is an unroutable local port; the first attempt fails and
	// the relay override must be tried with the configured port.
	closedListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := closedListener.Addr().(*net.TCPAddr).Port
	_ = closedListener.Close()

	// relayPort cannot be injected via env because SMTP_PORT_OVERRIDE is the
	// override port; the configured port is deadPort, so the relay is dialed on
	// deadPort and fails. Set SMTP_PORT_OVERRIDE to the relay port instead to
	// prove the override path succeeds.
	t.Setenv("SMTP_PORT_OVERRIDE", itoa(relayPort))
	cfg := MailConfig{Host: "127.0.0.1", Port: deadPort, Username: "u", Password: "p"}
	if err := SendSMTP(context.Background(), cfg, "rcpt@example.com", "hi", "<p>hi</p>", ""); err != nil {
		t.Fatalf("relay override should succeed, got %v", err)
	}
	relay.mu.Lock()
	lines := strings.Join(relay.lines, "\n")
	relay.mu.Unlock()
	if !strings.Contains(lines, "RCPT TO:<rcpt@example.com>") {
		t.Errorf("relay did not receive the message: %s", lines)
	}

	// Without a working relay the original host error is returned.
	t.Setenv("SMTP_HOST_OVERRIDE", "127.0.0.1")
	t.Setenv("SMTP_PORT_OVERRIDE", itoa(deadPort))
	if err := SendSMTP(context.Background(), cfg, "rcpt@example.com", "hi", "<p>hi</p>", ""); err == nil {
		t.Error("expected failure when primary and relay are unreachable")
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

func TestIsLogDriver(t *testing.T) {
	t.Setenv("MAIL_DRIVER", "log")
	if !IsLogDriver() {
		t.Error("MAIL_DRIVER=log should be detected")
	}
	t.Setenv("MAIL_DRIVER", "smtp")
	if IsLogDriver() {
		t.Error("MAIL_DRIVER=smtp should not be log")
	}
	t.Setenv("SMS_DRIVER", "LOG")
	if !IsSMSLogDriver() {
		t.Error("SMS_DRIVER=LOG should be detected case-insensitively")
	}
	t.Setenv("SMS_DRIVER", "")
	if IsSMSLogDriver() {
		t.Error("empty SMS_DRIVER should not be log")
	}
}

func TestBuildMailMessagePlainText(t *testing.T) {
	cfg := MailConfig{Username: "u@example.com", From: "f@example.com", FromName: ""}
	message := buildMailMessage(cfg, "to@example.com", "Plain subject", "<p>hi</p>", "")
	if !strings.Contains(message, "Subject: Plain subject\r\n") {
		t.Errorf("ASCII subject should not be encoded: %s", message)
	}
	if !strings.Contains(message, "From: f@example.com\r\n") {
		t.Errorf("from without name should be a bare address: %s", message)
	}
	if !strings.Contains(message, "To: to@example.com\r\n") {
		t.Errorf("To header missing: %s", message)
	}
	if !strings.Contains(message, "Date: ") || !strings.Contains(message, "MIME-Version: 1.0") {
		t.Errorf("date/mime headers missing: %s", message)
	}
	// Fallback to Username when From is empty.
	cfg2 := MailConfig{Username: "u@example.com"}
	if message2 := buildMailMessage(cfg2, "to@example.com", "s", "c", ""); !strings.Contains(message2, "From: u@example.com\r\n") {
		t.Errorf("From should fall back to Username: %s", message2)
	}
}

func TestSMTPDeliverDeadlineRespectsContext(t *testing.T) {
	server := newFakeSMTPServer(t)
	defer func() { _ = server.listener.Close() }()
	host, port := server.addr()
	t.Setenv("MAIL_DRIVER", "")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := MailConfig{Host: host, Port: port, Username: "u"}
	if err := SendSMTP(ctx, cfg, "rcpt@example.com", "s", "<p>c</p>", ""); err != nil {
		t.Fatalf("SendSMTP: %v", err)
	}
}
