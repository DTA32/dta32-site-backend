package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// R2 uploads to one Cloudflare R2 bucket through its S3 API.
type R2 struct {
	Endpoint  string // https://<account id>.r2.cloudflarestorage.com
	Bucket    string
	AccessKey string
	SecretKey string
}

// Put uploads an object. Keys carry a hash of their source, so they can be cached forever.
func (r *R2) Put(ctx context.Context, key, contentType string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, r.Endpoint+"/"+r.Bucket+"/"+key, bytes.NewReader(body))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	req.Header.Set("X-Amz-Content-Sha256", hash)
	creds := aws.Credentials{AccessKeyID: r.AccessKey, SecretAccessKey: r.SecretKey}
	if err := v4.NewSigner().SignHTTP(ctx, creds, req, hash, "s3", "auto", time.Now()); err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("r2 put %s: %s %s", key, resp.Status, msg)
	}
	return nil
}

var imageExt = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/avif": ".avif",
}

// Image downloads an image and returns it with its content type and file extension.
func Image(ctx context.Context, url string) (body []byte, contentType, ext string, err error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, "", "", fmt.Errorf("not an https image: %q", url)
	}
	resp, err := get(ctx, url, nil)
	if err != nil {
		return nil, "", "", err
	}
	contentType, _, _ = mime.ParseMediaType(resp.ContentType)
	ext, ok := imageExt[contentType]
	if !ok {
		return nil, "", "", fmt.Errorf("GET %s: %q is not an image we keep", url, resp.ContentType)
	}
	return resp.Body, contentType, ext, nil
}
