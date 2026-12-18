package tesseractpro

import (
	"context"
	"iter"
	"net/http"
	"net/url"
)

// DrawingsService reads (scope drawings:read) and creates, changes and
// deletes (scope drawings:write) drawings.
type DrawingsService struct{ client *Client }

// ListDrawingsParams selects the drawings of a layout. Market is required.
type ListDrawingsParams struct {
	Market string
	// Timeframe keeps the drawings made on this timeframe plus the market's
	// global drawings; empty for all.
	Timeframe Timeframe
	// Limit is the page size (1-200, server default 50).
	Limit  int
	Cursor string
}

func (p *ListDrawingsParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListDrawingsParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	q.Set("market", p.Market)
	if p.Timeframe != "" {
		q.Set("timeframe", string(p.Timeframe))
	}
	return pageQuery(q, p.Limit, cursor)
}

func layoutDrawingsPath(layoutID string) string {
	return "/layouts/" + pathEscape(layoutID) + "/drawings"
}

// List returns one page of a layout's drawings on one market, oldest first
// (listDrawings).
func (s *DrawingsService) List(ctx context.Context, layoutID string, params *ListDrawingsParams, opts ...RequestOption) (*DrawingPage, error) {
	return s.list(ctx, layoutID, params, cursorOf(params), opts)
}

// ListAll iterates over a layout's drawings on one market.
func (s *DrawingsService) ListAll(ctx context.Context, layoutID string, params *ListDrawingsParams, opts ...RequestOption) iter.Seq2[Drawing, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Drawing, *string, error) {
		page, err := s.list(ctx, layoutID, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *DrawingsService) list(ctx context.Context, layoutID string, params *ListDrawingsParams, cursor string, opts []RequestOption) (*DrawingPage, error) {
	var out DrawingPage
	if _, err := s.client.do(ctx, http.MethodGet, layoutDrawingsPath(layoutID), params.query(cursor), nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Create draws on a chart of a layout (createDrawing). The drawing is
// validated against its tool (DrawingTools.List). The request carries an
// Idempotency-Key, generated unless WithIdempotencyKey sets one, so retries
// never create a second drawing.
func (s *DrawingsService) Create(ctx context.Context, layoutID string, drawing DrawingCreate, opts ...RequestOption) (*Drawing, error) {
	return s.one(ctx, http.MethodPost, layoutDrawingsPath(layoutID), drawing, opts)
}

// Get returns one drawing (getDrawing).
func (s *DrawingsService) Get(ctx context.Context, drawingID string, opts ...RequestOption) (*Drawing, error) {
	return s.one(ctx, http.MethodGet, "/drawings/"+pathEscape(drawingID), nil, opts)
}

// Update changes a drawing (updateDrawing). Pass WithIfMatch or
// WithIfMatchResource to apply it only while the drawing is unchanged.
func (s *DrawingsService) Update(ctx context.Context, drawingID string, update DrawingUpdate, opts ...RequestOption) (*Drawing, error) {
	return s.one(ctx, http.MethodPatch, "/drawings/"+pathEscape(drawingID), update, opts)
}

// Delete deletes a drawing (deleteDrawing). Pass WithIfMatch or
// WithIfMatchResource to delete it only while it is unchanged.
func (s *DrawingsService) Delete(ctx context.Context, drawingID string, opts ...RequestOption) error {
	_, err := s.client.do(ctx, http.MethodDelete, "/drawings/"+pathEscape(drawingID), nil, nil, nil, opts)
	return err
}

// one sends a request answered with one drawing and records its ETag.
func (s *DrawingsService) one(ctx context.Context, method, path string, body any, opts []RequestOption) (*Drawing, error) {
	var out Drawing
	resp, err := s.client.do(ctx, method, path, nil, body, &out, opts)
	if err != nil {
		return nil, err
	}
	out.ETag = resp.header.Get("ETag")
	return &out, nil
}
