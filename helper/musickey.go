package helper

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Keys are what stats group by and what dedupe compares. Raw strings stay untouched in the
// listens table, so these rules can change and be re-applied later.

var (
	spaceRe = regexp.MustCompile(`\s+`)

	// "(feat. X)", "[with X]", "(ft X)", "(featuring X)"
	featParenRe = regexp.MustCompile(`\s*[\(\[](?:feat\.?|ft\.?|featuring|with)\s[^\)\]]*[\)\]]`)
	// trailing " feat. X" without brackets
	featTailRe = regexp.MustCompile(`\s+(?:feat\.?|ft\.?|featuring)\s.*$`)
	// " - Remastered 2011", " - 2011 Remaster", " - Radio Edit", " - Mono Version", " - Single Version"
	versionDashRe = regexp.MustCompile(`\s+-\s+[^-]*\b(?:remaster(?:ed)?|edit|mono|stereo|(?:single|album|radio)\s+version)\b[^-]*$`)
	// "(Remastered 2011)", "(2011 Remaster)", "(Radio Edit)"
	versionParenRe = regexp.MustCompile(`\s*[\(\[][^\)\]]*\b(?:remaster(?:ed)?|radio\s+edit|(?:single|album|radio)\s+version|mono|stereo)\b[^\)\]]*[\)\]]`)
	// ` - From "Movie"` (Spotify) and `(From "Movie")` (Apple Music)
	fromRe = regexp.MustCompile(`\s*(?:-\s+from\s+["“].*$|[\(\[]from\s+["“][^\)\]]*[\)\]])`)

	artistSplitRe = regexp.MustCompile(`\s*(?:,|&|\+|\s+x\s+|\s+(?:feat\.?|ft\.?|featuring|with|and)\s+)\s*`)

	quoteReplacer = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "–", "-", "—", "-")
)

func base(s string) string {
	s = norm.NFKC.String(s)
	s = quoteReplacer.Replace(s)
	s = strings.ToLower(s)
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

// ArtistKey groups spellings of one credit: "LANY" and "Lany" are the same artist.
func ArtistKey(artist string) string { return base(artist) }

// AlbumKey normalises an album name. Remaster/deluxe suffixes are kept: they are different releases.
func AlbumKey(album string) string { return base(album) }

// TitleKey strips featured credits and remaster/edit/"From <movie>" suffixes, but keeps
// Live, Acoustic, Remix and similar, which are different recordings.
func TitleKey(title string) string {
	s := base(title)
	s = featParenRe.ReplaceAllString(s, "")
	s = fromRe.ReplaceAllString(s, "")
	s = versionParenRe.ReplaceAllString(s, "")
	s = versionDashRe.ReplaceAllString(s, "")
	s = featTailRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "" {
		return base(title)
	}
	return s
}

// ArtistSet splits a credit into individual artists, for matching only:
// "MALIQ & D'Essentials & Perunggu" and "MALIQ & D'Essentials" share "maliq".
func ArtistSet(artist string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, p := range artistSplitRe.Split(base(artist), -1) {
		if p = strings.TrimSpace(p); p != "" {
			set[p] = struct{}{}
		}
	}
	return set
}

// ArtistsOverlap reports whether two credits share at least one artist.
func ArtistsOverlap(a, b map[string]struct{}) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
}
