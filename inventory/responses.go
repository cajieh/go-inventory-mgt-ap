package inventory

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type createdItemResponse struct {
	Status string `json:"status" example:"CREATED"`
	Item
}

type messageResponse struct {
	Message string `json:"message" example:"Item deleted"`
}

type errorResponse struct {
	Code  int    `json:"code"`
	Error string `json:"error"`
}

func jsonError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, errorResponse{Code: status, Error: message})
}

func internalError(c *gin.Context) {
	jsonError(c, http.StatusInternalServerError, "Internal server error")
}
