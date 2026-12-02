package model

import (
	"path"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/types"
)

const LogAdminVideoUpstreamError = "video_upstream_error"

func (log *Log) formatForViewer(visibility logOtherVisibility) {
	log.Other = formatLogOtherJSON(log.Other, visibility)
	if log.Type != LogTypeError {
		return
	}
	if visibility == logOtherVisibilityUser {
		if log.hasLegacyVideoUpstreamError() {
			log.Content = i18n.Translate(i18n.LangEn, i18n.MsgVideoUpstreamError)
			if log.RequestId != "" {
				log.Content = common.MessageWithRequestId(log.Content, log.RequestId)
			}
		}
		return
	}
	var other struct {
		AdminInfo struct {
			VideoUpstreamError string `json:"video_upstream_error"`
		} `json:"admin_info"`
	}
	if common.UnmarshalJsonStr(log.Other, &other) == nil && other.AdminInfo.VideoUpstreamError != "" {
		log.Content = other.AdminInfo.VideoUpstreamError
	}
}

func (log *Log) hasLegacyVideoUpstreamError() bool {
	// Earlier error logs put the upstream HTTP status and diagnostic together in content.
	if !strings.HasPrefix(log.Content, "status_code=5") {
		return false
	}
	// This Seedance diagnostic identifies the incident even on native and
	// Responses routes, or when the old record has no route metadata.
	if strings.HasPrefix(log.Content, "status_code=500,") &&
		strings.Contains(log.Content, "com.ytd.aiagent.dao.mapper.TaskMapper.insert") &&
		strings.Contains(log.Content, "Data too long for column 'prompt'") {
		return true
	}
	var other struct {
		RequestPath string          `json:"request_path"`
		ErrorCode   types.ErrorCode `json:"error_code"`
		StatusCode  int             `json:"status_code"`
	}
	_ = common.UnmarshalJsonStr(log.Other, &other)
	if other.ErrorCode != types.ErrorCodeBadResponseStatusCode || other.StatusCode < 500 || other.StatusCode >= 600 {
		return false
	}
	remix, _ := path.Match("/v1/videos/?*/remix", other.RequestPath)
	return other.RequestPath == "/v1/videos" || other.RequestPath == "/v1/video/generations" || remix
}
