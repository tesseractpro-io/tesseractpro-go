package tesseractpro

import (
	"context"
	"iter"
	"net/url"
	"strconv"
)

// paginate walks the pages fetch returns, starting at cursor, and yields
// their items. It stops at the last page, at the first error (yielded with
// the zero item) or when the caller stops ranging.
func paginate[T any](ctx context.Context, cursor string, fetch func(ctx context.Context, cursor string) ([]T, *string, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for {
			items, next, err := fetch(ctx, cursor)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}
			if next == nil || *next == "" {
				return
			}
			cursor = *next
		}
	}
}

// pageQuery adds limit and cursor to q.
func pageQuery(q url.Values, limit int, cursor string) url.Values {
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	return q
}
