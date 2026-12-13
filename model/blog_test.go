package model

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDateMatchesV2Format(t *testing.T) {
	b, _ := json.Marshal(Date(time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)))
	if string(b) != `"2024-02-29T00:00:00.000Z"` {
		t.Fatal(string(b))
	}
}
