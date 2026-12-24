package inventory

import (
	"net/http"
	"time"

	_ "inventory_management/docs"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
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
	// Loading the documentation and its assets should not consume the API burst.
	swaggerUI := ginSwagger.WrapHandler(swaggerFiles.NewHandler())
	serveDocs := func(c *gin.Context) {
		if path := c.Param("any"); path == "" || path == "/" {
			c.Redirect(http.StatusFound, "/swagger/index.html")
			return
		}
		swaggerUI(c)
	}
	router.GET("/swagger", serveDocs)
	router.GET("/swagger/*any", serveDocs)

	router.Use(newIPLimiter(time.Now).middleware)
	router.NoRoute(func(c *gin.Context) {
		jsonError(c, http.StatusNotFound, "Route not found")
	})
	router.NoMethod(func(c *gin.Context) {
		jsonError(c, http.StatusMethodNotAllowed, "Method not allowed")
	})

	h := handler{db: db, cache: newReadCache(time.Now)}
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
