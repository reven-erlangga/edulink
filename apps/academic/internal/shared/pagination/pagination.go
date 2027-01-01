// Package pagination normalizes page/page_size inputs shared by list usecases.
package pagination

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Query is a normalized pagination request.
type Query struct {
	Page     int
	PageSize int
}

// Normalize applies defaults and bounds to raw page/page_size values.
func Normalize(page, pageSize int) Query {
	if page < 1 {
		page = DefaultPage
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return Query{Page: page, PageSize: pageSize}
}

// Offset returns the SQL OFFSET for this query.
func (q Query) Offset() int {
	return (q.Page - 1) * q.PageSize
}
