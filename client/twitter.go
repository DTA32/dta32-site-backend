package client

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	twitterscraper "github.com/imperatrona/twitter-scraper"

	"github.com/dta32/dta32-site-backend/model"
)

// Tweets reads a user's latest n tweets, without replies and retweets, through X's web API. It
// needs the auth_token and ct0 cookies of a logged-in account (any account): without a login X
// only returns "highlights", which is an empty list for most users.
func Tweets(ctx context.Context, user, authToken, csrf string, n int) ([]model.SyncedArticle, error) {
	s := twitterscraper.New()
	s.SetAuthToken(twitterscraper.AuthToken{Token: authToken, CSRFToken: csrf})
	s.IsLoggedIn() // also switches the scraper from guest to logged-in requests

	userID, err := s.GetUserIDByScreenName(user)
	if err != nil {
		return nil, twitterErr(err)
	}
	found := map[string]model.SyncedArticle{}
	cursor := ""
	// Replies and retweets take up places on a page, so read on, but not forever.
	for page := 0; page < 5 && len(found) <= n; page++ { // <=: a pinned tweet may be an old one
		if page > 0 {
			if err := pause(ctx, 3*time.Second); err != nil {
				return nil, err
			}
		}
		tweets, next, err := s.FetchTweetsByUserID(userID, 20, cursor)
		if err != nil {
			return nil, twitterErr(err)
		}
		for _, t := range tweets {
			if t.IsReply || t.IsRetweet || !strings.EqualFold(t.Username, user) {
				continue
			}
			if a, ok := TweetArticle(user, t.ID, t.Text, t.TimeParsed); ok {
				found[t.ID] = a
			}
		}
		if len(tweets) == 0 || next == "" || next == cursor {
			break
		}
		cursor = next
	}
	if len(found) == 0 {
		return nil, errors.New("x.com returned no tweets; the cookies may have expired")
	}
	latest := make([]model.SyncedArticle, 0, len(found))
	for _, a := range found {
		latest = append(latest, a)
	}
	slices.SortFunc(latest, func(a, b model.SyncedArticle) int { return b.Date.Compare(a.Date) })
	return latest[:min(n, len(latest))], nil
}

// twitterErr shortens the library's errors, which carry the whole response body.
func twitterErr(err error) error {
	msg := err.Error()
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	return fmt.Errorf("x.com: %s", msg)
}

// attachedMedia is the link X appends to a tweet's text for its photo or video.
var attachedMedia = regexp.MustCompile(`https?://(?:(?:x|twitter)\.com/\w+/status/\d+/(?:photo|video)/\d+|pbs\.twimg\.com/\S+|video\.twimg\.com/\S+)`)

// TweetArticle makes a blog row from a tweet whose links are already expanded. It reports false
// for a tweet with no words, only media.
func TweetArticle(user, id, text string, date time.Time) (model.SyncedArticle, bool) {
	text = strings.TrimSpace(html.UnescapeString(attachedMedia.ReplaceAllString(text, "")))
	return model.SyncedArticle{
		Source:     model.SourceTwitter,
		ExternalID: id,
		Category:   "Twitter",
		Content:    text,
		URL:        "https://x.com/" + user + "/status/" + id,
		Date:       date,
	}, text != ""
}
