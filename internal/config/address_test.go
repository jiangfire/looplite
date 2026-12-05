package config

import "testing"

func TestListenAddrFollowsTheFlagAndThenTheEnvironment(t *testing.T) {
	t.Setenv(envHTTPPort, "")

	// The flag wins: an operator who names an address gets exactly that one.
	if got, err := ListenAddr("0.0.0.0:18090"); err != nil || got != "0.0.0.0:18090" {
		t.Fatalf("ListenAddr with a flag = %q, %v", got, err)
	}

	// Without a flag the port of the environment decides.
	t.Setenv(envHTTPPort, "9090")
	if got, err := ListenAddr(""); err != nil || got != ":9090" {
		t.Fatalf("ListenAddr with a port = %q, %v", got, err)
	}

	// And a deployment that says nothing gets the default port.
	t.Setenv(envHTTPPort, "")
	if got, err := ListenAddr(""); err != nil || got != ":"+fallbackHTTPPort {
		t.Fatalf("ListenAddr with the default = %q, %v", got, err)
	}
}

func TestResolveHTTPPort(t *testing.T) {
	cases := []struct {
		value   string
		want    string
		wantErr bool
	}{
		{value: "", want: fallbackHTTPPort},
		{value: "   ", want: fallbackHTTPPort},
		{value: " 9090 ", want: "9090"},
		{value: "1", want: "1"},
		{value: "65535", want: "65535"},
		{value: "0", wantErr: true},
		{value: "65536", wantErr: true},
		{value: "http", wantErr: true},
	}
	for _, tc := range cases {
		t.Setenv(envHTTPPort, tc.value)
		got, err := resolveHTTPPort()
		if tc.wantErr {
			if err == nil {
				t.Fatalf("resolveHTTPPort(%q) 没有报错", tc.value)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("resolveHTTPPort(%q) = %q, %v; want %q", tc.value, got, err, tc.want)
		}
	}
}

func TestListenAddrStopsOnAnImpossiblePort(t *testing.T) {
	t.Setenv(envHTTPPort, "70000")
	if _, err := ListenAddr(""); err == nil {
		t.Fatal("ListenAddr 接受了越界的 LOOPLITE_HTTP_PORT")
	}
}
