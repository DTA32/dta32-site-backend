package helper

import (
	"crypto/subtle"
	"strings"
)

// TokenMatches reports whether an Authorization header carries token, as "Bearer <token>" (our
// clients) or "Token <token>" (ListenBrainz clients). An empty token never matches.
func TokenMatches(header, token string) bool {
	got := header
	for _, scheme := range []string{"Bearer ", "Token "} {
		if len(header) > len(scheme) && strings.EqualFold(header[:len(scheme)], scheme) {
			got = header[len(scheme):]
			break
		}
	}
	return token != "" && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(token)) == 1
}
