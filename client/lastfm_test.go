package client

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"testing"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

func TestSignExcludesFormatAndSortsKeys(t *testing.T) {
	p := url.Values{"method": {"auth.getToken"}, "api_key": {"k"}, "format": {"json"}}
	// md5("api_keykmethodauth.getTokensecret")
	if got, want := Sign(p, "secret"), md5hex("api_keykmethodauth.getTokensecret"); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestTrackParamsIndexedAndAlbumArtist(t *testing.T) {
	v := trackParams(model.ScrobbleTrack{Artist: "Hindia", Title: "Membasuh", Album: "Menari", AlbumArtist: "Hindia", DurationMs: 245600, PlayedAt: time.Unix(1, 0)}, 3)
	if v.Get("artist[3]") != "Hindia" || v.Get("track[3]") != "Membasuh" || v.Get("album[3]") != "Menari" {
		t.Fatalf("bad params %v", v)
	}
	if v.Has("albumArtist[3]") {
		t.Fatal("albumArtist equal to artist must be omitted")
	}
	if v.Get("duration[3]") != "246" {
		t.Fatalf("duration rounds to seconds, got %s", v.Get("duration[3]"))
	}
}

func TestParseScrobbleOutcomes(t *testing.T) {
	single := `{"scrobbles":{"scrobble":{"ignoredMessage":{"code":"0","#text":""}},"@attr":{"accepted":1,"ignored":0}}}`
	out, err := parseScrobbleOutcomes([]byte(single), 1)
	if err != nil || len(out) != 1 || !out[0].Accepted() {
		t.Fatalf("single: %v %v", out, err)
	}
	many := `{"scrobbles":{"scrobble":[{"ignoredMessage":{"code":"0","#text":""}},{"ignoredMessage":{"code":"1","#text":"Artist was ignored"}}]}}`
	out, err = parseScrobbleOutcomes([]byte(many), 2)
	if err != nil || !out[0].Accepted() || out[1].Accepted() || out[1].IgnoredMessage != "Artist was ignored" {
		t.Fatalf("many: %v %v", out, err)
	}
	if _, err := parseScrobbleOutcomes([]byte(many), 3); err == nil {
		t.Fatal("count mismatch must fail")
	}
}

func TestLastFMErrorClassification(t *testing.T) {
	cases := []struct {
		e         LastFMError
		retry, rv bool
	}{
		{LastFMError{Code: 9}, false, true},
		{LastFMError{Code: 11}, true, false},
		{LastFMError{Code: 29}, true, false},
		{LastFMError{Code: 6}, false, false},
		{LastFMError{Status: 503}, true, false},
		{LastFMError{Status: 400}, false, false},
		{LastFMError{Message: "dial tcp: timeout"}, true, false},
	}
	for _, c := range cases {
		if c.e.Retryable() != c.retry || c.e.InvalidSession() != c.rv {
			t.Errorf("%+v: retry=%v invalid=%v", c.e, c.e.Retryable(), c.e.InvalidSession())
		}
	}
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
