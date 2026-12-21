package tesseractpro

import (
	"context"
	"iter"
	"net/http"
	"net/url"
)

// Indicator is an indicator you can put on a chart.
type Indicator struct {
	// ScriptID is the indicator's script, as ChartIndicatorCreate takes it.
	ScriptID    string `json:"script_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Source is "built_in", "own" (one of your scripts) or "shared".
	Source string `json:"source"`
	// Overlay reports whether the indicator draws on the price pane.
	Overlay bool `json:"overlay"`
	// OrderFlow reports whether the indicator reads recorded trades; it draws
	// nothing on a market without them (MarketCapabilities.Trades).
	OrderFlow bool `json:"order_flow"`
	// Inputs are the indicator's inputs with their defaults.
	Inputs []ScriptInput `json:"inputs"`
}

// IndicatorPage is a page of indicators.
type IndicatorPage struct {
	Data       []Indicator `json:"data"`
	NextCursor *string     `json:"next_cursor"`
}

// ListIndicatorsParams searches and pages the indicators.
type ListIndicatorsParams struct {
	// Query keeps the indicators that hold each of its words.
	Query string
	// Limit is the page size (1-200, server default 50).
	Limit int
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

func (p *ListIndicatorsParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListIndicatorsParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	if p.Query != "" {
		q.Set("query", p.Query)
	}
	return pageQuery(q, p.Limit, cursor)
}

// IndicatorCatalogService lists the indicators you can put on a chart: the
// built-in ones, your own scripts and those shared with you. Scope
// layouts:read.
type IndicatorCatalogService struct{ client *Client }

// List returns a page of the indicators (listIndicators).
func (s *IndicatorCatalogService) List(ctx context.Context, params *ListIndicatorsParams, opts ...RequestOption) (*IndicatorPage, error) {
	return s.list(ctx, params, cursorOf(params), opts)
}

// ListAll iterates over all the indicators.
func (s *IndicatorCatalogService) ListAll(ctx context.Context, params *ListIndicatorsParams, opts ...RequestOption) iter.Seq2[Indicator, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Indicator, *string, error) {
		page, err := s.list(ctx, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *IndicatorCatalogService) list(ctx context.Context, params *ListIndicatorsParams, cursor string, opts []RequestOption) (*IndicatorPage, error) {
	return call[IndicatorPage](ctx, s.client, http.MethodGet, "/indicators", params.query(cursor), nil, opts)
}
