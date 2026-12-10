package serve

import "testing"

func TestResolveAddr(t *testing.T) {
	cases := []struct {
		addr    string
		port    string
		want    string
		wantErr bool
	}{
		{"", "", ":8080", false},
		{"", "3000", ":3000", false},
		{"127.0.0.1", "", "127.0.0.1:8080", false},
		{"127.0.0.1", "3000", "127.0.0.1:3000", false},
		{"localhost", "9090", "localhost:9090", false},
		{"127.0.0.1:9000", "", "127.0.0.1:9000", false},
		{":9000", "", ":9000", false},
		{"127.0.0.1:9000", "4000", "127.0.0.1:4000", false},
		{"::1", "3000", "[::1]:3000", false},
		{"", "abc", "", true},
		{"", "0", "", true},
		{"", "70000", "", true},
	}
	for _, tc := range cases {
		got, err := ResolveAddr(tc.addr, tc.port)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ResolveAddr(%q, %q): expected error, got %q", tc.addr, tc.port, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ResolveAddr(%q, %q): unexpected err: %v", tc.addr, tc.port, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ResolveAddr(%q, %q) = %q, want %q", tc.addr, tc.port, got, tc.want)
		}
	}
}
