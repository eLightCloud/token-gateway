package service

import (
	"bufio"
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// The provider can echo a customer-supplied upload URL. Always connect directly
// to a validated public IP, even when other fetches may reach private networks.
var seedancePreviewClient = &http.Client{
	Transport: &http.Transport{
		DialContext: (&protectedFetchDialer{
			resolver:    net.DefaultResolver,
			dialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			getProtection: func() (*common.SSRFProtection, bool, error) {
				policy, enabled, err := currentFetchProtection()
				if err != nil {
					return nil, true, err
				}
				if !enabled {
					policy = &common.SSRFProtection{}
				}
				policy.AllowPrivateIp = false
				policy.ApplyIPFilterForDomain = true
				return policy, true, nil
			},
		}).DialContext,
		DisableCompression:     true,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		IdleConnTimeout:        30 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Timeout:       time.Minute,
}

type SeedanceAssetPreview struct {
	io.Reader
	io.Closer
	MediaType string
	Size      int64
	Limit     int64
}

// OpenSeedanceAssetPreview obtains a fresh URL for an authorized asset. Never
// return the provider's URL, response headers, or transport errors to callers.
func OpenSeedanceAssetPreview(ctx context.Context, asset *model.SeedanceAsset) (*SeedanceAssetPreview, error) {
	if asset.Status != "Active" {
		return nil, ErrSeedanceAssetInactive
	}
	var limit int64
	switch asset.AssetType {
	case "Image":
		limit = (30 << 20) - 1
	case "Audio":
		limit = 15 << 20
	case "Video":
		limit = 50 << 20
	default:
		return nil, ErrSeedanceAssetUpstream
	}
	lib, provider, err := seedanceAssetLibrary(ctx, asset.ChannelID, false, false)
	if err != nil {
		return nil, err
	}
	result, err := provider.call(ctx, "GetAsset", map[string]string{"Id": asset.UpstreamID, "ProjectName": lib.Project})
	if err != nil {
		return nil, err
	}
	if result.ID != asset.UpstreamID || result.GroupID != lib.GroupID || result.ProjectName != lib.Project ||
		result.AssetType != asset.AssetType || result.Status != "Active" {
		return nil, ErrSeedanceAssetUpstream
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, result.URL, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil ||
		req.URL.Fragment != "" || (req.URL.Port() != "" && req.URL.Port() != "443") ||
		validateURLWithCurrentFetchSetting(result.URL, false) != nil {
		return nil, ErrSeedanceAssetUpstream
	}
	resp, err := seedancePreviewClient.Do(req)
	if err != nil {
		return nil, ErrSeedanceAssetUpstream
	}
	if resp.StatusCode != http.StatusOK || resp.ContentLength == 0 || resp.ContentLength > limit ||
		resp.Header.Get("Content-Encoding") != "" {
		resp.Body.Close()
		return nil, ErrSeedanceAssetUpstream
	}
	reader := bufio.NewReader(resp.Body)
	prefix, err := reader.Peek(512)
	if err != nil && (err != io.EOF || int64(len(prefix)) < resp.ContentLength) {
		resp.Body.Close()
		return nil, ErrSeedanceAssetUpstream
	}
	mediaType := seedancePreviewMediaType(asset.AssetType, prefix)
	if mediaType == "" || !compatibleSeedanceMediaType(resp.Header.Get("Content-Type"), mediaType) {
		resp.Body.Close()
		return nil, ErrSeedanceAssetUpstream
	}
	return &SeedanceAssetPreview{
		Reader:    io.LimitReader(reader, limit+1),
		Closer:    resp.Body,
		MediaType: mediaType,
		Size:      resp.ContentLength,
		Limit:     limit,
	}, nil
}

func compatibleSeedanceMediaType(declared, detected string) bool {
	if declared == "" {
		return true
	}
	typ, _, err := mime.ParseMediaType(declared)
	if err != nil {
		return false
	}
	switch typ {
	case "audio/mp3":
		typ = "audio/mpeg"
	case "audio/wave", "audio/x-wav":
		typ = "audio/wav"
	case "video/mov":
		typ = "video/quicktime"
	}
	return typ == detected || typ == "application/octet-stream"
}

func seedancePreviewMediaType(assetType string, prefix []byte) string {
	detected := http.DetectContentType(prefix)
	switch assetType {
	case "Image":
		switch detected {
		case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
			return detected
		}
		if len(prefix) >= 4 && (string(prefix[:4]) == "II*\x00" || string(prefix[:4]) == "MM\x00*") {
			return "image/tiff"
		}
		return detectHEIF(prefix)
	case "Video":
		if detected == "video/mp4" {
			return detected
		}
		if len(prefix) >= 12 && string(prefix[4:12]) == "ftypqt  " {
			return "video/quicktime"
		}
	case "Audio":
		if detected == "audio/wave" {
			return "audio/wav"
		}
		// An MP3 without an ID3 tag starts directly with a Layer III frame.
		if detected == "audio/mpeg" || len(prefix) >= 4 && prefix[0] == 0xff && prefix[1]&0xe6 == 0xe2 {
			return "audio/mpeg"
		}
	}
	return ""
}
