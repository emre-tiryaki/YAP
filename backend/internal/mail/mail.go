// Package mail sends the server's transactional email.
package mail

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"regexp"
	"strings"
	"sync"
)

type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Message is one sent email.
type Message struct{ To, Subject, Body string }

// LogSender logs instead of sending and keeps the last message for tests and dev.
type LogSender struct {
	mu   sync.Mutex
	last Message
}

var linkRe = regexp.MustCompile(`https?://\S+`)

func (l *LogSender) Send(_ context.Context, to, subject, body string) error {
	l.mu.Lock()
	l.last = Message{to, subject, body}
	l.mu.Unlock()
	// The link is logged on purpose: in dev it is the only way to read the mail.
	slog.Info("mail (log mode)", "to", to, "subject", subject, "link", linkRe.FindString(body))
	return nil
}

// Last returns the most recent message.
func (l *LogSender) Last() Message {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last
}

// SMTPSender sends through an SMTP server; smtp.SendMail upgrades with STARTTLS when offered.
type SMTPSender struct {
	Host, Port, User, Password, From string
}

func (s SMTPSender) Send(_ context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+subject+s.From, "\r\n") {
		return fmt.Errorf("mail: header injection")
	}
	msg := "From: " + s.From + "\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body
	var a smtp.Auth
	if s.User != "" {
		a = smtp.PlainAuth("", s.User, s.Password, s.Host)
	}
	return smtp.SendMail(s.Host+":"+s.Port, a, s.From, []string{to}, []byte(msg))
}
