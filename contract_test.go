package tesseractpro

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
	"github.com/tesseractpro-io/tesseractpro-go/spec"
)

// openAPITypes maps every component schema of spec/openapi.yaml to its Go
// counterpart. TestSchemasHaveGoTypes fails when the spec gains a schema
// that is missing here.
var openAPITypes = map[string]any{
	"Problem":              Problem{},
	"ProblemCode":          ProblemCode(""),
	"FieldError":           FieldError{},
	"Scope":                Scope(""),
	"Timeframe":            Timeframe(""),
	"MarketId":             "",
	"ChartId":              "",
	"AssetType":            AssetType(""),
	"Me":                   Me{},
	"ApiKeyInfo":           APIKeyInfo{},
	"RateLimits":           RateLimits{},
	"Market":               Market{},
	"MarketCapabilities":   MarketCapabilities{},
	"MarketPage":           MarketPage{},
	"NextCursor":           (*string)(nil),
	"Quote":                Quote{},
	"QuoteList":            QuoteList{},
	"Candle":               Candle{},
	"CandlePage":           CandlePage{},
	"Trade":                Trade{},
	"TradePage":            TradePage{},
	"LayoutSummary":        LayoutSummary{},
	"LayoutPage":           LayoutPage{},
	"Layout":               Layout{},
	"Chart":                Chart{},
	"ChartUpdate":          ChartUpdate{},
	"ChartScaling":         ChartScaling{},
	"ChartScalingUpdate":   ChartScalingUpdate{},
	"View":                 View{},
	"ViewList":             ViewList{},
	"ViewRange":            ViewRange{},
	"DrawingTool":          DrawingTool{},
	"DrawingToolConstant":  DrawingToolConstant{},
	"DrawingToolList":      DrawingToolList{},
	"Point":                Point{},
	"Drawing":              Drawing{},
	"DrawingCreate":        DrawingCreate{},
	"DrawingUpdate":        DrawingUpdate{},
	"DrawingPage":          DrawingPage{},
	"RealtimeToken":        RealtimeToken{},
	"TradingAccount":       TradingAccount{},
	"TradingAccountCreate": TradingAccountCreate{},
	"TradingAccountList":   TradingAccountList{},
	"TradingBalance":       TradingBalance{},
	"PositionExit":         PositionExit{},
	"Position":             Position{},
	"PositionList":         PositionList{},
	"PositionUpdate":       PositionUpdate{},
	"OrderSide":            OrderSide(""),
	"TimeInForce":          TimeInForce(""),
	"Leverage":             0,
	"Order":                Order{},
	"OrderCreate":          OrderCreate{},
	"OrderUpdate":          OrderUpdate{},
	"OrderPlacement":       OrderPlacement{},
	"OrderPage":            OrderPage{},
	"CancelledOrders":      CancelledOrders{},
	"Fill":                 Fill{},
	"FillPage":             FillPage{},
	"OrderRejectReason":    OrderRejectReason(""),
	"DocBook":              DocBook(""),
	"DocPath":              "",
	"DocHit":               DocHit{},
	"DocHitList":           DocHitList{},
	"DocPage":              DocPage{},
	"ScriptCheckRequest":   ScriptCheckRequest{},
	"ScriptCheck":          ScriptCheck{},
	"ScriptDiagnostic":     ScriptDiagnostic{},
	"ScriptSummary":        ScriptSummary{},
	"ScriptPage":           ScriptPage{},
	"Script":               Script{},
	"ScriptInput":          ScriptInput{},
	"ScriptCreate":         ScriptCreate{},
	"ScriptUpdate":         ScriptUpdate{},
	"Indicator":            Indicator{},
	"IndicatorPage":        IndicatorPage{},
	"ChartIndicator":       ChartIndicator{},
	"ChartIndicatorList":   ChartIndicatorList{},
	"ChartIndicatorCreate": ChartIndicatorCreate{},
	"IndicatorOutput":      IndicatorOutput{},
	"IndicatorPlot":        IndicatorPlot{},
	"IndicatorLog":         IndicatorLog{},
}

