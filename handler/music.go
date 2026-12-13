package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/service"
)

// MusicHandler serves /v3/music: public reads, Apple Music Presence's writes (WRITE_TOKEN) and
// the iPhone library sync (LIBRARY_SYNC_TOKEN). Tokens are checked by the router's middleware.
type MusicHandler struct{ svc *service.MusicService }

func NewMusicHandler(svc *service.MusicService) *MusicHandler { return &MusicHandler{svc: svc} }

// NowPlaying is GET /v3/music/now-playing.
func (h *MusicHandler) NowPlaying(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=15")
	helper.Respond(c, http.StatusOK, h.svc.NowPlaying(c))
}

// Recent is GET /v3/music/recent?limit=20.
func (h *MusicHandler) Recent(c *gin.Context) {
	limit, ok := helper.IntParam(c, "limit", 20, 1, 100)
	if !ok {
		return
	}
	res, err := h.svc.Recent(c, limit)
	if fail(c, err, "", "internal error") {
		return
	}
	c.Header("Cache-Control", "public, max-age=30")
	helper.Respond(c, http.StatusOK, res)
}

// Top is GET /v3/music/top/{tracks,artists,albums}?period=&limit=10.
func (h *MusicHandler) Top(c *gin.Context) {
	limit, ok := helper.IntParam(c, "limit", 10, 1, 50)
	if !ok {
		return
	}
	res, err := h.svc.Top(c, c.Param("kind"), c.Query("period"), limit)
	if fail(c, err, "want /v3/music/top/tracks, /artists or /albums", "internal error") {
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	helper.Respond(c, http.StatusOK, res)
}

// Overview is GET /v3/music/stats/overview.
func (h *MusicHandler) Overview(c *gin.Context) {
	res, err := h.svc.Overview(c)
	if fail(c, err, "", "internal error") {
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	helper.Respond(c, http.StatusOK, res)
}

// Rewind is GET /v3/music/stats/rewind?year=YYYY (default: this year).
func (h *MusicHandler) Rewind(c *gin.Context) {
	thisYear := h.svc.CurrentYear()
	year, ok := helper.IntParam(c, "year", thisYear, 2000, thisYear)
	if !ok {
		return
	}
	res, err := h.svc.Rewind(c, year)
	if fail(c, err, "", "internal error") {
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	helper.Respond(c, http.StatusOK, res)
}

type scrobbleRequest struct {
	Scrobbles []model.LiveScrobble `json:"scrobbles"`
}

// PostScrobbles is POST /v3/music/scrobbles.
func (h *MusicHandler) PostScrobbles(c *gin.Context) {
	var req scrobbleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	results, err := h.svc.Scrobble(c, req.Scrobbles)
	if fail(c, err, "", "internal error") {
		return
	}
	helper.Respond(c, http.StatusOK, gin.H{"results": results})
}

// PostNowPlaying is POST /v3/music/now-playing.
func (h *MusicHandler) PostNowPlaying(c *gin.Context) {
	var req service.NowPlayingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if fail(c, h.svc.SetNowPlaying(req), "", "internal error") {
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteNowPlaying is DELETE /v3/music/now-playing (pause or stop).
func (h *MusicHandler) DeleteNowPlaying(c *gin.Context) {
	h.svc.ClearNowPlaying()
	c.Status(http.StatusNoContent)
}

// TokenCheck is GET /v3/music/token-check: lets Apple Music Presence's "Test connection" check
// the URL and WRITE_TOKEN without writing anything.
func (h *MusicHandler) TokenCheck(c *gin.Context) {
	helper.Respond(c, http.StatusOK, gin.H{"ok": true})
}

type librarySyncRequest struct {
	Device string            `json:"device"`
	Items  []json.RawMessage `json:"items"`
}

// LibrarySync is POST /v3/music/library-sync (decision D19).
func (h *MusicHandler) LibrarySync(c *gin.Context) {
	var req librarySyncRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	res, err := h.svc.LibrarySync(c, req.Device, req.Items)
	if fail(c, err, "", "internal error") {
		return
	}
	helper.Respond(c, http.StatusOK, res)
}
