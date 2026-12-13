package middleware

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

// A TLS-terminating proxy must use an explicitly trusted HTTPS console origin.
func RequireArchiveSettingsOrigin(c *gin.Context) bool {
	origin, ok := requestBrowserOrigin(c.Request)
	if ok && strings.HasPrefix(origin, "https://") &&
		(c.Request.TLS != nil || common.SessionCookieSecure) && isAllowedSessionOrigin(c.Request, origin) {
		return true
	}
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"success": false, "code": "AUTH_ORIGIN_FORBIDDEN", "message": "request origin is not allowed",
	})
	return false
}
