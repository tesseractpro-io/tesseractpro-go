package tesseractpro

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
)

// DocsService searches and reads the Tesseract Pro documentation: the user
// manual, the TScript handbook and the API documentation, in the user's
// language where a page is translated. Any scope.
type DocsService struct{ client *Client }

// SearchDocsParams narrows a documentation search. The zero value searches
// every book in the user's app language.
type SearchDocsParams struct {
	// Book searches one book; empty for every book.
	Book DocBook
	// Language reads the pages in a language such as "nl" or "pt-BR";
	// empty for the user's app language.
	Language string
	// Limit is the number of pages at most (1-50, server default 10).
	Limit int
}

// GetDocParams selects a page of a book.
type GetDocParams struct {
	// Path is the page's path in its book (DocHit.Path); empty for the
	// book's start page.
	Path string
	// Language reads the page in a language such as "nl" or "pt-BR";
	// empty for the user's app language.
	Language string
}

// Search returns the pages that match query, the best first (searchDocs).
func (s *DocsService) Search(ctx context.Context, query string, params *SearchDocsParams, opts ...RequestOption) ([]DocHit, error) {
	q := url.Values{"query": {query}}
	if params != nil {
		if params.Book != "" {
			q.Set("book", string(params.Book))
		}
		if params.Language != "" {
			q.Set("language", params.Language)
		}
		if params.Limit > 0 {
			q.Set("limit", strconv.Itoa(params.Limit))
		}
	}
	out, err := call[DocHitList](ctx, s.client, http.MethodGet, "/docs/search", q, nil, opts)
	if err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Get returns a page of a book as Markdown (getDoc).
func (s *DocsService) Get(ctx context.Context, book DocBook, params *GetDocParams, opts ...RequestOption) (*DocPage, error) {
	q := url.Values{}
	if params != nil {
		if params.Path != "" {
			q.Set("path", params.Path)
		}
		if params.Language != "" {
			q.Set("language", params.Language)
		}
	}
	return call[DocPage](ctx, s.client, http.MethodGet, "/docs/"+pathEscape(string(book))+"/page", q, nil, opts)
}

// ScriptsService works with your TScript scripts. Scopes scripts:read and
// scripts:write.
type ScriptsService struct{ client *Client }

func scriptPath(id string) string { return "/scripts/" + pathEscape(id) }

// List returns a page of your scripts, the most recently changed first
// (listScripts).
func (s *ScriptsService) List(ctx context.Context, params *ListParams, opts ...RequestOption) (*ScriptPage, error) {
	return s.list(ctx, params, cursorOf(params), opts)
}

// ListAll iterates over all your scripts.
func (s *ScriptsService) ListAll(ctx context.Context, params *ListParams, opts ...RequestOption) iter.Seq2[ScriptSummary, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]ScriptSummary, *string, error) {
		page, err := s.list(ctx, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *ScriptsService) list(ctx context.Context, params *ListParams, cursor string, opts []RequestOption) (*ScriptPage, error) {
	return call[ScriptPage](ctx, s.client, http.MethodGet, "/scripts", params.query(cursor), nil, opts)
}

// Get returns one of your scripts with its source and inputs (getScript).
func (s *ScriptsService) Get(ctx context.Context, scriptID string, opts ...RequestOption) (*Script, error) {
	return s.write(ctx, http.MethodGet, scriptPath(scriptID), nil, opts)
}

// Create saves a new script as the script editor does (createScript).
// Scope scripts:write.
func (s *ScriptsService) Create(ctx context.Context, script ScriptCreate, opts ...RequestOption) (*Script, error) {
	return s.write(ctx, http.MethodPost, "/scripts", script, opts)
}

// Update changes the name, description or source of one of your scripts
// (updateScript). Pass WithIfMatch or WithIfMatchResource to apply it only
// while the script is unchanged. Scope scripts:write.
func (s *ScriptsService) Update(ctx context.Context, scriptID string, update ScriptUpdate, opts ...RequestOption) (*Script, error) {
	return s.write(ctx, http.MethodPatch, scriptPath(scriptID), update, opts)
}

func (s *ScriptsService) write(ctx context.Context, method, path string, body any, opts []RequestOption) (*Script, error) {
	var out Script
	resp, err := s.client.do(ctx, method, path, nil, body, &out, opts)
	if err != nil {
		return nil, err
	}
	out.ETag = resp.header.Get("ETag")
	return &out, nil
}

// Check checks a script as the app's script editor does, without running
// or saving it: every error, warning and note with its line and column
// (checkScript).
func (s *ScriptsService) Check(ctx context.Context, source string, opts ...RequestOption) (*ScriptCheck, error) {
	return call[ScriptCheck](ctx, s.client, http.MethodPost, "/scripts/check", nil, ScriptCheckRequest{Source: source}, opts)
}
