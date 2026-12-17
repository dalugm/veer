package engine

import "testing"

func TestVLESSTarget(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"outbounds":[{"protocol":"freedom"},{"protocol":"vless","settings":{"vnext":[{"address":"example.org","port":443}]}}]}`, "example.org:443"},
		{`{"outbounds":[{"protocol":"vless","settings":{"address":"::1","port":123}}]}`, "[::1]:123"},
		{`{"outbounds":[{"protocol":"vless","settings":{"address":"localhost","port":0}}]}`, ""},
		{`{"outbounds":[{"protocol":"vless","settings":{"address":"localhost","port":443},"streamSettings":{"network":"kcp"}}]}`, ""},
		{`{"outbounds":[{"protocol":"vless","settings":{"address":"localhost","port":443}},{"protocol":"vless","settings":{"address":"localhost","port":444}}]}`, ""},
		{`{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"a","port":1},{"address":"b","port":2}]}}]}`, ""},
	} {
		if got, err := vlessTarget(
			[]byte(tc.input),
		); got != tc.want ||
			(err != nil) != (tc.want == "") {
			t.Errorf("%s: got %q, %v", tc.input, got, err)
		}
	}
}
