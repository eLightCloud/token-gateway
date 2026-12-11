package middleware

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/gin-gonic/gin"
)

func ObserveFailureReport(c *gin.Context) {
	path := c.FullPath()
	switch {
	case path == "/v1/realtime", path == "/v1/responses" && c.Request.Method == http.MethodGet,
		path == "/v1/audio/speech", path == "/v1/audio/transcriptions", path == "/v1/audio/translations",
		strings.HasSuffix(path, "/models"), strings.HasSuffix(path, "/models/:model"):
		c.Next()
	default:
		failurereport.ObserveHTTP(c, c.GetString(common.RequestIdKey))
	}
}
