package helper

import "testing"

func TestTitleKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Membasuh", "membasuh"},
		{"  Night   Changes ", "night changes"},
		{"luther (with SZA)", "luther"},
		{"Stay (feat. Justin Bieber)", "stay"},
		{"Somebody Else [feat. X]", "somebody else"},
		{"Let It Be - Remastered 2009", "let it be"},
		{"Let It Be - 2009 Remaster", "let it be"},
		{"Here Comes The Sun (Remastered 2019)", "here comes the sun"},
		{"Song - Radio Edit", "song"},
		{"Song - Single Version", "song"},
		{`Lagu - From "Film Bagus"`, "lagu"},
		{`Lagu (From "Film Bagus")`, "lagu"},
		{"always, i’ll care", "always, i'll care"},
		// different recordings stay different
		{"Membasuh - Live", "membasuh - live"},
		{"Somebody Else (Acoustic)", "somebody else (acoustic)"},
		{"Elastic Hearts - Remix", "elastic hearts - remix"},
		// never strip to empty
		{"(feat. Nobody)", "(feat. nobody)"},
	}
	for _, c := range cases {
		if got := TitleKey(c.in); got != c.want {
			t.Errorf("TitleKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestArtistKey(t *testing.T) {
	if ArtistKey("LANY") != ArtistKey("Lany") {
		t.Fatal("LANY and Lany must share a key")
	}
	if got := ArtistKey("  The  1975 "); got != "the 1975" {
		t.Fatalf("got %q", got)
	}
}

func TestArtistsOverlap(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"MALIQ & D'Essentials & Perunggu", "MALIQ & D'Essentials", true},
		{"Kendrick Lamar, SZA", "Kendrick Lamar", true},
		{"Lany", "LANY", true},
		{"Hindia feat. Rara Sekar", "Rara Sekar", true},
		{"Hindia", "Lomba Sihir", false},
		{"Various Artists", "Hindia", false},
	}
	for _, c := range cases {
		if got := ArtistsOverlap(ArtistSet(c.a), ArtistSet(c.b)); got != c.want {
			t.Errorf("overlap(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
