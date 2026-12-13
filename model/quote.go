package model

// Quote is one row of the quotes table. GET /v3/quotes returns only the contents, as v2 did.
type Quote struct {
	ID      int64
	Content string
	Active  bool
}
