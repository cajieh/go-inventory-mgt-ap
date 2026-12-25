package inventory

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type handler struct {
	db    *gorm.DB
	cache *readCache
}

// Pointers distinguish missing or null fields from explicit zero values.
type itemInput struct {
	Name  string   `json:"name" binding:"required" minLength:"1" example:"Laptop"`
	Stock *int     `json:"stock" binding:"required" minimum:"0" example:"10"`
	Price *float64 `json:"price" binding:"required" minimum:"0" maximum:"9999999999.99" example:"999.99"`
}

func readItem(c *gin.Context) (Item, bool) {
	var input itemInput
	decoder := json.NewDecoder(c.Request.Body)
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		jsonError(c, http.StatusBadRequest, "Invalid JSON body")
		return Item{}, false
	}

	name := strings.TrimSpace(input.Name)
	switch {
	case name == "":
		jsonError(c, http.StatusBadRequest, "Name is required")
	case strings.ContainsRune(name, '\x00'):
		jsonError(c, http.StatusBadRequest, "Name cannot contain null characters")
	case input.Stock == nil || *input.Stock < 0:
		jsonError(c, http.StatusBadRequest, "Stock must be a nonnegative integer")
	case input.Price == nil || *input.Price < 0 || *input.Price > 9_999_999_999.99:
		jsonError(c, http.StatusBadRequest, "Price must be between 0 and 9999999999.99")
	default:
		return Item{Name: name, Stock: *input.Stock, Price: *input.Price}, true
	}
	return Item{}, false
}

func readSort(c *gin.Context) (clause.OrderByColumn, bool) {
	field := c.DefaultQuery("sort_by", "id")
	switch field {
	case "id", "name", "stock", "price":
	default:
		jsonError(c, http.StatusBadRequest, "sort_by must be id, name, stock, or price")
		return clause.OrderByColumn{}, false
	}
	order := strings.ToLower(c.DefaultQuery("order", "asc"))
	if order != "asc" && order != "desc" {
		jsonError(c, http.StatusBadRequest, "order must be asc or desc")
		return clause.OrderByColumn{}, false
	}
	return clause.OrderByColumn{Column: clause.Column{Name: field}, Desc: order == "desc"}, true
}

