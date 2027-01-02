package importer

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadLetterboxd(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "watched.csv", "Date,Name,Year,Letterboxd URI\n2026-12-06,\"Me, Myself & Irene\",2000,https://boxd.it/a\n2026-12-06,Untitled,,https://boxd.it/b\n")
	write(t, dir, "ratings.csv", "Date,Name,Year,Letterboxd URI,Rating\n2026-12-06,\"Me, Myself & Irene\",2000,https://boxd.it/a,3.5\n")
	films, err := ReadLetterboxd(dir)
	if err != nil || len(films) != 2 {
		t.Fatalf("%d films, %v", len(films), err)
	}
	if f := films[0]; f.Title != "Me, Myself & Irene" || *f.Year != 2000 || *f.Rating != 3.5 || f.Link != "https://boxd.it/a" {
		t.Errorf("got %+v", f)
	}
	if f := films[1]; f.Year != nil || f.Rating != nil {
		t.Errorf("got %+v", f)
	}
}

func TestReadTweets(t *testing.T) {
	p := write(t, t.TempDir(), "tweets.js", `window.YTD.tweets.part0 = [
{"tweet":{"id_str":"1","full_text":"look https://t.co/a https://t.co/b","created_at":"Wed Oct 10 20:19:24 +0000 2018","entities":{"urls":[{"url":"https://t.co/a","expanded_url":"https://dta32.my.id"}],"media":[{"url":"https://t.co/b","expanded_url":"https://twitter.com/x/status/1/photo/1","media_url_https":"https://pbs.twimg.com/media/a.jpg"}]}}},
{"tweet":{"id_str":"2","full_text":"RT @someone: hi","created_at":"Wed Oct 10 20:19:24 +0000 2018"}},
{"tweet":{"id_str":"3","full_text":"@someone hi","in_reply_to_status_id_str":"9","created_at":"Wed Oct 10 20:19:24 +0000 2018"}}]`)
	tweets, err := ReadTweets(p)
	if err != nil || len(tweets) != 1 {
		t.Fatalf("%d tweets, %v", len(tweets), err)
	}
	if tw := tweets[0]; tw.ID != "1" || tw.Text != "look https://dta32.my.id " || tw.Date.Year() != 2018 || tw.Image != "https://pbs.twimg.com/media/a.jpg" {
		t.Errorf("got %+v", tw)
	}
}
