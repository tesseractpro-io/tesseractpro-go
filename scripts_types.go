package tesseractpro

import "time"

// ScriptSummary is one of your scripts in a list.
type ScriptSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Type is "indicator", "library" (a script that declares library()) or
	// "tool" (a drawing tool made in the script editor).
	Type string `json:"type"`
	// Overlay reports whether the indicator draws on the price pane.
	Overlay bool `json:"overlay"`
	// Revision counts the saved versions of the source, from 1.
	Revision  int       `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ScriptPage is a page of your scripts.
type ScriptPage struct {
	Data       []ScriptSummary `json:"data"`
	NextCursor *string         `json:"next_cursor"`
}

// Script is one of your scripts with its source and inputs.
type Script struct {
	ScriptSummary
	// Source is the script's TScript source.
	Source string `json:"source"`
	// Inputs are the script's settings, as addIndicator takes them.
	Inputs []ScriptInput `json:"inputs"`
	// ETag is the version the script was read at, for WithIfMatch.
	ETag string `json:"-"`
}

// GetETag implements Versioned.
func (s *Script) GetETag() string { return s.ETag }

// ScriptInput is a setting of a script.
type ScriptInput struct {
	// ID is the key of the input in ChartIndicator.Inputs.
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Type    string   `json:"type"`
	Default any      `json:"default"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Step    *float64 `json:"step,omitempty"`
	Options []string `json:"options,omitempty"`
}

// ScriptCreate is a new script.
type ScriptCreate struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source"`
}

// ScriptUpdate changes a script; nil fields stay as they are.
type ScriptUpdate struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Source      *string `json:"source,omitempty"`
}

// ChartIndicator is an indicator on a chart.
type ChartIndicator struct {
	ID string `json:"id"`
	// LayoutID and ChartID are the chart the indicator is on.
	LayoutID string         `json:"layout_id"`
	ChartID  string         `json:"chart_id"`
	ScriptID string         `json:"script_id"`
	Overlay  bool           `json:"overlay"`
	Inputs   map[string]any `json:"inputs"`
}

// ChartIndicatorList is the indicators on a chart.
type ChartIndicatorList struct {
	Data []ChartIndicator `json:"data"`
}

// ChartIndicatorCreate is an indicator to put on a chart.
type ChartIndicatorCreate struct {
	ScriptID string `json:"script_id"`
	// Inputs set the script's inputs by ID; the others keep their defaults.
	Inputs map[string]any `json:"inputs,omitempty"`
}

// IndicatorOutputParams are the parameters of getIndicatorOutput.
type IndicatorOutputParams struct {
	// Bars is how many of the newest bars to answer, 1 to 500 (default 20).
	Bars int
}

// IndicatorOutput is what an indicator draws on the newest bars of its
// chart, or the error that stops it.
type IndicatorOutput struct {
	IndicatorID string `json:"indicator_id"`
	ScriptID    string `json:"script_id"`
	Market      string `json:"market"`
	Timeframe   string `json:"timeframe"`
	// OK is false when the script stops with an error; Error says why.
	OK    bool    `json:"ok"`
	Error *string `json:"error"`
	// Time is the open time of each bar, in Unix milliseconds.
	Time  []int64         `json:"time"`
	Plots []IndicatorPlot `json:"plots"`
	Logs  []IndicatorLog  `json:"logs"`
}

// IndicatorPlot is one plot's values, one per bar of IndicatorOutput.Time;
// nil where the plot has no value.
type IndicatorPlot struct {
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	Values []*float64 `json:"values"`
}

// IndicatorLog is a message the script logged.
type IndicatorLog struct {
	Time    int64  `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}
