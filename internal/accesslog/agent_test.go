package accesslog

import "testing"

func TestAnnotateEntries(t *testing.T) {
	entries := []Entry{
		{UserAgent: "Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)"},
		{UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"},
		{UserAgent: "Mozilla/5.0 (compatible; OusanBot/1.0; +https://ousan.io/bot)"},
	}
	AnnotateEntries(entries)
	if entries[0].AgentLabel != "GPTBot (OpenAI)" || !entries[0].AgentBot || entries[0].AgentCategory != "ai" {
		t.Fatalf("known bot annotation: %+v", entries[0])
	}
	if entries[1].AgentLabel != "Chrome 157 · Windows" || entries[1].AgentBot {
		t.Fatalf("browser annotation: %+v", entries[1])
	}
	if entries[2].AgentLabel != "OusanBot" || !entries[2].AgentBot || entries[2].AgentCategory != "unknown" {
		t.Fatalf("unknown bot annotation: %+v", entries[2])
	}
	AnnotateEntries(nil)
}
