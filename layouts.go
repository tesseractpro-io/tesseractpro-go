package tesseractpro

import (
	"context"
	"iter"
	"net/http"
	"net/url"
)

// ListParams pages a listing.
type ListParams struct {
	// Limit is the page size (1-200, server default 50).
	Limit int
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

func (p *ListParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListParams) query(cursor string) url.Values {
	if p == nil {
		return pageQuery(url.Values{}, 0, cursor)
	}
	return pageQuery(url.Values{}, p.Limit, cursor)
}

// LayoutsService reads layouts (scope layouts:read) and, through Charts,
// changes their charts (scope layouts:write).
type LayoutsService struct {
	client *Client
	// Charts reads and changes the charts of a layout.
	Charts *ChartsService
}

// List returns one page of the layouts the caller may edit, newest first
// (listLayouts).
func (s *LayoutsService) List(ctx context.Context, params *ListParams, opts ...RequestOption) (*LayoutPage, error) {
	return s.list(ctx, params, cursorOf(params), opts)
}

// ListAll iterates over all layouts the caller may edit.
func (s *LayoutsService) ListAll(ctx context.Context, params *ListParams, opts ...RequestOption) iter.Seq2[LayoutSummary, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]LayoutSummary, *string, error) {
		page, err := s.list(ctx, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *LayoutsService) list(ctx context.Context, params *ListParams, cursor string, opts []RequestOption) (*LayoutPage, error) {
	var out LayoutPage
	if _, err := s.client.do(ctx, http.MethodGet, "/layouts", params.query(cursor), nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get returns a layout with its charts (getLayout).
func (s *LayoutsService) Get(ctx context.Context, layoutID string, opts ...RequestOption) (*Layout, error) {
	var out Layout
	resp, err := s.client.do(ctx, http.MethodGet, "/layouts/"+pathEscape(layoutID), nil, nil, &out, opts)
	if err != nil {
		return nil, err
	}
	out.ETag = resp.header.Get("ETag")
	for i := range out.Charts {
		out.Charts[i].ETag = out.ETag
	}
	return &out, nil
}

// ChartsService reads and changes the charts of a layout.
type ChartsService struct{ client *Client }

func chartPath(layoutID, chartID string) string {
	return "/layouts/" + pathEscape(layoutID) + "/charts/" + pathEscape(chartID)
}

// Get returns one chart of a layout (getChart). Its ETag is the layout's.
func (s *ChartsService) Get(ctx context.Context, layoutID, chartID string, opts ...RequestOption) (*Chart, error) {
	var out Chart
	resp, err := s.client.do(ctx, http.MethodGet, chartPath(layoutID, chartID), nil, nil, &out, opts)
	if err != nil {
		return nil, err
	}
	out.ETag = resp.header.Get("ETag")
	return &out, nil
}

// Update sets a chart's market or timeframe and changes nothing else in the
// layout (updateChart). Pass WithIfMatch or WithIfMatchResource to apply
// the change only while the layout is unchanged.
func (s *ChartsService) Update(ctx context.Context, layoutID, chartID string, update ChartUpdate, opts ...RequestOption) (*Chart, error) {
	var out Chart
	resp, err := s.client.do(ctx, http.MethodPatch, chartPath(layoutID, chartID), nil, update, &out, opts)
	if err != nil {
		return nil, err
	}
	out.ETag = resp.header.Get("ETag")
	return &out, nil
}

// DrawingToolsService lists drawing tools (scope drawings:read).
type DrawingToolsService struct{ client *Client }

// List returns the drawing tools the caller can place (listDrawingTools).
func (s *DrawingToolsService) List(ctx context.Context, opts ...RequestOption) (*DrawingToolList, error) {
	var out DrawingToolList
	if _, err := s.client.do(ctx, http.MethodGet, "/drawing-tools", nil, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}
