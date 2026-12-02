package service

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	VideoPromptTooLong    = "prompt_too_long"
	VideoUpstreamError    = "upstream_error"
	VideoUpstreamRejected = "upstream_request_rejected"
	videoResponseInvalid  = "plugin_submit_response_failed"
)

// Match the provider's explanation, never the submitted prompt or an
// arbitrary field echoed alongside an error.
var videoPromptLengthError = regexp.MustCompile(`(?i)(?:` +
	`\bprompt\b['":\s]*(?:(?:text|string|length)\s+)?(?:` +
	`(?:(?:is|was)\s+)?too long|` +
	`(?:must|should) be (?:at most|shorter than|less than|no (?:longer|more) than)|` +
	`(?:must not|should not|cannot|can't) be longer than|` +
	`(?:(?:must not|should not|cannot|can't) exceed|exceeds?|is limited to)\s+` +
	`(?:(?:the |its |maximum |max |allowed )*(?:length|character|token|byte)|(?:(?:the )?limit of )?\d[\d,]*\s*(?:characters?|tokens?|bytes?)))|` +
	`(?:maximum|max)\s+(?:allowed\s+)?(?:prompt length|length (?:of|for) (?:the )?prompt)\b|` +
	`(?:\bprompt\b|提示[词詞]|提示文本)\s*(?:的?[长長]度)?(?:太[长長]|[过過][长長]|(?:不能|不可)?(?:超出|超[过過])\s*(?:\d|最大[长長]度|[长長]度上限)))`)
var videoDiagnostic = regexp.MustCompile(`(?i)SQLSTATE|SQLException|Data too long for column|Traceback \(most recent call last\)|\b(?:insert into|update \S+ set|select .+ from|delete from)\s|\b[a-z_$][\w.$]*Exception\b|\b(?:stacktrace|stack_trace)\b|\bat [\w.$]+\([^\r\n]*:\d+(?::\d+)?\)|goroutine \d+ \[`)
var fieldLengthError = regexp.MustCompile(`(?i)^(?:(?:input|text|value|string) (?:is )?)?too long\b|^(?:string|text) (?:must|should) have at most \d+ characters\b`)

// Status zero denotes a stored failure with no known upstream HTTP status.
func VideoUpstreamFailureCode(status int, body []byte) string {
	if status >= http.StatusInternalServerError || (status == 0 && reportedVideoServerStatus(body) != 0) {
		return VideoUpstreamError
	}
	var envelope any
	if err := common.Unmarshal(body, &envelope); err != nil {
		envelope = strings.TrimSpace(string(body))
	}
	if hasVideoPromptLengthError(envelope) {
		return VideoPromptTooLong
	}
	if status == 0 {
		if videoDiagnostic.Match(body) {
			return VideoUpstreamError
		}
		return ""
	}
	return VideoUpstreamRejected
}

// Some video providers return a business error over HTTP 200. Only explicit
// HTTP status fields count here; a provider's numeric business code can have
// an entirely different meaning.
func reportedVideoServerStatus(body []byte) int {
	for _, path := range []string{"error.http_status", "error.http_status_code", "error.http_code", "http_status", "http_status_code", "http_code"} {
		value := gjson.GetBytes(body, path)
		if status, err := strconv.Atoi(value.String()); err == nil && status >= 500 && status <= 599 {
			return status
		}
	}
	return 0
}

func hasVideoPromptLengthError(value any) bool {
	switch v := value.(type) {
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "prompt_too_long", "prompttoolong", "prompt_length_exceeded", "prompt_length_limit_exceeded":
			return true
		}
		return videoPromptLengthError.MatchString(v)
	case []any:
		for _, detail := range v {
			if hasVideoPromptLengthError(detail) {
				return true
			}
		}
	case map[string]any:
		for _, key := range []string{"error", "code", "type", "message", "msg", "detail", "errors", "base_resp", "status_msg"} {
			if hasVideoPromptLengthError(v[key]) {
				return true
			}
		}
		location, _ := v["loc"].([]any)
		if v["param"] == "prompt" || v["field"] == "prompt" || (len(location) > 0 && location[len(location)-1] == "prompt") {
			for _, key := range []string{"code", "type", "message", "msg"} {
				detail, _ := v[key].(string)
				if detail == "string_too_long" || detail == "max_length_exceeded" || fieldLengthError.MatchString(detail) || videoPromptLengthError.MatchString("prompt "+detail) {
					return true
				}
			}
		}
	}
	return false
}

func VideoUpstreamFailureMessage(c *gin.Context, code, requestID string) string {
	switch code {
	case VideoPromptTooLong:
		return i18n.T(c, i18n.MsgVideoPromptTooLong)
	case VideoUpstreamError, videoResponseInvalid:
		key := i18n.MsgVideoUpstreamError
		if code == videoResponseInvalid {
			key = i18n.MsgVideoResponseInvalid
		}
		message := i18n.T(c, key)
		if requestID != "" {
			return common.MessageWithRequestId(message, requestID)
		}
		return message
	default:
		return i18n.T(c, i18n.MsgVideoUpstreamRejected)
	}
}

func NewVideoUpstreamTaskError(c *gin.Context, status int, body []byte) *dto.TaskError {
	return videoTaskError(c, status, status, VideoUpstreamFailureCode(status, body), string(body))
}

// A parser can fail on a successful HTTP reply without the provider having
// reported a failure (for example, a missing task ID or a broken plugin).
func VideoSubmitParseError(c *gin.Context, status int, body []byte, cause error) *dto.TaskError {
	switch code := VideoUpstreamFailureCode(0, body); code {
	case VideoPromptTooLong:
		return videoTaskError(c, status, http.StatusBadRequest, code, string(body))
	case VideoUpstreamError:
		reported := reportedVideoServerStatus(body)
		if reported == 0 {
			reported = http.StatusBadGateway
		}
		return videoTaskError(c, status, reported, code, string(body))
	default:
		return videoTaskError(c, status, http.StatusBadGateway, videoResponseInvalid, cause.Error())
	}
}

func videoTaskError(c *gin.Context, upstreamStatus, publicStatus int, code, diagnostic string) *dto.TaskError {
	message := VideoUpstreamFailureMessage(c, code, c.GetString(common.RequestIdKey))
	if publicStatus == http.StatusTooManyRequests && code == VideoUpstreamRejected {
		message = i18n.T(c, i18n.MsgRelayGroupUpstreamSaturated)
	}
	return &dto.TaskError{
		Code: code, Message: message, StatusCode: publicStatus,
		Error: &dto.VideoUpstreamError{HTTPStatus: upstreamStatus, Diagnostic: diagnostic, PublicMessage: message},
	}
}
