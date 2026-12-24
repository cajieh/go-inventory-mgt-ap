package inventory

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func NewRouter(db *gorm.DB) *gin.Engine {
	router := gin.New()
	// The API is served directly. Ignore client-supplied forwarding headers.
	if err := router.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	router.Use(gin.Logger(), gin.CustomRecovery(func(c *gin.Context, _ any) {
		internalError(c)
	}))
	router.Use(newIPLimiter(time.Now).middleware)
	router.NoRoute(func(c *gin.Context) {
		jsonError(c, http.StatusNotFound, "Route not found")
	})
	router.NoMethod(func(c *gin.Context) {
		jsonError(c, http.StatusMethodNotAllowed, "Method not allowed")
	})

	h := handler{db: db}
	v1 := router.Group("/api/v1")
	v1.GET("/inventory", h.list)
	v1.POST("/inventory", h.create)
	v1.GET("/inventory/:id", validateID, h.get)
	v1.PUT("/inventory/:id", validateID, h.update)
	v1.DELETE("/inventory/:id", validateID, h.delete)
	return router
}

func validateID(c *gin.Context) {
	id := c.Param("id")
	if len(id) != 36 || uuid.Validate(id) != nil {
		jsonError(c, http.StatusBadRequest, "Invalid item ID")
	}
}
