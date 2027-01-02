package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// ArchivedTweet is one of the account's own posts in an X archive, links expanded.
type ArchivedTweet struct {
	ID   string
	Text string
	// Image is the first photo, or the preview frame of a video or GIF; "" without media.
	Image string
	Date  time.Time
}

type archiveURL struct {
	URL      string `json:"url"`
	Expanded string `json:"expanded_url"`
	Image    string `json:"media_url_https"` // media only
}

// ReadTweets reads data/tweets.js from an X archive, leaving out replies and retweets. The file is
// a script that assigns a JSON array: window.YTD.tweets.part0 = [ … ].
func ReadTweets(path string) ([]ArchivedTweet, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	start := bytes.IndexByte(raw, '[')
	if start < 0 {
		return nil, fmt.Errorf("%s: no tweet list found", path)
	}
	var rows []struct {
		Tweet struct {
			ID        string `json:"id_str"`
			Text      string `json:"full_text"`
			CreatedAt string `json:"created_at"`
			ReplyTo   string `json:"in_reply_to_status_id_str"`
			ReplyUser string `json:"in_reply_to_user_id_str"` // still set when the original is deleted
			Entities  struct {
				URLs  []archiveURL `json:"urls"`
				Media []archiveURL `json:"media"`
			} `json:"entities"`
		} `json:"tweet"`
	}
	if err := json.Unmarshal(raw[start:], &rows); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var tweets []ArchivedTweet
	for _, r := range rows {
		t := r.Tweet
		// The archive marks a retweet only by its text.
		if t.ReplyTo != "" || t.ReplyUser != "" || strings.HasPrefix(t.Text, "RT @") {
			continue
		}
		date, err := time.Parse(time.RubyDate, t.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("%s: tweet %s: %w", path, t.ID, err)
		}
		text := t.Text
		for _, u := range t.Entities.URLs {
			text = strings.ReplaceAll(text, u.URL, u.Expanded)
		}
		for _, m := range t.Entities.Media {
			text = strings.ReplaceAll(text, m.URL, "")
		}
		tweet := ArchivedTweet{ID: t.ID, Text: text, Date: date}
		if len(t.Entities.Media) > 0 {
			tweet.Image = t.Entities.Media[0].Image
		}
		tweets = append(tweets, tweet)
	}
	return tweets, nil
}
