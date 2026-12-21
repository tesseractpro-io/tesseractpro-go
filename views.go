package tesseractpro

import (
	"context"
	"net/http"
	"time"
)

// ViewCurrent names the view the user interacted with last.
const ViewCurrent = "current"

// View is a chart open in the app: one browser tab, window or phone
// showing the app.
type View struct {
	// ID is the view's id, for as long as its tab stays open.
	ID string `json:"id"`
	// Label names the tab's browser and operating system ("Chrome on macOS").
	Label string `json:"label"`
	// Device is "desktop" or "phone"; an open set.
	Device string `json:"device"`
	// Current: the view the user interacted with last.
	Current bool `json:"current"`
	// LayoutID is the layout the tab shows; nil before it shows one.
	LayoutID *string `json:"layout_id"`
	// ChartID is the chart the tab shows, the focused one when the layout
	// holds several; nil before it shows one.
	ChartID *string `json:"chart_id"`
	// Market is the market the chart shows.
	Market *string `json:"market"`
	// Timeframe is the chart's timeframe; nil when it cannot be written in
	// the public form (below one second).
	Timeframe *Timeframe `json:"timeframe"`
	// VisibleStart and VisibleEnd are the open times (epoch ms) of the first
	// and last bar on screen; nil before the chart shows bars.
	VisibleStart *int64 `json:"visible_start"`
	VisibleEnd   *int64 `json:"visible_end"`
	// Live: the newest bar is on screen and the chart follows new bars.
	Live bool `json:"live"`
	// OpenedAt is when the tab opened.
	OpenedAt time.Time `json:"opened_at"`
	// LastActiveAt is when the user last interacted with the tab; nil when
	// not yet.
	LastActiveAt *time.Time `json:"last_active_at"`
}

// ViewList is every open view, the current one first.
type ViewList struct {
	// Data are the open views.
	Data []View `json:"data"`
}

// ViewRange is the time range SetRange shows: Span (optionally with End),
// Start and End, Start alone, or End alone (the zoom stays).
type ViewRange struct {
	// Span is how much time to show: a count and a unit, m, h, D, W, M or Y
	// ("2W"); not with Start.
	Span *string `json:"span,omitempty"`
	// Start is the first time to show, epoch ms.
	Start *int64 `json:"start,omitempty"`
	// End is the last time to show, epoch ms.
	End *int64 `json:"end,omitempty"`
}

// ViewsService reads the charts open in the app (scope layouts:read), zooms
// and scrolls them and puts indicators on them (scope layouts:write).
type ViewsService struct{ client *Client }

func viewPath(viewID string) string { return "/views/" + pathEscape(viewID) }

// List returns every open view, the current one first (listViews).
func (s *ViewsService) List(ctx context.Context, opts ...RequestOption) (*ViewList, error) {
	var out ViewList
	if _, err := s.client.do(ctx, http.MethodGet, "/views", nil, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get returns one view, or the current one with ViewCurrent (getView).
func (s *ViewsService) Get(ctx context.Context, viewID string, opts ...RequestOption) (*View, error) {
	var out View
	if _, err := s.client.do(ctx, http.MethodGet, viewPath(viewID), nil, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetRange zooms and scrolls the view's chart, live in that tab only
// (setChartView). It returns the view as the tab reports it afterwards, or
// as it was when the tab did not confirm in time.
func (s *ViewsService) SetRange(ctx context.Context, viewID string, r ViewRange, opts ...RequestOption) (*View, error) {
	var out View
	if _, err := s.client.do(ctx, http.MethodPut, viewPath(viewID)+"/range", nil, r, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddIndicator puts an indicator script on the view's chart
// (addViewIndicator); open apps show it at once.
func (s *ViewsService) AddIndicator(ctx context.Context, viewID string, indicator ChartIndicatorCreate, opts ...RequestOption) (*ChartIndicator, error) {
	return call[ChartIndicator](ctx, s.client, http.MethodPost, viewPath(viewID)+"/indicators", nil, indicator, opts)
}
