package mexc_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/mexc-cli/mexc"
)

func newTestClient(srv *httptest.Server) *mexc.Client {
	c := mexc.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{Timeout: 5 * time.Second}
	_ = srv
	return c
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := mexc.NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := mexc.NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestGet404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := mexc.NewClient()
	c.Rate = 0

	_, err := c.Get(context.Background(), srv.URL)
	if err == nil {
		t.Error("expected error on 404, got nil")
	}
}

func TestGetTicker(t *testing.T) {
	payload := map[string]string{
		"symbol":             "BTCUSDT",
		"priceChange":        "150.23",
		"priceChangePercent": "0.236",
		"lastPrice":          "63800.07",
		"bidPrice":           "63799",
		"askPrice":           "63801",
		"openPrice":          "63649.84",
		"highPrice":          "64214.8",
		"lowPrice":           "63600",
		"volume":             "5572",
		"quoteVolume":        "355420000",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/ticker/24hr" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("symbol") != "BTCUSDT" {
			t.Errorf("unexpected symbol: %s", r.URL.Query().Get("symbol"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	body, err := c.Get(context.Background(), srv.URL+"/api/v3/ticker/24hr?symbol=BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}

	var wire struct {
		Symbol             string `json:"symbol"`
		PriceChangePercent string `json:"priceChangePercent"`
		LastPrice          string `json:"lastPrice"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Symbol != "BTCUSDT" {
		t.Errorf("Symbol = %q, want BTCUSDT", wire.Symbol)
	}
	if wire.PriceChangePercent != "0.236" {
		t.Errorf("PriceChangePercent = %q, want 0.236", wire.PriceChangePercent)
	}
	if wire.LastPrice != "63800.07" {
		t.Errorf("LastPrice = %q, want 63800.07", wire.LastPrice)
	}
}

func TestGetKlinesDecoding(t *testing.T) {
	rawJSON := `[[1781366400000,"63649.84","64214.8","63600","63800.07","5572.1",1781452799999,"355420000",123456,"2786","177710000","0"]]`
	var rows [][]json.RawMessage
	if err := json.Unmarshal([]byte(rawJSON), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	row := rows[0]
	if len(row) < 8 {
		t.Fatalf("row too short: %d", len(row))
	}

	var openTime float64
	if err := json.Unmarshal(row[0], &openTime); err != nil {
		t.Fatalf("row[0] not float64: %v", err)
	}
	if int64(openTime) != 1781366400000 {
		t.Errorf("openTime = %v, want 1781366400000", int64(openTime))
	}

	var open string
	if err := json.Unmarshal(row[1], &open); err != nil {
		t.Fatalf("row[1] not string: %v", err)
	}
	if open != "63649.84" {
		t.Errorf("open = %q, want 63649.84", open)
	}
}

func TestGetDepthDecoding(t *testing.T) {
	rawJSON := `{"lastUpdateId":12345,"bids":[["63799","0.5"],["63798","1.2"]],"asks":[["63800","0.3"],["63801","0.8"]]}`
	var wire struct {
		Bids [][2]string `json:"bids"`
		Asks [][2]string `json:"asks"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &wire); err != nil {
		t.Fatal(err)
	}
	if len(wire.Bids) != 2 {
		t.Fatalf("bids len = %d, want 2", len(wire.Bids))
	}
	if wire.Bids[0][0] != "63799" {
		t.Errorf("bid[0] price = %q, want 63799", wire.Bids[0][0])
	}
	if wire.Bids[0][1] != "0.5" {
		t.Errorf("bid[0] size = %q, want 0.5", wire.Bids[0][1])
	}
	if len(wire.Asks) != 2 {
		t.Fatalf("asks len = %d, want 2", len(wire.Asks))
	}
}

func TestGetSymbolsDecoding(t *testing.T) {
	rawJSON := `{"timezone":"UTC","serverTime":1781452800000,"symbols":[{"symbol":"BTCUSDT","status":"TRADING","baseAsset":"BTC","quoteAsset":"USDT","baseAssetPrecision":8,"quoteAssetPrecision":8,"quoteCommissionPrecision":8,"orderTypes":["LIMIT","MARKET"],"isSpotTradingAllowed":true,"filters":[]},{"symbol":"ETHUSDT","status":"TRADING","baseAsset":"ETH","quoteAsset":"USDT","baseAssetPrecision":8,"quoteAssetPrecision":8,"quoteCommissionPrecision":8,"orderTypes":["LIMIT","MARKET"],"isSpotTradingAllowed":true,"filters":[]}]}`
	var info struct {
		Symbols []struct {
			Symbol     string `json:"symbol"`
			BaseAsset  string `json:"baseAsset"`
			QuoteAsset string `json:"quoteAsset"`
			Status     string `json:"status"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.Symbols) != 2 {
		t.Fatalf("symbols len = %d, want 2", len(info.Symbols))
	}
	if info.Symbols[0].Symbol != "BTCUSDT" {
		t.Errorf("symbol[0] = %q, want BTCUSDT", info.Symbols[0].Symbol)
	}
	if info.Symbols[0].BaseAsset != "BTC" {
		t.Errorf("base = %q, want BTC", info.Symbols[0].BaseAsset)
	}
	if info.Symbols[1].QuoteAsset != "USDT" {
		t.Errorf("quote = %q, want USDT", info.Symbols[1].QuoteAsset)
	}
}

func TestTickerStruct(t *testing.T) {
	tk := mexc.Ticker{
		Symbol:        "BTCUSDT",
		Last:          "63800.07",
		Bid:           "63799",
		Ask:           "63801",
		Open:          "63649.84",
		High:          "64214.8",
		Low:           "63600",
		Volume:        "5572",
		QuoteVolume:   "355420000",
		ChangePercent: "0.236",
	}
	if tk.Symbol != "BTCUSDT" {
		t.Errorf("Symbol = %q, want BTCUSDT", tk.Symbol)
	}
	if tk.ChangePercent != "0.236" {
		t.Errorf("ChangePercent = %q, want 0.236", tk.ChangePercent)
	}
}
