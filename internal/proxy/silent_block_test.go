package proxy

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"testing"
)

// noHijackWriter models HTTP/2-style writers that cannot be hijacked.
type noHijackWriter struct {
	header http.Header
	status int
}

func (w *noHijackWriter) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}

func (w *noHijackWriter) WriteHeader(code int) { w.status = code }

func (w *noHijackWriter) Write(b []byte) (int, error) { return len(b), nil }

func (w *noHijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, errors.New("hijacking not supported")
}

func TestSilentBlockMarks444AndAbortsWithoutResponse(t *testing.T) {
	base := &noHijackWriter{}
	sw := &statusRecorder{ResponseWriter: base, status: http.StatusOK}

	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Fatalf("recover = %v, want http.ErrAbortHandler", r)
		}
		if sw.status != statusSilentBlock {
			t.Fatalf("logged status = %d, want %d", sw.status, statusSilentBlock)
		}
		if base.status != 0 {
			t.Fatalf("response status = %d, want no response headers", base.status)
		}
	}()

	silentBlock(sw)
	t.Fatal("silentBlock returned instead of aborting")
}
