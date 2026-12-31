package model

// Goodreads shelves (books.shelf).
const (
	ShelfReading = "currently-reading"
	ShelfRead    = "read"
	ShelfToRead  = "to-read"
)

// Book is one item of GET /v3/books.
type Book struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Cover  string `json:"cover"`
	Shelf  string `json:"shelf"`
	Rating *int   `json:"rating"` // 1-5; null when not rated
	Review string `json:"review"`
	URL    string `json:"url"`
}

// SyncedBook is a book fetched from Goodreads. Position is its place on the shelf.
type SyncedBook struct {
	ExternalID  string
	Title       string
	Author      string
	Shelf       string
	Rating      *int
	Review      string
	URL         string
	ImageSource string
	Position    int
}
