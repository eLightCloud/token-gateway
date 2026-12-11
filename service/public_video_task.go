package service

import (
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

var recordedVideoHTTPFailure = regexp.MustCompile(`(?i)^\s*(?:status_code\s*=\s*|HTTP(?:/[0-9.]+)?\s+|bad response status code\s+)(5[0-9]{2})\b`)

// PublicVideoTask projects a classified, terminal provider failure without
// changing the job used by polling, settlement or administrator diagnostics.
func PublicVideoTask(c *gin.Context, task *model.Task) (*model.Task, *dto.PluginResponsesError) {
	if task == nil || task.Status != model.TaskStatusFailure || !isPersistedVideoTask(task) {
		return task, nil
	}
	code := VideoUpstreamFailureCode(0, []byte(task.FailReason))
	if recordedVideoHTTPFailure.MatchString(task.FailReason) || reportedVideoServerStatus(task.Data) != 0 {
		code = VideoUpstreamError
	}
	// Vendors also put the failure in the last poll response. Inspect only
	// error fields: a job can echo its input prompt next to its result.
	data := gjson.ParseBytes(task.Data)
	if code == "" {
		for _, path := range []string{"error", "message", "code", "task_status_msg", "base_resp.status_msg", "data.error", "data.task_status_msg", "output.message", "task.error"} {
			if field := data.Get(path); field.Exists() {
				code = VideoUpstreamFailureCode(0, []byte(field.String()))
				if code != "" {
					break
				}
			}
		}
	}
	failure := &dto.PluginResponsesError{}
	nativeStatus := "failed"
	switch {
	case code != "":
		requestID := c.GetString(common.RequestIdKey)
		if execution := task.PrivateData.Execution; execution != nil && execution.RequestID != "" {
			requestID = execution.RequestID
		}
		failure.Code, failure.Message = code, VideoUpstreamFailureMessage(c, code, requestID)
	case task.FailReason == constant.TaskCancelledFailReason || task.FailReason == "expired":
		// The gateway records these lifecycle outcomes as fixed public values.
		nativeStatus = task.FailReason
		failure.Code, failure.Message = nativeStatus, nativeStatus
	default:
		failure.Code, failure.Message = "task_failed", i18n.T(c, i18n.MsgVideoTaskFailed)
	}
	public := *task
	public.FailReason = failure.Message
	public.Properties.Input = ""
	public.PrivateData.PluginState = nil
	public.PrivateData.ResultURL = ""
	// Native presenters can return the entire provider payload, including
	// error details outside error.message. Give them only the public result.
	public.SetData(map[string]any{"id": task.TaskID, "status": nativeStatus, "error": failure})
	return &public, failure
}

func isPersistedVideoTask(task *model.Task) bool {
	if task.Action == "text_to_image" || task.Action == "image_to_image" {
		return false
	}
	if constant.IsVideoTaskAction(task.Action) {
		return true
	}
	key := string(task.Platform)
	if execution := task.PrivateData.Execution; execution != nil {
		path := execution.RequestPath
		if path == "/v1/videos" || path == "/v1/video/generations" || strings.HasPrefix(path, "/v1/videos/") && strings.HasSuffix(path, "/remix") {
			return true
		}
		if execution.TaskPlugin != nil {
			key = execution.TaskPlugin.Key
		}
	}
	generation := pluginruntime.DefaultRegistry.Generation()
	plugin, _ := generation.Get(key)
	pinned := pluginruntime.PinnedPlugin{Generation: generation, Plugin: plugin}
	return pinned.IsVideoModel(task.Properties.OriginModelName) || pinned.IsVideoModel(task.Properties.UpstreamModelName) || IsSeedanceGeneratedVideoTask(task)
}
