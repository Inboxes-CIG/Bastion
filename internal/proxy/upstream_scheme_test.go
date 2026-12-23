package proxy

import "testing"

func TestApplyRequestScheme(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		tls     bool
		want    string
		wantErr bool
	}{
		{
			name: "https upstream becomes http for plain request",
			raw:  "https://backend.example/app?x=1",
			tls:  false,
			want: "http://backend.example/app?x=1",
		},
		{
			name: "http upstream becomes https for TLS request",
			raw:  "http://backend.example:8080/app?x=1",
			tls:  true,
			want: "https://backend.example:8080/app?x=1",
		},
		{
			name: "https stays https for TLS request",
			raw:  "https://backend.example",
			tls:  true,
			want: "https://backend.example",
		},
		{
			name: "http stays http for plain request",
			raw:  "http://backend.example",
			tls:  false,
			want: "http://backend.example",
		},
		{
			name: "IPv6 host and escaped path preserved",
			raw:  "https://[2001:db8::1]:8443/a%2Fb?q=a%20b",
			tls:  false,
			want: "http://[2001:db8::1]:8443/a%2Fb?q=a%20b",
		},
		{
			name:    "unsupported scheme rejected",
			raw:     "ftp://backend.example",
			tls:     true,
			wantErr: true,
		},
		{
			name:    "invalid URL rejected",
			raw:     "http://[::1",
			tls:     false,
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := applyRequestScheme(tc.raw, tc.tls)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("applyRequestScheme(%q) unexpectedly succeeded with %q", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("applyRequestScheme(%q): %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("applyRequestScheme(%q, tls=%v) = %q, want %q", tc.raw, tc.tls, got, tc.want)
			}
		})
	}
}
