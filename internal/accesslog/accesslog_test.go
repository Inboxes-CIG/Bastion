package accesslog

import (
	"strings"
	"testing"
	"time"
)

func TestFormatCombined(t *testing.T) {
	line := FormatCombined(Entry{
		Time:      time.Date(2026, 12, 3, 10, 0, 0, 0, time.FixedZone("CET", 3600)),
		ClientIP:  "203.0.113.10",
		Method:    "GET",
		Path:      "/berichte/?x=1",
		Proto:     "HTTP/2.0",
		Status:    444,
		Bytes:     0,
		UserAgent: "test",
	})
	if !strings.Contains(line, `"GET /berichte/?x=1 HTTP/2.0" 444 0 "-" "test"`) {
		t.Fatalf("unexpected line: %s", line)
	}
}

func TestSubscribeReceivesEntry(t *testing.T) {
	l := New(10)
	_, ch, cancel := l.Subscribe()
	defer cancel()
	l.Record(Entry{ClientIP: "203.0.113.10", Status: 200})
	select {
	case e := <-ch:
		if e.ClientIP != "203.0.113.10" || e.Seq == 0 {
			t.Fatalf("unexpected entry: %+v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("no entry received")
	}
}
