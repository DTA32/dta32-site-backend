package model

// Photo is one item of GET /v3/photos.
type Photo struct {
	ID      string `json:"id"`
	Image   string `json:"image"`
	Caption string `json:"caption"`
	TakenOn *Date  `json:"taken_on"`
}