// asyncAPITypes maps the component schemas of spec/asyncapi.yaml to their
// Go counterparts. Envelopes go through the realtime decoders (see
// envelopeDecoders), the other schemas through encoding/json.
var asyncAPITypes = map[string]any{
	"Version":          0,
	"Origin":           Origin{},
	"AccountEventBase": AccountEvent{},
	"TradingEventBase": TradingEvent{},
}

// envelopeDecoders decodes an envelope fixture the way a subscription does
// and returns the event to re-encode.
var envelopeDecoders = map[string]func([]byte) (string, any, bool, error){
	"QuoteEnvelope":                 decodeFor(decodeQuote),
	"CandleEnvelope":                decodeFor(decodeCandle),
	"TradesEnvelope":                decodeFor(decodeTrades),
	"LayoutEnvelope":                decodeFor(decodeLayoutEvent),
	"LayoutDeletedEnvelope":         decodeFor(decodeLayoutEvent),
	"DrawingEnvelope":               decodeFor(decodeDrawingEvent),
	"DrawingDeletedEnvelope":        decodeFor(decodeDrawingEvent),
	"DrawingsClearedEnvelope":       decodeFor(decodeDrawingEvent),
	"OrderEnvelope":                 decodeFor(decodeOrderEvent),
	"FillEnvelope":                  decodeFor(decodeFillEvent),
	"PositionsEnvelope":             decodeFor(decodePositionEvent),
	"PositionClosedEnvelope":        decodeFor(decodePositionEvent),
	"MarginWarningEnvelope":         decodeFor(decodePositionEvent),
	"BalanceEnvelope":               decodeFor(decodeTradingAccountEvent),
	"TradingAccountEnvelope":        decodeFor(decodeTradingAccountEvent),
	"TradingAccountDeletedEnvelope": decodeFor(decodeTradingAccountEvent),
}

func decodeFor[E any](d eventDecoder[E]) func([]byte) (string, any, bool, error) {
	return func(raw []byte) (string, any, bool, error) {
		var env envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return "", nil, false, err
		}
		ev, ok, err := decodeEnvelope(raw, d)
		return env.Type, ev, ok, err
	}
}

