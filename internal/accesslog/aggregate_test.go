package accesslog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAggregateTailerFeedsLiveView(t *testing.T) {
	dir := t.TempDir()
	name := "access-" + time.Now().Format("2006-01-02") + ".jsonl"
	path := filepath.Join(dir, name)
	initial := Entry{Time: time.Now().Add(-time.Minute), Domain: "old.example", Worker: "worker-a"}
	b, err := json.Marshal(initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o640); err != nil {
		t.Fatal(err)
	}

	l := NewWithPersistence(dir, dir, 100, 1)
	l.SetWorker("master")
	defer l.Close()

	appended := Entry{Time: time.Now(), Domain: "new.example", Worker: "worker-b", Status: 200}
	b, err = json.Marshal(appended)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(f, "%s\n", b); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rows, _ := l.Query(Query{Limit: 10})
		for _, e := range rows {
			if e.Worker == "worker-b" && e.Domain == "new.example" {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("tailer did not ingest the worker entry")
}