// @Summary List inventory items
// @Tags Inventory
// @Produce json
// @Param name query string false "Case-insensitive partial name"
// @Param min_stock query int false "Minimum units in stock, inclusive" minimum(0)
// @Param sort_by query string false "Sort field" Enums(id,name,stock,price) default(id)
// @Param order query string false "Sort direction" Enums(asc,desc) default(asc)
// @Param limit query int false "Maximum items to return" minimum(1)
// @Param offset query int false "Items to skip" minimum(0) default(0)
// @Success 200 {array} Item
// @Header 200 {string} X-Cache "HIT or MISS for the in-memory cache"
// @Failure 400 {object} errorResponse "Invalid input"
// @Failure 429 {object} errorResponse "Too many requests"
// @Header 429 {integer} Retry-After "Seconds to wait before retrying"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /inventory [get]
func (h handler) list(c *gin.Context) {
	sort, ok := readSort(c)
	if !ok {
		return
	}
	query := h.db.WithContext(c.Request.Context()).Order(sort)
	if sort.Column.Name != "id" {
		// Break ties consistently across pages.
		query = query.Order("id ASC")
	}

	if raw, ok := c.GetQuery("min_stock"); ok {
		minStock, err := strconv.Atoi(raw)
		if err != nil || minStock < 0 {
			jsonError(c, http.StatusBadRequest, "min_stock must be a nonnegative integer")
			return
		}
		query = query.Where("stock >= ?", minStock)
	}
	if name := strings.TrimSpace(c.Query("name")); name != "" {
		if strings.ContainsRune(name, '\x00') {
			jsonError(c, http.StatusBadRequest, "Name cannot contain null characters")
			return
		}
		// Match literal substrings, including % and _ in product names.
		query = query.Where("strpos(lower(name), lower(?)) > 0", name)
	}

	if raw, ok := c.GetQuery("limit"); ok {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			jsonError(c, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		query = query.Limit(limit)
	}
	if raw, ok := c.GetQuery("offset"); ok {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 {
			jsonError(c, http.StatusBadRequest, "offset must be a nonnegative integer")
			return
		}
		query = query.Offset(offset)
	}

	key := "list?" + c.Request.URL.Query().Encode()
	h.cache.serve(c, key, func() (any, bool) {
		var items []Item
		if err := query.Find(&items).Error; err != nil {
			internalError(c)
			return nil, false
		}
		return items, true
	})
}

// @Summary Get an item by UUID
// @Tags Inventory
// @Produce json
// @Param id path string true "Item UUID" Format(uuid)
// @Success 200 {object} Item
// @Header 200 {string} X-Cache "HIT or MISS for the in-memory cache"
// @Failure 400 {object} errorResponse "Invalid input"
// @Failure 404 {object} errorResponse "Item not found"
// @Failure 429 {object} errorResponse "Too many requests"
// @Header 429 {integer} Retry-After "Seconds to wait before retrying"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /inventory/{id} [get]
func (h handler) get(c *gin.Context) {
	id := strings.ToLower(c.Param("id"))
	h.cache.serve(c, id, func() (any, bool) {
		var item Item
		result := h.db.WithContext(c.Request.Context()).Where("id = ?", id).Find(&item)
		return item, found(c, result)
	})
}

// @Summary Create an item
// @Tags Inventory
// @Accept json
// @Produce json
// @Param item body itemInput true "Supply name, stock and price"
// @Success 201 {object} createdItemResponse
// @Header 201 {string} Location "Path to the created item"
// @Failure 400 {object} errorResponse "Invalid input"
// @Failure 429 {object} errorResponse "Too many requests"
// @Header 429 {integer} Retry-After "Seconds to wait before retrying"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /inventory [post]
func (h handler) create(c *gin.Context) {
	item, ok := readItem(c)
	if !ok {
		return
	}
	if err := h.db.WithContext(c.Request.Context()).Clauses(clause.Returning{}).Create(&item).Error; err != nil {
		internalError(c)
		return
	}
	h.cache.invalidate()
	c.Header("Location", c.FullPath()+"/"+item.ID)
	c.JSON(http.StatusCreated, createdItemResponse{Status: "CREATED", Item: item})
}

// @Summary Replace an item
// @Tags Inventory
// @Accept json
// @Produce json
// @Param id path string true "Item UUID" Format(uuid)
// @Param item body itemInput true "Supply name, stock and price"
// @Success 200 {object} Item
// @Failure 400 {object} errorResponse "Invalid input"
// @Failure 404 {object} errorResponse "Item not found"
// @Failure 429 {object} errorResponse "Too many requests"
// @Header 429 {integer} Retry-After "Seconds to wait before retrying"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /inventory/{id} [put]
func (h handler) update(c *gin.Context) {
	item, ok := readItem(c)
	if !ok {
		return
	}
	item.ID = c.Param("id")
	// Select all writable fields so GORM includes zero stock and price.
	result := h.db.WithContext(c.Request.Context()).Clauses(clause.Returning{}).
		Select("name", "stock", "price").Updates(&item)
	if found(c, result) {
		h.cache.invalidate()
		c.JSON(http.StatusOK, item)
	}
}

// @Summary Delete an item
// @Tags Inventory
// @Produce json
// @Param id path string true "Item UUID" Format(uuid)
// @Success 200 {object} messageResponse
// @Failure 400 {object} errorResponse "Invalid input"
// @Failure 404 {object} errorResponse "Item not found"
// @Failure 429 {object} errorResponse "Too many requests"
// @Header 429 {integer} Retry-After "Seconds to wait before retrying"
// @Failure 500 {object} errorResponse "Internal server error"
// @Router /inventory/{id} [delete]
func (h handler) delete(c *gin.Context) {
	result := h.db.WithContext(c.Request.Context()).Delete(&Item{}, "id = ?", c.Param("id"))
	if found(c, result) {
		h.cache.invalidate()
		c.JSON(http.StatusOK, messageResponse{Message: "Item deleted"})
	}
}

func found(c *gin.Context, result *gorm.DB) bool {
	if result.Error != nil {
		internalError(c)
		return false
	}
	if result.RowsAffected == 0 {
		jsonError(c, http.StatusNotFound, "Item not found")
		return false
	}
	return true
}
