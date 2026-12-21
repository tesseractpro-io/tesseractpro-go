package tesseractpro

// DocBook is a book of the documentation.
type DocBook string

const (
	// DocBookManual is the user manual.
	DocBookManual DocBook = "manual"
	// DocBookTScript is the TScript handbook, its reference and cookbook.
	DocBookTScript DocBook = "tscript"
	// DocBookAPI is the API documentation.
	DocBookAPI DocBook = "api"
)

// DocHit is a page that matches a search, at the section that matches best.
type DocHit struct {
	// Book is the page's book.
	Book DocBook `json:"book"`
	// Path is the page's path in its book, as in its app path
	// /docs/<book>/<path>.
	Path string `json:"path"`
	// Language is the language of the text that matched, "en" for the
	// English page.
	Language string `json:"language"`
	// Title is the page's title.
	Title string `json:"title"`
	// Section is the anchor of the section that matches best; nil for the
	// top of the page.
	Section *string `json:"section"`
	// Heading is the heading of that section; nil for the top of the page.
	Heading *string `json:"heading"`
	// URL is where the app shows the page, at that section.
	URL string `json:"url"`
	// Snippet is the section's text around the first word found.
	Snippet string `json:"snippet"`
}

// DocHitList is the pages that match a search.
type DocHitList struct {
	// Data are the pages, the best match first.
	Data []DocHit `json:"data"`
}

// DocPage is a page of the documentation.
type DocPage struct {
	// Book is the page's book.
	Book DocBook `json:"book"`
	// Path is the page's path in its book.
	Path string `json:"path"`
	// Language is the language the page is in, "en" where it has no current
	// translation.
	Language string `json:"language"`
	// Title is the page's title.
	Title string `json:"title"`
	// Lead is the page's first sentence; empty on pages without one.
	Lead string `json:"lead"`
	// URL is where the app shows the page.
	URL string `json:"url"`
	// Markdown is the page's text as Markdown, without its title and lead.
	// Links to other pages are app paths (/docs/<book>/<path>#<section>).
	Markdown string `json:"markdown"`
}

// ScriptCheckRequest is a script to check.
type ScriptCheckRequest struct {
	// Source is the script's TScript source.
	Source string `json:"source"`
}

// ScriptCheck is what checking a script found.
type ScriptCheck struct {
	// OK is true when the script has no errors: it compiles and can be
	// saved and added to a chart.
	OK bool `json:"ok"`
	// Diagnostics are the errors, warnings and notes, in the order the
	// check found them; empty for a clean script.
	Diagnostics []ScriptDiagnostic `json:"diagnostics"`
}

// ScriptDiagnostic is an error, warning or note on a part of a script.
// Lines and columns count from 1; columns in characters.
type ScriptDiagnostic struct {
	// Severity is "error" (the script does not compile), "warning" or
	// "info".
	Severity string `json:"severity"`
	// Line is the line where the part starts.
	Line int `json:"line"`
	// Column is the column where the part starts.
	Column int `json:"column"`
	// EndLine is the line where the part ends.
	EndLine int `json:"end_line"`
	// EndColumn is the column just after the part's last character.
	EndColumn int `json:"end_column"`
	// Message is what is wrong, in English.
	Message string `json:"message"`
}
