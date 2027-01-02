package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/service"
)

// Site GETs are cached for a minute (v2 had none).
const siteCache = "public, max-age=60"

// BlogHandler serves /v3/blog (v2: /api/v2/blog/*).
type BlogHandler struct{ svc *service.BlogService }

func NewBlogHandler(svc *service.BlogService) *BlogHandler { return &BlogHandler{svc: svc} }

// List is GET /v3/blog?page=1&limit=8&category=&source=&preview= (v2: /api/v2/blog/get).
func (h *BlogHandler) List(c *gin.Context) {
	page, ok := helper.IntParam(c, "page", 1, 1, 100000)
	if !ok {
		return
	}
	limit, ok := helper.IntParam(c, "limit", 8, 1, 50)
	if !ok {
		return
	}
	preview, ok := helper.BoolParam(c, "preview")
	if !ok {
		return
	}
	q := model.BlogQuery{Page: page, Limit: limit, Category: c.Query("category")}
	list, err := h.svc.List(c, q, c.Query("source"), preview)
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, list)
}

// Article is GET /v3/blog/:slug (v2: /api/v2/blog/[slug]).
func (h *BlogHandler) Article(c *gin.Context) {
	art, err := h.svc.Article(c, c.Param("slug"))
	if fail(c, err, "Article not found", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, art)
}

// Categories is GET /v3/blog/categories (v2: /api/v2/blog/category).
func (h *BlogHandler) Categories(c *gin.Context) {
	names, err := h.svc.Categories(c)
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, names)
}

// Category is GET /v3/blog/categories/:slug (v2: /api/v2/blog/category/[slug]).
func (h *BlogHandler) Category(c *gin.Context) {
	desc, err := h.svc.CategoryDescription(c, c.Param("slug"))
	if fail(c, err, "Category not found", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, desc)
}
