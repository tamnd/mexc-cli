package mexc

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes MEXC public market data as a kit Domain: a driver that a
// multi-domain host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/mexc-cli/mexc"
//
// The init below registers it; the host then dereferences mexc:// URIs by
// routing to the operations Register installs. The same Domain also builds the
// standalone mexc binary (see cli.NewApp), so the binary and a host share
// one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the MEXC driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "mexc",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "mexc",
			Short:  "A command line for MEXC public market data.",
			Long: `A command line for MEXC public market data.

mexc reads public MEXC API data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools.
No API key required for market data.`,
			Site: "www.mexc.com",
			Repo: "https://github.com/tamnd/mexc-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name: "ticker", Group: "market", Single: true,
		Summary: "24-hour rolling stats for a symbol", URIType: "symbol", Resolver: true,
		Args: []kit.Arg{{Name: "symbol", Help: "trading pair e.g. BTCUSDT"}},
	}, getTicker)

	kit.Handle(app, kit.OpMeta{
		Name: "klines", Group: "market", List: true,
		Summary: "Candlestick bars for a symbol", URIType: "symbol",
		Args: []kit.Arg{{Name: "symbol", Help: "trading pair e.g. BTCUSDT"}},
	}, getKlines)

	kit.Handle(app, kit.OpMeta{
		Name: "depth", Group: "market", List: true,
		Summary: "Order book for a symbol", URIType: "symbol",
		Args: []kit.Arg{{Name: "symbol", Help: "trading pair e.g. BTCUSDT"}},
	}, getDepth)

	kit.Handle(app, kit.OpMeta{
		Name: "symbols", Group: "market", List: true,
		Summary: "Trading pairs listed on MEXC", URIType: "symbol",
	}, getSymbols)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type tickerInput struct {
	Symbol string  `kit:"arg" help:"trading pair e.g. BTCUSDT"`
	Client *Client `kit:"inject"`
}

type klinesInput struct {
	Symbol   string  `kit:"arg" help:"trading pair e.g. BTCUSDT"`
	Interval string  `kit:"flag" help:"1m|5m|15m|30m|60m|4h|1d|1w|1M" default:"1d"`
	Limit    int     `kit:"flag,inherit" help:"max candles" default:"30"`
	Client   *Client `kit:"inject"`
}

type depthInput struct {
	Symbol string  `kit:"arg" help:"trading pair e.g. BTCUSDT"`
	Depth  int     `kit:"flag" help:"order book depth (levels per side)" default:"10"`
	Client *Client `kit:"inject"`
}

type symbolsInput struct {
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Quote  string  `kit:"flag" help:"filter by quote asset e.g. USDT"`
	Status string  `kit:"flag" help:"filter by status" default:"TRADING"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getTicker(ctx context.Context, in tickerInput, emit func(*Ticker) error) error {
	t, err := in.Client.GetTicker(ctx, strings.ToUpper(strings.TrimSpace(in.Symbol)))
	if err != nil {
		return mapErr(err)
	}
	return emit(t)
}

func getKlines(ctx context.Context, in klinesInput, emit func(*Kline) error) error {
	interval := in.Interval
	if interval == "" {
		interval = "1d"
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 30
	}
	klines, err := in.Client.GetKlines(ctx, strings.ToUpper(strings.TrimSpace(in.Symbol)), interval, limit)
	if err != nil {
		return mapErr(err)
	}
	for _, k := range klines {
		if err := emit(k); err != nil {
			return err
		}
	}
	return nil
}

func getDepth(ctx context.Context, in depthInput, emit func(*Order) error) error {
	limit := in.Depth
	if limit <= 0 {
		limit = 10
	}
	orders, err := in.Client.GetDepth(ctx, strings.ToUpper(strings.TrimSpace(in.Symbol)), limit)
	if err != nil {
		return mapErr(err)
	}
	for _, o := range orders {
		if err := emit(o); err != nil {
			return err
		}
	}
	return nil
}

func getSymbols(ctx context.Context, in symbolsInput, emit func(*Symbol) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	status := in.Status
	if status == "" {
		status = "TRADING"
	}
	syms, err := in.Client.GetSymbols(ctx, in.Quote, status, limit)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range syms {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: URI-native string functions, pure and network-free ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty mexc reference")
	}
	if strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://") {
		// Extract symbol from trade URL path, e.g. https://www.mexc.com/exchange/BTC_USDT
		parts := strings.Split(strings.TrimRight(input, "/"), "/")
		last := parts[len(parts)-1]
		id = strings.ToUpper(strings.ReplaceAll(last, "_", ""))
	} else {
		id = strings.ToUpper(strings.ReplaceAll(input, "_", ""))
	}
	if id == "" {
		return "", "", errs.Usage("unrecognized mexc reference: %q", input)
	}
	return "symbol", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "symbol" {
		return "", errs.Usage("mexc has no resource type %q", uriType)
	}
	return "https://www.mexc.com/exchange/" + tradeSlug(id), nil
}

// tradeSlug converts a symbol like BTCUSDT into BTC_USDT for use in trade URLs.
func tradeSlug(symbol string) string {
	quotes := []string{"USDT", "USDC", "BUSD", "BTC", "ETH", "BNB", "DAI", "TRX", "XRP"}
	for _, q := range quotes {
		if strings.HasSuffix(symbol, q) {
			base := symbol[:len(symbol)-len(q)]
			if base != "" {
				return base + "_" + q
			}
		}
	}
	return symbol
}

// mapErr converts a library error into the kit error kind that carries the right
// exit code.
func mapErr(err error) error {
	return err
}
