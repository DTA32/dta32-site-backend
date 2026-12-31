package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"

	"github.com/dta32/dta32-site-backend/client"
	"github.com/dta32/dta32-site-backend/repository"
)

// ImageStore copies platform images to R2, so the site serves them from its own domain.
type ImageStore struct {
	r2        *client.R2 // nil = not configured: rows are saved without images
	publicURL string     // what the bucket is served as, e.g. https://static.dta32.my.id
}

func NewImageStore(r2 *client.R2, publicURL string) *ImageStore {
	return &ImageStore{r2: r2, publicURL: publicURL}
}

// Keep returns our copy of source, uploading it only when stored was made from another URL. An
// image never fails its row: on an error the old copy stays and the next sync tries again.
func (s *ImageStore) Keep(ctx context.Context, dir, id, source string, stored repository.StoredImage) repository.StoredImage {
	if source == "" {
		return repository.StoredImage{}
	}
	if s.r2 == nil || (stored.URL != "" && stored.Source == source) {
		return stored
	}
	body, contentType, ext, err := client.Image(ctx, source)
	if err == nil {
		// The hash gives a changed image a new URL, since the old one is cached for good.
		sum := sha256.Sum256([]byte(source))
		key := "covers/" + dir + "/" + id + "-" + hex.EncodeToString(sum[:4]) + ext
		if err = s.r2.Put(ctx, key, contentType, body); err == nil {
			return repository.StoredImage{URL: s.publicURL + "/" + key, Source: source}
		}
	}
	slog.Warn("image not copied, will retry on the next sync", "dir", dir, "id", id, "err", err)
	return stored
}
