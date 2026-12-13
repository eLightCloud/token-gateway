package controller

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func updateFailureReportSettings(c *gin.Context, value string) error {
	operation := service.VerificationOperation{Scope: service.VerificationScopeFailureReportSettings}
	verified := strings.TrimSpace(c.GetHeader("X-Security-Proof")) != ""
	if verified {
		if !middleware.RequireArchiveSettingsOrigin(c) || middleware.RequireSecurityProof(c, operation) == nil {
			return nil
		}
	}
	err := model.UpdateFailureReportOption(value, verified)
	if errors.Is(err, model.ErrArchiveVerificationRequired) {
		middleware.RequireSecurityProof(c, operation)
	}
	return err
}
