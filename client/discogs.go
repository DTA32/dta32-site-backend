package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

type discogsPage struct {
	Pagination struct {
		Pages int `json:"pages"`
	} `json:"pagination"`
	Releases []struct {
		ID         int64     `json:"id"`
		InstanceID int64     `json:"instance_id"`
		DateAdded  time.Time `json:"date_added"`
		Info       struct {
			Title      string `json:"title"`
			Year       int    `json:"year"`
			CoverImage string `json:"cover_image"`
			Artists    []struct {
				Name string `json:"name"`
				ANV  string `json:"anv"` // the name as printed on this release
				Join string `json:"join"`
			} `json:"artists"`
			Formats []struct {
				Name string `json:"name"`
			} `json:"formats"`
		} `json:"basic_information"`
	} `json:"releases"`
}

// DiscogsVinyls lists the vinyl records in a user's collection. The API needs a personal access
// token even for public collections.
func DiscogsVinyls(ctx context.Context, user, token string) ([]model.SyncedVinyl, error) {
	auth := map[string]string{"Authorization": "Discogs token=" + token}
	vinyls := []model.SyncedVinyl{}
	for page := 1; ; page++ {
		resp, err := get(ctx, fmt.Sprintf(
			"https://api.discogs.com/users/%s/collection/folders/0/releases?per_page=100&sort=added&sort_order=desc&page=%d",
			url.PathEscape(user), page), auth)
		if err != nil {
			return nil, err
		}
		var p discogsPage
		if err := json.Unmarshal(resp.Body, &p); err != nil {
			return nil, fmt.Errorf("discogs collection: %w", err)
		}
		vinyls = append(vinyls, p.vinyls()...)
		if page >= p.Pagination.Pages {
			return vinyls, nil
		}
		if err := pause(ctx, time.Second); err != nil {
			return nil, err
		}
	}
}

// Discogs numbers artists that share a name: "Hindia (2)".
var artistNumber = regexp.MustCompile(` \(\d+\)$`)

func (p discogsPage) vinyls() []model.SyncedVinyl {
	var out []model.SyncedVinyl
	for _, r := range p.Releases {
		vinyl := false
		for _, f := range r.Info.Formats {
			vinyl = vinyl || f.Name == "Vinyl"
		}
		if !vinyl {
			continue
		}
		var artist strings.Builder
		for i, a := range r.Info.Artists {
			name := a.ANV
			if name == "" {
				name = artistNumber.ReplaceAllString(a.Name, "")
			}
			artist.WriteString(name)
			if i < len(r.Info.Artists)-1 {
				if a.Join != "" && a.Join != "," {
					artist.WriteByte(' ')
				}
				artist.WriteString(strings.TrimSpace(a.Join) + " ")
			}
		}
		v := model.SyncedVinyl{
			ExternalID: fmt.Sprint(r.InstanceID),
			Title:      r.Info.Title,
			Artist:     artist.String(),
			URL:        fmt.Sprintf("https://www.discogs.com/release/%d", r.ID),
			AddedAt:    r.DateAdded,
		}
		if r.Info.Year > 0 {
			v.Year = &r.Info.Year
		}
		if !strings.HasSuffix(r.Info.CoverImage, "spacer.gif") { // no cover
			v.ImageSource = r.Info.CoverImage
		}
		out = append(out, v)
	}
	return out
}