func loadContract(t *testing.T) *mockapi.Contract {
	t.Helper()
	c, err := mockapi.LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSchemasHaveGoTypes(t *testing.T) {
	c := loadContract(t)
	check := func(doc string, names []string, known func(string) bool, all []string) {
		for _, n := range names {
			if !known(n) {
				t.Errorf("%s schema %s has no Go type", doc, n)
			}
		}
		for _, n := range all {
			if !slices.Contains(names, n) {
				t.Errorf("Go type registered for %s schema %s, which the spec does not have", doc, n)
			}
		}
	}
	check("openapi", c.SchemaNames(mockapi.OpenAPIURL), func(n string) bool { _, ok := openAPITypes[n]; return ok }, keys(openAPITypes))
	asyncNames := c.SchemaNames(mockapi.AsyncAPIURL)
	check("asyncapi", asyncNames, func(n string) bool {
		_, ok1 := asyncAPITypes[n]
		_, ok2 := envelopeDecoders[n]
		return ok1 || ok2
	}, append(keys(asyncAPITypes), keys(envelopeDecoders)...))
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestFixturesRoundTrip decodes every fixture into its Go type, encodes it
// again and validates the result against the schema.
func TestFixturesRoundTrip(t *testing.T) {
	c := loadContract(t)
	run := func(doc, name string, roundTrip func(t *testing.T, raw []byte) []byte) {
		t.Run(name, func(t *testing.T) {
			fixtures, err := mockapi.Fixtures(name)
			if err != nil {
				t.Fatal(err)
			}
			if len(fixtures) == 0 {
				t.Fatalf("no fixture spec/fixtures/%s.json", name)
			}
			loc := mockapi.SchemaURL(doc, name)
			for file, raw := range fixtures {
				if err := c.Validate(loc, raw); err != nil {
					t.Fatalf("%s does not match its schema: %v", file, err)
				}
				out := roundTrip(t, raw)
				if err := c.Validate(loc, out); err != nil {
					t.Errorf("%s: re-encoded value does not match the schema: %v\n%s", file, err, out)
				}
			}
		})
	}
	viaType := func(proto any) func(t *testing.T, raw []byte) []byte {
		return func(t *testing.T, raw []byte) []byte {
			ptr := reflect.New(reflect.TypeOf(proto))
			if err := json.Unmarshal(raw, ptr.Interface()); err != nil {
				t.Fatalf("decode: %v", err)
			}
			out, err := json.Marshal(ptr.Elem().Interface())
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			return out
		}
	}
	for name, proto := range openAPITypes {
		run(mockapi.OpenAPIURL, name, viaType(proto))
	}
	for name, proto := range asyncAPITypes {
		run(mockapi.AsyncAPIURL, name, viaType(proto))
	}
	for name, decode := range envelopeDecoders {
		run(mockapi.AsyncAPIURL, name, func(t *testing.T, raw []byte) []byte {
			typ, ev, ok, err := decode(raw)
			if err != nil || !ok {
				t.Fatalf("decode: ok=%v err=%v", ok, err)
			}
			if te, isTyped := ev.(interface{ EventType() string }); isTyped && te.EventType() != typ {
				t.Errorf("decoded %T for type %q", ev, typ)
			}
			data, err := json.Marshal(ev)
			if err != nil {
				t.Fatal(err)
			}
			out, err := json.Marshal(envelope{Type: typ, V: 1, Data: data})
			if err != nil {
				t.Fatal(err)
			}
			return out
		})
	}
}

// exampleSchemas maps each example of components/examples to the schema
// of the response bodies that reference it.
func exampleSchemas(c *mockapi.Contract) map[string]string {
	out := map[string]string{}
	for _, item := range c.OpenAPI["paths"].(map[string]any) {
		for _, op := range item.(map[string]any) {
			responses, _ := op.(map[string]any)["responses"].(map[string]any)
			for _, r := range responses {
				content, _ := r.(map[string]any)["content"].(map[string]any)
				for _, media := range content {
					m := media.(map[string]any)
					schemaRef, _ := m["schema"].(map[string]any)["$ref"].(string)
					examples, _ := m["examples"].(map[string]any)
					for _, ex := range examples {
						ref, _ := ex.(map[string]any)["$ref"].(string)
						if ref != "" && schemaRef != "" {
							out[ref[strings.LastIndex(ref, "/")+1:]] = schemaRef[strings.LastIndex(schemaRef, "/")+1:]
						}
					}
				}
			}
		}
	}
	return out
}

// TestSpecExamplesRoundTrip decodes every example of the OpenAPI document
// (components/examples, by the schema of the responses that use them or
// else the schema they are named after) and every message example of the
// AsyncAPI document through the Go types, and validates the result.
func TestSpecExamplesRoundTrip(t *testing.T) {
	c := loadContract(t)
	examples, _ := c.OpenAPI["components"].(map[string]any)["examples"].(map[string]any)
	if len(examples) == 0 {
		t.Fatal("the OpenAPI document has no components/examples")
	}
	schemaOf := exampleSchemas(c)
	for name, ex := range examples {
		t.Run("openapi/"+name, func(t *testing.T) {
			schema, ok := schemaOf[name]
			if !ok {
				schema = name
			}
			proto, ok := openAPITypes[schema]
			if !ok {
				t.Fatalf("example %s is used by no response and not named after a schema with a Go type", name)
			}
			raw, err := json.Marshal(ex.(map[string]any)["value"])
			if err != nil {
				t.Fatal(err)
			}
			ptr := reflect.New(reflect.TypeOf(proto))
			if err := json.Unmarshal(raw, ptr.Interface()); err != nil {
				t.Fatalf("decode: %v", err)
			}
			out, err := json.Marshal(ptr.Elem().Interface())
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Validate(mockapi.SchemaURL(mockapi.OpenAPIURL, schema), out); err != nil {
				t.Errorf("re-encoded example does not match the schema: %v\n%s", err, out)
			}
		})
	}

	messages := c.AsyncAPI["components"].(map[string]any)["messages"].(map[string]any)
	for name, m := range messages {
		msg := m.(map[string]any)
		ref := msg["payload"].(map[string]any)["$ref"].(string)
		schema := ref[strings.LastIndex(ref, "/")+1:]
		decode, ok := envelopeDecoders[schema]
		if !ok {
			t.Errorf("message %s: payload %s has no decoder", name, schema)
			continue
		}
		exs, _ := msg["examples"].([]any)
		if len(exs) == 0 {
			t.Errorf("message %s has no example", name)
		}
		for i, ex := range exs {
			t.Run(fmt.Sprintf("asyncapi/%s/%d", name, i), func(t *testing.T) {
				raw, err := json.Marshal(ex.(map[string]any)["payload"])
				if err != nil {
					t.Fatal(err)
				}
				typ, ev, ok, err := decode(raw)
				if err != nil || !ok {
					t.Fatalf("decode: ok=%v err=%v", ok, err)
				}
				data, err := json.Marshal(ev)
				if err != nil {
					t.Fatal(err)
				}
				out, err := json.Marshal(envelope{Type: typ, V: 1, Data: data})
				if err != nil {
					t.Fatal(err)
				}
				if err := c.Validate(mockapi.SchemaURL(mockapi.AsyncAPIURL, schema), out); err != nil {
					t.Errorf("re-encoded example does not match the schema: %v\n%s", err, out)
				}
			})
		}
	}
}

// TestUnknownEventTypesAreSkipped: clients must ignore event types they do
// not know.
func TestUnknownEventTypesAreSkipped(t *testing.T) {
	raw := []byte(`{"type":"drawing.archived","v":1,"data":{"drawing_id":"x"}}`)
	if _, ok, err := decodeEnvelope(raw, decodeDrawingEvent); ok || err != nil {
		t.Fatalf("ok=%v err=%v, want skipped", ok, err)
	}
	if _, ok, err := decodeEnvelope(raw, decodeQuote); ok || err != nil {
		t.Fatalf("ok=%v err=%v, want skipped", ok, err)
	}
}

func TestSpecVersion(t *testing.T) {
	for _, line := range strings.Split(spec.Version, "\n") {
		if v, ok := strings.CutPrefix(line, "openapi: "); ok && v != SpecVersion {
			t.Errorf("spec/VERSION openapi %s, SpecVersion %s", v, SpecVersion)
		}
		if v, ok := strings.CutPrefix(line, "asyncapi: "); ok && v != SpecVersion {
			t.Errorf("spec/VERSION asyncapi %s, SpecVersion %s", v, SpecVersion)
		}
	}
	if !bytes.Contains(spec.OpenAPI, []byte("version: "+SpecVersion)) {
		t.Errorf("spec/openapi.yaml is not version %s", SpecVersion)
	}
}

// operationCalls calls every operation of the spec through the client.
// TestEveryOperationHasAMethod fails when the spec has an operationId that
// is missing here.
var operationCalls = map[string]func(ctx context.Context, c *Client) error{
	"getMe": func(ctx context.Context, c *Client) error { _, err := c.Me.Get(ctx); return err },
	"listMarkets": func(ctx context.Context, c *Client) error {
		_, err := c.Markets.List(ctx, &ListMarketsParams{AssetType: "crypto", Query: "btc", Limit: 10})
		return err
	},
	"getMarket": func(ctx context.Context, c *Client) error { _, err := c.Markets.Get(ctx, "btcusdt"); return err },
	"listQuotes": func(ctx context.Context, c *Client) error {
		_, err := c.Markets.Quotes(ctx, []string{"btcusdt", "eurusd"})
		return err
	},
	"listCandles": func(ctx context.Context, c *Client) error {
		_, err := c.Markets.Candles(ctx, "btcusdt", &ListCandlesParams{Timeframe: "1h", Limit: 100})
		return err
	},
	"listTrades": func(ctx context.Context, c *Client) error {
		_, err := c.Markets.Trades(ctx, "btcusdt", &ListTradesParams{Limit: 10})
		return err
	},
	"listLayouts": func(ctx context.Context, c *Client) error { _, err := c.Layouts.List(ctx, nil); return err },
	"getLayout":   func(ctx context.Context, c *Client) error { _, err := c.Layouts.Get(ctx, testLayoutID); return err },
	"getChart": func(ctx context.Context, c *Client) error {
		_, err := c.Layouts.Charts.Get(ctx, testLayoutID, "c1")
		return err
	},
	"updateChart": func(ctx context.Context, c *Client) error {
		_, err := c.Layouts.Charts.Update(ctx, testLayoutID, "c1", ChartUpdate{Timeframe: Ptr(Timeframe("4h"))})
		return err
	},
	"listViews": func(ctx context.Context, c *Client) error { _, err := c.Views.List(ctx); return err },
	"getView":   func(ctx context.Context, c *Client) error { _, err := c.Views.Get(ctx, ViewCurrent); return err },
	"addViewIndicator": func(ctx context.Context, c *Client) error {
		_, err := c.Views.AddIndicator(ctx, ViewCurrent, ChartIndicatorCreate{ScriptID: testScriptID})
		return err
	},
	"listIndicators": func(ctx context.Context, c *Client) error {
		_, err := c.Indicators.List(ctx, &ListIndicatorsParams{Query: "vwap"})
		return err
	},
	"setChartView": func(ctx context.Context, c *Client) error {
		_, err := c.Views.SetRange(ctx, ViewCurrent, ViewRange{Span: Ptr("2W")})
		return err
	},
	"listDrawingTools": func(ctx context.Context, c *Client) error { _, err := c.DrawingTools.List(ctx); return err },
	"listDrawings": func(ctx context.Context, c *Client) error {
		_, err := c.Drawings.List(ctx, testLayoutID, &ListDrawingsParams{Market: "btcusdt", Timeframe: "1h"})
		return err
	},
	"createDrawing": func(ctx context.Context, c *Client) error {
		_, err := c.Drawings.Create(ctx, testLayoutID, testDrawingCreate())
		return err
	},
	"getDrawing": func(ctx context.Context, c *Client) error { _, err := c.Drawings.Get(ctx, testDrawingID); return err },
	"updateDrawing": func(ctx context.Context, c *Client) error {
		_, err := c.Drawings.Update(ctx, testDrawingID, DrawingUpdate{Hidden: Ptr(true)})
		return err
	},
	"deleteDrawing":       func(ctx context.Context, c *Client) error { return c.Drawings.Delete(ctx, testDrawingID) },
	"createRealtimeToken": func(ctx context.Context, c *Client) error { _, err := c.Realtime.CreateToken(ctx); return err },

	"listTradingAccounts": func(ctx context.Context, c *Client) error { _, err := c.Trading.Accounts.List(ctx); return err },
	"createTradingAccount": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Accounts.Create(ctx, TradingAccountCreate{Name: "Breakout plan", MarketType: MarketTypeFutures})
		return err
	},
	"getTradingAccount": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Accounts.Get(ctx, testAccountID)
		return err
	},
	"deleteTradingAccount": func(ctx context.Context, c *Client) error { return c.Trading.Accounts.Delete(ctx, testAccountID) },
	"resetTradingAccount": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Accounts.Reset(ctx, testAccountID)
		return err
	},
	"getTradingBalance": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Accounts.Balance(ctx, testAccountID)
		return err
	},
	"listPositions": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Positions.List(ctx, testAccountID)
		return err
	},
	"getPosition": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Positions.Get(ctx, testAccountID, "btcusdt")
		return err
	},
	"updatePosition": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Positions.Update(ctx, testAccountID, "btcusdt", PositionUpdate{StopLossPrice: Ptr(99500.0), RemoveTakeProfit: true})
		return err
	},
	"closePosition": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Positions.Close(ctx, testAccountID, "btcusdt")
		return err
	},
	"listOrders": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Orders.List(ctx, testAccountID, &ListOrdersParams{State: OrdersClosed, Market: "btcusdt", Limit: 20})
		return err
	},
	"placeOrder": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Orders.Place(ctx, testAccountID, OrderCreate{Market: "btcusdt", Side: Buy, Type: OrderTypeLimit, Quantity: 0.05, Price: Ptr(101000.0), Leverage: 10})
		return err
	},
	"getOrder": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Orders.Get(ctx, testAccountID, testOrderID)
		return err
	},
	"modifyOrder": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Orders.Modify(ctx, testAccountID, testOrderID, OrderUpdate{Price: Ptr(100500.0)})
		return err
	},
	"cancelOrder": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Orders.Cancel(ctx, testAccountID, testOrderID)
		return err
	},
	"listFills": func(ctx context.Context, c *Client) error {
		_, err := c.Trading.Fills.List(ctx, testAccountID, &ListFillsParams{Market: "btcusdt", Realized: true, Limit: 20})
		return err
	},
	"searchDocs": func(ctx context.Context, c *Client) error {
		_, err := c.Docs.Search(ctx, "relative strength index", &SearchDocsParams{Book: DocBookTScript, Language: "en", Limit: 5})
		return err
	},
	"getDoc": func(ctx context.Context, c *Client) error {
		_, err := c.Docs.Get(ctx, DocBookTScript, &GetDocParams{Path: "reference/ta", Language: "nl"})
		return err
	},
	"listScripts": func(ctx context.Context, c *Client) error {
		_, err := c.Scripts.List(ctx, &ListParams{Limit: 20})
		return err
	},
	"getScript": func(ctx context.Context, c *Client) error {
		_, err := c.Scripts.Get(ctx, testScriptID)
		return err
	},
	"createScript": func(ctx context.Context, c *Client) error {
		_, err := c.Scripts.Create(ctx, ScriptCreate{Name: "RSI", Source: "//@version=6\nindicator(\"RSI\")\nplot(close)\n"})
		return err
	},
	"updateScript": func(ctx context.Context, c *Client) error {
		_, err := c.Scripts.Update(ctx, testScriptID, ScriptUpdate{Name: Ptr("RSI 70/30")})
		return err
	},
	"listChartIndicators": func(ctx context.Context, c *Client) error {
		_, err := c.Layouts.Charts.Indicators.List(ctx, testLayoutID, "c1")
		return err
	},
	"addIndicator": func(ctx context.Context, c *Client) error {
		_, err := c.Layouts.Charts.Indicators.Add(ctx, testLayoutID, "c1", ChartIndicatorCreate{ScriptID: testScriptID, Inputs: map[string]any{"input_0": 21}})
		return err
	},
	"removeIndicator": func(ctx context.Context, c *Client) error {
		return c.Layouts.Charts.Indicators.Remove(ctx, testLayoutID, "c1", testIndicatorID)
	},
	"getIndicatorOutput": func(ctx context.Context, c *Client) error {
		_, err := c.Layouts.Charts.Indicators.Output(ctx, testLayoutID, "c1", testIndicatorID, &IndicatorOutputParams{Bars: 10})
		return err
	},
	"checkScript": func(ctx context.Context, c *Client) error {
		_, err := c.Scripts.Check(ctx, "//@version=6\nindicator(\"RSI\")\nplot(ta.rsi(close, 14))\n")
		return err
	},
}

