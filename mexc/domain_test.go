package mexc

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in mexc_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "mexc" {
		t.Errorf("Scheme = %q, want mexc", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "mexc" {
		t.Errorf("Identity.Binary = %q, want mexc", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"BTCUSDT", "symbol", "BTCUSDT"},
		{"btcusdt", "symbol", "BTCUSDT"},
		{"BTC_USDT", "symbol", "BTCUSDT"},
		{"https://www.mexc.com/exchange/BTC_USDT", "symbol", "BTCUSDT"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("symbol", "BTCUSDT")
	want := "https://www.mexc.com/exchange/BTC_USDT"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "BTCUSDT")
	if err == nil {
		t.Error("expected error for unknown resource type, got nil")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	tk := &Ticker{Symbol: "BTCUSDT", Last: "63800.07", High: "64000", Low: "63000"}
	u, err := h.Mint(tk)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "mexc://symbol/BTCUSDT"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("mexc", "ETHUSDT")
	if err != nil || got.String() != "mexc://symbol/ETHUSDT" {
		t.Errorf("ResolveOn = (%q, %v), want mexc://symbol/ETHUSDT", got.String(), err)
	}
}
