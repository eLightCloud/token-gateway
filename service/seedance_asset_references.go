package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"gorm.io/gorm"
)

type seedanceAssetReference struct {
	start, end int
	id         string
}

// Visit only structured media fields in native, Videos, Responses and generic
// task requests. Prompt text and arbitrary extension strings are never rewritten.
func collectSeedanceReferences(value gjson.Result, media bool, refs *[]seedanceAssetReference) {
	if value.IsArray() {
		value.ForEach(func(_, item gjson.Result) bool {
			collectSeedanceReferences(item, media, refs)
			return true
		})
		return
	}
	if value.IsObject() {
		value.ForEach(func(key, item gjson.Result) bool {
			switch strings.ToLower(key.String()) {
			case "input", "content", "metadata", "video", "vendorbody":
				collectSeedanceReferences(item, false, refs)
			case "image", "images", "input_reference", "image_url", "video_url", "audio_url":
				collectSeedanceReferences(item, true, refs)
			case "url":
				if media {
					collectSeedanceReferences(item, true, refs)
				}
			}
			return true
		})
		return
	}
	if media && value.Type == gjson.String {
		s := strings.TrimSpace(value.Str)
		if scheme, id, found := strings.Cut(s, ":"); found && strings.EqualFold(scheme, "asset") {
			var ok bool
			if id, ok = strings.CutPrefix(id, "//"); !ok {
				id = ""
			}
			*refs = append(*refs, seedanceAssetReference{start: value.Index, end: value.Index + len(value.Raw), id: id})
		}
	}
}

// Avoid encoding large native media payloads on the ordinary URL-only path.
func mayContainSeedanceAsset(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case map[string]any:
		for _, child := range x {
			if mayContainSeedanceAsset(child) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if mayContainSeedanceAsset(child) {
				return true
			}
		}
	case []string:
		return slices.ContainsFunc(x, func(s string) bool { return mayContainSeedanceAsset(s) })
	case string:
		s := strings.TrimSpace(x)
		return len(s) >= 6 && strings.EqualFold(s[:6], "asset:")
	case bool, float64, int, json.Number:
		return false
	default:
		return true // typed DTOs and ordered JSON
	}
	return false
}

func seedanceWireReferences(request any) (json.RawMessage, []seedanceAssetReference, error) {
	if !mayContainSeedanceAsset(request) {
		return nil, nil, nil
	}
	raw, ordered := request.(json.RawMessage)
	if !ordered {
		encoded, err := common.Marshal(request)
		if err != nil {
			return nil, nil, ErrSeedanceAssetInput
		}
		raw = encoded
	}
	var refs []seedanceAssetReference
	collectSeedanceReferences(gjson.ParseBytes(raw), false, &refs)
	return raw, refs, nil
}

// Used to enforce a pinned channel's model entitlement before reading owners.
func SeedanceRequestContainsAsset(request any) (bool, error) {
	_, refs, err := seedanceWireReferences(request)
	return len(refs) != 0, err
}

func seedanceRequestAssets(c *gin.Context, request any, channelID int, rewrite bool) (any, int, error) {
	raw, refs, err := seedanceWireReferences(request)
	if err != nil {
		return nil, 0, err
	}
	if len(refs) == 0 {
		return request, 0, nil
	}
	ctx, owner := c.Request.Context(), SeedanceRequestOwner(c)
	ids := make(map[string][]byte)
	sourceChannelID := 0
	for _, ref := range refs {
		if _, seen := ids[ref.id]; seen {
			continue
		}
		asset, err := model.GetSeedanceAsset(ctx, owner, ref.id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, 0, ErrSeedanceAssetNotFound
			}
			return nil, 0, ErrSeedanceAssetLibrary
		}
		if asset.Status != "Active" {
			return nil, 0, ErrSeedanceAssetInactive
		}
		if asset.ChannelID <= 0 {
			return nil, 0, ErrSeedanceAssetLibrary
		}
		if sourceChannelID != 0 && sourceChannelID != asset.ChannelID {
			return nil, 0, ErrSeedanceAssetChannel
		}
		sourceChannelID = asset.ChannelID
		quoted, err := common.Marshal("asset://" + asset.UpstreamID)
		if err != nil {
			return nil, 0, ErrSeedanceAssetLibrary
		}
		ids[ref.id] = quoted
	}
	if rewrite && channelID != sourceChannelID {
		return nil, 0, ErrSeedanceAssetChannel
	}
	if _, _, err := seedanceAssetLibrary(ctx, sourceChannelID, false, false); err != nil {
		return nil, 0, err
	}
	if !rewrite {
		return request, sourceChannelID, nil
	}
	// The parser visits string spans in wire order. Replacing just those spans
	// preserves other values, including ordered JSON and full-width integers.
	outgoing := make(json.RawMessage, 0, len(raw))
	previous := 0
	for _, ref := range refs {
		outgoing = append(outgoing, raw[previous:ref.start]...)
		outgoing = append(outgoing, ids[ref.id]...)
		previous = ref.end
	}
	outgoing = append(outgoing, raw[previous:]...)
	if _, ordered := request.(json.RawMessage); ordered {
		return outgoing, channelID, nil
	}
	var out map[string]any
	if common.Unmarshal(outgoing, &out) != nil {
		return nil, 0, ErrSeedanceAssetInput
	}
	return out, channelID, nil
}

func SeedanceRequestAssetChannel(c *gin.Context, request any) (int, error) {
	_, id, err := seedanceRequestAssets(c, request, 0, false)
	return id, err
}

func ResolveSeedanceAssetReferences(c *gin.Context, request any, channelID int) (any, error) {
	result, _, err := seedanceRequestAssets(c, request, channelID, true)
	return result, err
}
