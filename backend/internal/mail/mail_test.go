package mail

import (
	"context"
	"testing"
)

func TestLogSender(t *testing.T) {
	l := &LogSender{}
	if err := l.Send(context.Background(), "a@b.c", "Hi", "go to https://x.test/reset/abc now"); err != nil {
		t.Fatal(err)
	}
	if m := l.Last(); m.To != "a@b.c" || m.Subject != "Hi" {
		t.Errorf("last = %+v", m)
	}
}

func TestSMTPRejectsHeaderInjection(t *testing.T) {
	err := SMTPSender{From: "x@y.z"}.Send(context.Background(), "a@b.c\r\nBcc: e@f.g", "s", "b")
	if err == nil {
		t.Fatal("want error")
	}
}
