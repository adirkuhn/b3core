package httpapi

import (
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Sizes of a page.
const (
	defaultPageSize = 50
	maxPageSize     = 100
)

func pageSize(c *gin.Context) (int, bool) { return queryInt(c, "limit", defaultPageSize, maxPageSize) }

func queryInt(c *gin.Context, name string, missing, highest int) (int, bool) {
	text := c.Query(name)
	if text == "" {
		return missing, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > highest {
		invalidParameter(c, name)
		return 0, false
	}
	return n, true
}

// queryOption accepts an empty value or one of the options.
func queryOption(c *gin.Context, name string, options ...string) (string, bool) {
	value := c.Query(name)
	if value != "" && !slices.Contains(options, value) {
		invalidParameter(c, name)
		return "", false
	}
	return value, true
}

// offsetPage reads the cursor and the size of a page that is ordered by
// something other than ID: the cursor is the position of its first item.
func offsetPage(c *gin.Context) (offset, limit int, ok bool) {
	if limit, ok = pageSize(c); !ok {
		return 0, 0, false
	}
	if cursor := c.Query("cursor"); cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 || n > 1_000_000 {
			invalidParameter(c, "cursor")
			return 0, 0, false
		}
		offset = n
	}
	return offset, limit, true
}

// idPage reads the cursor and the size of a page that is ordered by ID.
func idPage(c *gin.Context) (before uuid.NullUUID, limit int, ok bool) {
	if limit, ok = pageSize(c); !ok {
		return before, 0, false
	}
	if cursor := c.Query("cursor"); cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil {
			invalidParameter(c, "cursor")
			return before, 0, false
		}
		before = uuid.NullUUID{UUID: id, Valid: true}
	}
	return before, limit, true
}

// cutPage removes the extra item that shows that another page follows.
func cutPage[T any](items []T, limit int, id func(T) uuid.UUID) (page []T, next string) {
	if len(items) <= limit {
		return items, ""
	}
	return items[:limit], id(items[limit-1]).String()
}

// queryBool accepts true, false or nothing, which is the missing value.
func queryBool(c *gin.Context, name string, missing bool) (bool, bool) {
	switch c.Query(name) {
	case "":
		return missing, true
	case "true":
		return true, true
	case "false":
		return false, true
	}
	invalidParameter(c, name)
	return false, false
}
