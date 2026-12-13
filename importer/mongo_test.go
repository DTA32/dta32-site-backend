package importer

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadSite(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Relaxed EJSON lines, canonical $date, and a --jsonArray file.
	write("article", `{"_id":{"$oid":"65e0a4d6f85972d9df727eee"},"category":"Example","title":"Hello World","content":"Hi","date_created":{"$date":"2024-02-29T00:00:00Z"},"image":"x.jpg","active":true,"slug":"hello-world"}
{"_id":{"$oid":"65e0a4d6f85972d9df727eef"},"category":"C","title":"T","content":"c","date_created":{"$date":{"$numberLong":"1709164800000"}},"image":"","active":false,"slug":"second"}
`)
	write("blog_category", `[{"_id":{"$oid":"68dd6d42354beb77c4f4e1f7"},"name":"Example","description":"d"}]`)
	write("contact", `{"_id":{"$oid":"659d914b74f1ed216dffb3a0"},"icon":"github","platform":"GitHub","username":"b","link":"l2","active":false}
{"_id":{"$oid":"659d914b74f1ed216dffb39f"},"icon":"google","platform":"Email","username":"a","link":"l1","active":true}`)
	write("quote", "")
	write("message", `{"_id":{"$oid":"661d29eeecd3471e28f8719c"},"content":"Example","email":"lorem@ipsum.com","name":"First"}`)

	d, err := ReadSite(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Articles) != 2 || len(d.Categories) != 1 || len(d.Contacts) != 2 || len(d.Quotes) != 0 || len(d.Messages) != 1 {
		t.Fatalf("counts: %s", d)
	}
	want := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	if !d.Articles[0].DateCreated.Equal(want) || !d.Articles[1].DateCreated.Equal(want) {
		t.Fatalf("dates: %v %v", d.Articles[0].DateCreated, d.Articles[1].DateCreated)
	}
	if d.Contacts[0].Platform != "Email" {
		t.Fatal("contacts not in ObjectId order")
	}
	// 0x661d29ee = 1713187310 = 2024-04-15T13:21:50Z
	if got := d.Messages[0].CreatedAt; !got.Equal(time.Unix(0x661d29ee, 0)) {
		t.Fatalf("message time %v", got)
	}

	os.Remove(filepath.Join(dir, "quote.json"))
	if _, err := ReadSite(dir); err == nil {
		t.Fatal("missing collection file must be an error")
	}
}
