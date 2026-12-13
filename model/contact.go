package model

// Contact keeps dta32-site's v2 response shape (decision D25).
type Contact struct {
	ID       string `json:"id"`
	Active   bool   `json:"active"`
	Icon     string `json:"icon"`
	Link     string `json:"link"`
	Platform string `json:"platform"`
	Username string `json:"username"`
}
