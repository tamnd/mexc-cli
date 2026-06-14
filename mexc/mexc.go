// Package mexc is the library behind the mexc command line:
// the HTTP client, request shaping, and the typed data models for MEXC public market data.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
// MEXC uses a Binance-compatible v3 API so endpoints are identical in shape.
package mexc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to MEXC.
const DefaultUserAgent = "mexc-cli/0.1 (tamnd87@gmail.com)"

// Host is the API host this client talks to.
const Host = "api.mexc.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Client talks to the MEXC public API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 15s timeout, a 200ms
// minimum gap between requests, and three retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 15 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   3,
	}
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings. The caller owns nothing extra; the body is read
// fully and closed here.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- data models ---

// Ticker holds 24-hour rolling-window statistics for a symbol.
type Ticker struct {
	Symbol        string `kit:"id" json:"symbol"`
	Last          string `json:"last"`
	Bid           string `json:"bid"`
	Ask           string `json:"ask"`
	Open          string `json:"open"`
	High          string `json:"high"`
	Low           string `json:"low"`
	Volume        string `json:"volume"`
	QuoteVolume   string `json:"quote_volume"`
	ChangePercent string `json:"change_percent"`
}

// Kline is one OHLCV candlestick bar.
type Kline struct {
	OpenTime  int64  `kit:"id" json:"open_time"`
	Open      string `json:"open"`
	High      string `json:"high"`
	Low       string `json:"low"`
	Close     string `json:"close"`
	Volume    string `json:"volume"`
	CloseTime int64  `json:"close_time"`
	QuoteVol  string `json:"quote_vol"`
}

// Order is one entry in the order book (bid or ask).
type Order struct {
	Side  string `kit:"id" json:"side"`
	Price string `json:"price"`
	Size  string `json:"size"`
}

// Symbol describes a trading pair listed on MEXC.
type Symbol struct {
	Symbol string `kit:"id" json:"symbol"`
	Base   string `json:"base"`
	Quote  string `json:"quote"`
	Status string `json:"status"`
}

// --- wire types ---

type wireTicker struct {
	Symbol             string `json:"symbol"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	LastPrice          string `json:"lastPrice"`
	BidPrice           string `json:"bidPrice"`
	AskPrice           string `json:"askPrice"`
	OpenPrice          string `json:"openPrice"`
	HighPrice          string `json:"highPrice"`
	LowPrice           string `json:"lowPrice"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
}

func (w wireTicker) toTicker() *Ticker {
	return &Ticker{
		Symbol:        w.Symbol,
		Last:          w.LastPrice,
		Bid:           w.BidPrice,
		Ask:           w.AskPrice,
		Open:          w.OpenPrice,
		High:          w.HighPrice,
		Low:           w.LowPrice,
		Volume:        w.Volume,
		QuoteVolume:   w.QuoteVolume,
		ChangePercent: w.PriceChangePercent,
	}
}

type exchangeInfoResponse struct {
	Symbols []struct {
		Symbol     string `json:"symbol"`
		BaseAsset  string `json:"baseAsset"`
		QuoteAsset string `json:"quoteAsset"`
		Status     string `json:"status"`
	} `json:"symbols"`
}

// --- API methods ---

// GetTicker fetches 24-hour rolling stats for a single symbol.
func (c *Client) GetTicker(ctx context.Context, symbol string) (*Ticker, error) {
	u := BaseURL + "/api/v3/ticker/24hr?symbol=" + url.QueryEscape(symbol)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var w wireTicker
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("parse ticker: %w", err)
	}
	return w.toTicker(), nil
}

// GetKlines fetches candlestick data for a symbol.
func (c *Client) GetKlines(ctx context.Context, symbol, interval string, limit int) ([]*Kline, error) {
	u := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=%s&limit=%d",
		BaseURL, url.QueryEscape(symbol), url.QueryEscape(interval), limit)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("parse klines: %w", err)
	}
	out := make([]*Kline, 0, len(rows))
	for _, row := range rows {
		if len(row) < 8 {
			continue
		}
		k := &Kline{}
		var ts float64
		if err := json.Unmarshal(row[0], &ts); err == nil {
			k.OpenTime = int64(ts)
		}
		var s string
		if err := json.Unmarshal(row[1], &s); err == nil {
			k.Open = s
		}
		s = ""
		if err := json.Unmarshal(row[2], &s); err == nil {
			k.High = s
		}
		s = ""
		if err := json.Unmarshal(row[3], &s); err == nil {
			k.Low = s
		}
		s = ""
		if err := json.Unmarshal(row[4], &s); err == nil {
			k.Close = s
		}
		s = ""
		if err := json.Unmarshal(row[5], &s); err == nil {
			k.Volume = s
		}
		var ct float64
		if err := json.Unmarshal(row[6], &ct); err == nil {
			k.CloseTime = int64(ct)
		}
		s = ""
		if err := json.Unmarshal(row[7], &s); err == nil {
			k.QuoteVol = s
		}
		out = append(out, k)
	}
	return out, nil
}

// GetDepth fetches the order book for a symbol and returns bids then asks.
func (c *Client) GetDepth(ctx context.Context, symbol string, limit int) ([]*Order, error) {
	u := fmt.Sprintf("%s/api/v3/depth?symbol=%s&limit=%d",
		BaseURL, url.QueryEscape(symbol), limit)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var wire struct {
		Bids [][2]string `json:"bids"`
		Asks [][2]string `json:"asks"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("parse depth: %w", err)
	}
	out := make([]*Order, 0, len(wire.Bids)+len(wire.Asks))
	for _, b := range wire.Bids {
		out = append(out, &Order{Side: "bid", Price: b[0], Size: b[1]})
	}
	for _, a := range wire.Asks {
		out = append(out, &Order{Side: "ask", Price: a[0], Size: a[1]})
	}
	return out, nil
}

// statusLabel maps MEXC wire status codes to human-readable strings.
// MEXC uses numeric status values (e.g. "1" for trading) instead of Binance's "TRADING".
func statusLabel(s string) string {
	switch s {
	case "1":
		return "TRADING"
	case "0":
		return "INACTIVE"
	default:
		return s
	}
}

// GetSymbols fetches all trading pairs from exchangeInfo, with optional quote and status filters.
// status should be the human-readable form: "TRADING" or "INACTIVE".
func (c *Client) GetSymbols(ctx context.Context, quote, status string, limit int) ([]*Symbol, error) {
	body, err := c.Get(ctx, BaseURL+"/api/v3/exchangeInfo")
	if err != nil {
		return nil, err
	}
	var info exchangeInfoResponse
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("parse exchangeInfo: %w", err)
	}
	quote = strings.ToUpper(strings.TrimSpace(quote))
	status = strings.ToUpper(strings.TrimSpace(status))
	out := make([]*Symbol, 0)
	for _, s := range info.Symbols {
		label := statusLabel(s.Status)
		if quote != "" && s.QuoteAsset != quote {
			continue
		}
		if status != "" && label != status {
			continue
		}
		out = append(out, &Symbol{
			Symbol: s.Symbol,
			Base:   s.BaseAsset,
			Quote:  s.QuoteAsset,
			Status: label,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}
