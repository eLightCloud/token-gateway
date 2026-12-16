package service

import (
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// SeedanceRequestOwner uses only the identity established by token authentication.
func SeedanceRequestOwner(c *gin.Context) model.SeedanceAssetOwner {
	return model.SeedanceAssetOwner{UserID: c.GetInt("id"), TokenID: c.GetInt("token_id")}
}
