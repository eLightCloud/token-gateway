package controller

import (
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/gin-gonic/gin"
)

// The host can return a failed Responses envelope even while the underlying
// task is still running, for example when its result could not be rendered.
func recordTaskProtocolFailure(c *gin.Context, task *model.Task) {
	report := failurereport.FromGin(c)
	if task != nil && task.Status == model.TaskStatusFailure {
		report.Task(task.TaskID, true, task.FailReason)
		return
	}
	report.Failure("relay_response_error")
}