func TestEveryOperationHasAMethod(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	var specIDs []string
	for _, op := range srv.Contract.Operations {
		specIDs = append(specIDs, op.ID)
		call, ok := operationCalls[op.ID]
		if !ok {
			t.Errorf("operation %s has no client method", op.ID)
			continue
		}
		t.Run(op.ID, func(t *testing.T) {
			if err := call(context.Background(), c); err != nil {
				t.Fatalf("call failed: %v", err)
			}
			if n := len(srv.Requests(op.ID)); n != 1 {
				t.Fatalf("%d requests for %s, want 1", n, op.ID)
			}
		})
	}
	for id := range operationCalls {
		if !slices.Contains(specIDs, id) {
			t.Errorf("method registered for %s, which the spec does not have", id)
		}
	}
}

// TestProblemCodesClassified checks that every problem code of the spec
// maps to a typed error.
func TestProblemCodesClassified(t *testing.T) {
	c := loadContract(t)
	enum := c.OpenAPI["components"].(map[string]any)["schemas"].(map[string]any)["ProblemCode"].(map[string]any)["enum"].([]any)
	for _, v := range enum {
		code := ProblemCode(v.(string))
		err := classify(&APIError{Status: 400, Code: code, Header: map[string][]string{}})
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Errorf("%s: %T does not unwrap to *APIError", code, err)
		}
		if _, generic := err.(*APIError); generic {
			t.Errorf("code %s has no typed error", code)
		}
	}
}
