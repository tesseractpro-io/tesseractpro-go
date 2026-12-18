package tesseractpro

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// MeService reads the key in use (operation getMe).
type MeService struct{ client *Client }

// Get returns the key in use, its owner and its limits (getMe).
func (s *MeService) Get(ctx context.Context, opts ...RequestOption) (*Me, error) {
	var out Me
	if _, err := s.client.do(ctx, http.MethodGet, "/me", nil, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// MarketsService reads markets, quotes, candles and trades. Every call needs
// the market:read scope.
type MarketsService struct{ client *Client }

// ListMarketsParams filters and pages ListMarkets.
type ListMarketsParams struct {
	// AssetType keeps only markets of this asset type.
	AssetType AssetType
	// Query matches identifier, symbol or name, case-insensitively.
	Query string
	// Limit is the page size (1-200, server default 50).
	Limit int
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

func (p *ListMarketsParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	if p.AssetType != "" {
		q.Set("asset_type", string(p.AssetType))
	}
	if p.Query != "" {
		q.Set("q", p.Query)
	}
	return pageQuery(q, p.Limit, cursor)
}

// List returns one page of active markets, ordered by identifier
// (listMarkets).
func (s *MarketsService) List(ctx context.Context, params *ListMarketsParams, opts ...RequestOption) (*MarketPage, error) {
	return s.list(ctx, params, cursorOf(params), opts)
}

// ListAll iterates over all active markets matching params, fetching pages
// as needed.
func (s *MarketsService) ListAll(ctx context.Context, params *ListMarketsParams, opts ...RequestOption) iter.Seq2[Market, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Market, *string, error) {
		page, err := s.list(ctx, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *MarketsService) list(ctx context.Context, params *ListMarketsParams, cursor string, opts []RequestOption) (*MarketPage, error) {
	var out MarketPage
	if _, err := s.client.do(ctx, http.MethodGet, "/markets", params.query(cursor), nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

func cursorOf(p interface{ cursor() string }) string {
	if p == nil {
		return ""
	}
	return p.cursor()
}

func (p *ListMarketsParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

// Get returns one active market (getMarket).
func (s *MarketsService) Get(ctx context.Context, market string, opts ...RequestOption) (*Market, error) {
	var out Market
	if _, err := s.client.do(ctx, http.MethodGet, "/markets/"+pathEscape(market), nil, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Quotes returns the latest price and 24-hour change of up to 50 markets,
// in request order (listQuotes).
func (s *MarketsService) Quotes(ctx context.Context, markets []string, opts ...RequestOption) (*QuoteList, error) {
	q := url.Values{"markets": {strings.Join(markets, ",")}}
	var out QuoteList
	if _, err := s.client.do(ctx, http.MethodGet, "/quotes", q, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListCandlesParams selects candles. Timeframe is required.
type ListCandlesParams struct {
	Timeframe Timeframe
	// Start is the earliest bar open time to include; zero for no bound.
	Start time.Time
	// End excludes bars opening at or after it; zero for now.
	End time.Time
	// Limit is the number of bars per page (1-5000, server default 500).
	Limit  int
	Cursor string
}

func (p *ListCandlesParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListCandlesParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	q.Set("timeframe", string(p.Timeframe))
	setMillis(q, "start", p.Start)
	setMillis(q, "end", p.End)
	return pageQuery(q, p.Limit, cursor)
}

func setMillis(q url.Values, key string, t time.Time) {
	if !t.IsZero() {
		q.Set(key, strconv.FormatInt(t.UnixMilli(), 10))
	}
}

// Candles returns one page of a market's candles (listCandles). The first
// page holds the newest bars before End, oldest first; NextCursor walks
// back in time.
func (s *MarketsService) Candles(ctx context.Context, market string, params *ListCandlesParams, opts ...RequestOption) (*CandlePage, error) {
	return s.candles(ctx, market, params, cursorOf(params), opts)
}

// CandlesAll iterates over a market's candles page by page. Pages walk back
// in time, and each page is oldest first, so the sequence is not globally
// ordered: newest page first, ascending within a page.
func (s *MarketsService) CandlesAll(ctx context.Context, market string, params *ListCandlesParams, opts ...RequestOption) iter.Seq2[Candle, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Candle, *string, error) {
		page, err := s.candles(ctx, market, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *MarketsService) candles(ctx context.Context, market string, params *ListCandlesParams, cursor string, opts []RequestOption) (*CandlePage, error) {
	var out CandlePage
	if _, err := s.client.do(ctx, http.MethodGet, "/markets/"+pathEscape(market)+"/candles", params.query(cursor), nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListTradesParams selects trades. The window is at most 24 hours.
type ListTradesParams struct {
	// Start is the earliest trade time; zero for one hour before End.
	Start time.Time
	// End excludes trades at or after it; zero for now.
	End time.Time
	// Limit is the number of trades per page (1-5000, server default 1000).
	Limit  int
	Cursor string
}

func (p *ListTradesParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListTradesParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	setMillis(q, "start", p.Start)
	setMillis(q, "end", p.End)
	return pageQuery(q, p.Limit, cursor)
}

// Trades returns one page of a market's recorded trades, oldest first
// (listTrades). Markets whose Capabilities.Trades is false fail with a
// *NotFoundError with code trades-not-recorded.
func (s *MarketsService) Trades(ctx context.Context, market string, params *ListTradesParams, opts ...RequestOption) (*TradePage, error) {
	return s.trades(ctx, market, params, cursorOf(params), opts)
}

// TradesAll iterates over a market's recorded trades in the window, oldest
// first.
func (s *MarketsService) TradesAll(ctx context.Context, market string, params *ListTradesParams, opts ...RequestOption) iter.Seq2[Trade, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Trade, *string, error) {
		page, err := s.trades(ctx, market, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *MarketsService) trades(ctx context.Context, market string, params *ListTradesParams, cursor string, opts []RequestOption) (*TradePage, error) {
	var out TradePage
	if _, err := s.client.do(ctx, http.MethodGet, "/markets/"+pathEscape(market)+"/trades", params.query(cursor), nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}
