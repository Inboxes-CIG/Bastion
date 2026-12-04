package notify

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/inboxes-cig/bastion/internal/settings"
)

func TestParseRecipients(t *testing.T) {
	got, err := ParseRecipients([]string{"a@example.test", " A@example.test ", "", "b@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "a@example.test" || got[1] != "b@example.test" {
		t.Fatalf("unexpected recipients: %+v", got)
	}
	if _, err := ParseRecipients([]string{"not-an-email"}); err == nil {
		t.Fatal("invalid recipient accepted")
	}
}

func TestMailerPlainSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dataCh := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		w("220 test ESMTP")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					dataCh <- data.String()
					w("250 OK")
					continue
				}
				data.WriteString(line + "\n")
				continue
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				w("250-test")
				w("250 OK")
			case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"):
				w("250 OK")
			case upper == "DATA":
				inData = true
				w("354 End data with <CR><LF>.<CR><LF>")
			case upper == "QUIT":
				w("221 Bye")
				return
			default:
				w("250 OK")
			}
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	m := New(settings.Notifications{
		Host: "127.0.0.1",
		Port: port,
		TLS:  "none",
		From: "bastion@example.test",
	})
	if err := m.Send([]string{"ops@example.test"}, "Test betreff", "Hallo\nWelt"); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-dataCh:
		for _, want := range []string{"To: ops@example.test", "Hallo", "Welt"} {
			if !strings.Contains(msg, want) {
				t.Fatalf("message missing %q:\n%s", want, msg)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no message received")
	}
}
