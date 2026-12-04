package jsplugin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func (a *TaskAdaptor) seedanceVideoSubmit(info *relaycommon.RelayInfo) bool {
	if a.plugin.Meta.Key != "doubao" || !info.HasChannelMeta() {
		return false
	}
	if a.enhance != nil {
		return true
	}
	base, enhanced := seedanceenhance.SplitEnhanced(info.OriginModelName)
	upstream, _ := seedanceenhance.SplitEnhanced(info.UpstreamModelName)
	return seedanceenhance.IsBaseModel(base, upstream) || enhanced && model.IsSeedanceEnhanceModel(info.OriginModelName)
}

func validateSeedanceV3Descriptor(c *gin.Context, info *relaycommon.RelayInfo, descriptor *requestDescriptor) error {
	base := strings.TrimRight(info.ChannelBaseUrl, "/")
	if info.ChannelType == constant.ChannelTypeNewAPI {
		base += "/doubao"
	}
	if descriptor.Method != http.MethodPost || descriptor.URL != base+"/api/v3/contents/generations/tasks" {
		return errors.New("Seedance video generation requires the ModelArk V3 protocol")
	}
	body, err := service.ResolveSeedanceAssetReferences(c, descriptor.Body, info.ChannelId)
	if err != nil {
		return err
	}
	descriptor.Body = body
	if descriptor.BodyText != nil {
		ordered, ok := body.(json.RawMessage)
		if !ok {
			return errors.New("invalid ModelArk video request body")
		}
		descriptor.BodyText = ordered
	}
	return nil
}
