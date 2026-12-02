package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

func IsVideoSubmission(c *gin.Context, info *relaycommon.RelayInfo) bool {
	endpoint, _ := common.GetContextKeyType[jsplugin.PinnedEndpoint](c, jsplugin.ContextKeyPinnedEndpoint)
	switch endpoint.Protocol {
	case "openai_video":
		return true
	case jsplugin.ProtocolOpenAIImage:
		return false
	}
	switch c.FullPath() {
	case "/v1/videos", "/v1/video/generations", "/v1/videos/:video_id/remix":
		return true
	}
	if info.TaskRelayInfo != nil {
		switch info.Action {
		case "text_to_image", "image_to_image":
			return false
		}
		if constant.IsVideoTaskAction(info.Action) {
			return true
		}
	}
	plugin, _ := common.GetContextKeyType[jsplugin.PinnedPlugin](c, jsplugin.ContextKeyPinnedPlugin)
	return plugin.IsVideoModel(info.GetUpstreamModelName()) || plugin.IsVideoModel(info.OriginModelName)
}
