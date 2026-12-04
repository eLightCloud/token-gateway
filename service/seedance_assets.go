package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

var (
	ErrSeedanceAssetNotFound = fmt.Errorf("asset: %w", gorm.ErrRecordNotFound)
	ErrSeedanceAssetInput    = errors.New("invalid asset request")
	ErrSeedanceAssetLibrary  = errors.New("the asset library is unavailable")
	ErrSeedanceAssetUpstream = errors.New("the asset provider could not complete the request")
	ErrSeedanceAssetInactive = errors.New("the asset is not active")
	ErrSeedanceAssetChannel  = errors.New("the selected channel cannot access this asset")
)

type seedanceAssetClient struct {
	endpoint string
	key      string
	http     *http.Client
}

// The channel is an operator-designated credential for one vendor account.
// Rotating its single key within the same account preserves the group binding.
func seedanceAssetProvider(channelID int) (*seedanceAssetClient, error) {
	ch, err := model.GetChannelById(channelID, true)
	if err != nil || ch.Status != common.ChannelStatusEnabled || !ch.SupportsSeedanceV3() ||
		ch.Type == constant.ChannelTypeNewAPI || ch.ChannelInfo.IsMultiKey {
		return nil, ErrSeedanceAssetLibrary
	}
	target, err := url.Parse(ch.GetBaseURL())
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || target.RawQuery != "" || target.Fragment != "" {
		return nil, ErrSeedanceAssetLibrary
	}
	key := strings.TrimSpace(ch.Key)
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return nil, ErrSeedanceAssetLibrary
	}
	settings := ch.GetSetting()
	client, err := GetHttpClientWithProxySettings(settings.Proxy, settings)
	if err != nil || client == nil {
		return nil, ErrSeedanceAssetLibrary
	}
	// Never redirect the bearer credential or replay a material creation POST.
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &seedanceAssetClient{endpoint: target.JoinPath("v1/video").String(), key: key, http: &httpClient}, nil
}

func ConfigureSeedanceAssetChannel(ctx context.Context, id int) error {
	if id < 1 {
		return ErrSeedanceAssetInput
	}
	if _, err := seedanceAssetProvider(id); err != nil {
		return err
	}
	_, err := model.ConfigureSeedanceAssetLibrary(ctx, id, "default")
	return err
}

type seedanceAssetResult struct {
	ID          string `json:"Id"`
	AssetID     string `json:"AssetId"`
	Name        string
	AssetType   string
	GroupID     string `json:"GroupId"`
	ProjectName string
	Status      string
}

func (p *seedanceAssetClient) call(ctx context.Context, action string, fields map[string]string) (*seedanceAssetResult, error) {
	uncertain := ErrSeedanceAssetUpstream
	if action == "DeleteAsset" {
		uncertain = errors.Join(ErrSeedanceAssetUpstream, model.ErrSeedanceAssetDeleteUnconfirmed)
	}
	body, err := common.Marshal(fields)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint+"?Action="+action+"&Version=2024-01-01", bytes.NewReader(body))
	if err != nil {
		return nil, ErrSeedanceAssetLibrary
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, uncertain
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, uncertain
	}
	var envelope struct {
		ResponseMetadata struct {
			RequestID string `json:"RequestId"`
			Error     *struct{ Code string }
		}
		Result *seedanceAssetResult
	}
	parseErr := common.Unmarshal(raw, &envelope)
	if parseErr != nil || resp.StatusCode/100 != 2 || envelope.ResponseMetadata.Error != nil || envelope.Result == nil {
		id := envelope.ResponseMetadata.RequestID
		logger.LogWarn(ctx, common.LogText("Seedance asset action %s failed (HTTP %d, request %q)", action, resp.StatusCode, id[:min(len(id), 128)]))
		if parseErr == nil && action == "DeleteAsset" && resp.StatusCode == http.StatusOK && envelope.ResponseMetadata.Error != nil && envelope.ResponseMetadata.Error.Code == "AssetNotFound" {
			return &seedanceAssetResult{ID: fields["Id"]}, nil
		}
		if parseErr != nil || resp.StatusCode >= 500 || (envelope.Result == nil && envelope.ResponseMetadata.Error == nil) {
			return nil, uncertain
		}
		return nil, ErrSeedanceAssetUpstream
	}
	result := envelope.Result
	if result.ID == "" {
		result.ID = result.AssetID
	}
	if result.ID == "" || (result.AssetID != "" && result.AssetID != result.ID) || len(result.ID) > 255 || strings.ContainsAny(result.ID, " /?#\r\n") {
		return nil, uncertain
	}
	return result, nil
}

func seedanceAssetLibrary(ctx context.Context) (*model.SeedanceAssetLibrary, *seedanceAssetClient, error) {
	lib, err := model.GetSeedanceAssetLibrary(ctx)
	if err != nil {
		return nil, nil, ErrSeedanceAssetLibrary
	}
	provider, err := seedanceAssetProvider(lib.ChannelID)
	return lib, provider, err
}

type SeedanceAssetInput struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	AssetType string `json:"asset_type"`
}

// The asset name is stored in TEXT on each supported database. MySQL TEXT
// allows 65,535 bytes, including multi-byte UTF-8 characters.
const MaxSeedanceAssetNameBytes = (1 << 16) - 1

// Validate syntax and byte limits locally. The provider checks decoded media
// dimensions, duration and actual format without making the gateway fetch it.
func (in SeedanceAssetInput) mediaType() (string, error) {
	if len(in.Name) > MaxSeedanceAssetNameBytes || in.URL == "" {
		return "", ErrSeedanceAssetInput
	}
	if in.AssetType != "" && !model.ValidSeedanceAssetType(in.AssetType) {
		return "", ErrSeedanceAssetInput
	}
	if strings.HasPrefix(in.URL, "data:") {
		header, encoded, ok := strings.Cut(in.URL, ",")
		var typ string
		var limit int64
		switch header {
		case "data:image/jpeg;base64", "data:image/png;base64", "data:image/webp;base64", "data:image/bmp;base64", "data:image/tiff;base64", "data:image/gif;base64", "data:image/heic;base64", "data:image/heif;base64":
			typ, limit = "Image", (30<<20)-1
		case "data:video/mp4;base64", "data:video/quicktime;base64", "data:video/mov;base64":
			typ, limit = "Video", 50<<20
		case "data:audio/mpeg;base64", "data:audio/mp3;base64", "data:audio/wav;base64", "data:audio/x-wav;base64":
			typ, limit = "Audio", 15<<20
		default:
			return "", ErrSeedanceAssetInput
		}
		if !ok || encoded == "" || (in.AssetType != "" && in.AssetType != typ) {
			return "", ErrSeedanceAssetInput
		}
		n, err := io.Copy(io.Discard, io.LimitReader(base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(encoded)), limit+1))
		if err != nil || n == 0 || n > limit {
			return "", ErrSeedanceAssetInput
		}
		return typ, nil
	}
	u, err := url.Parse(in.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Hostname() == "" || ValidateSSRFProtectedFetchURL(in.URL) != nil {
		return "", ErrSeedanceAssetInput
	}
	if in.AssetType != "" {
		return in.AssetType, nil
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".mp4", ".mov":
		return "Video", nil
	case ".mp3", ".wav":
		return "Audio", nil
	default:
		return "Image", nil
	}
}

func CreateSeedanceUserAsset(ctx context.Context, userID int, input SeedanceAssetInput) (*model.SeedanceAsset, error) {
	typ, err := input.mediaType()
	if err != nil {
		return nil, err
	}
	lib, provider, err := seedanceAssetLibrary(ctx)
	if err != nil {
		return nil, err
	}
	if lib.GroupID == "" {
		group, err := provider.call(ctx, "CreateAssetGroup", map[string]string{"Name": "平台默认素材组", "GroupType": "AIGC", "ProjectName": lib.Project})
		if err != nil {
			return nil, err
		}
		lib, err = model.BindSeedanceAssetGroup(ctx, lib.ChannelID, lib.Project, group.ID)
		if err != nil {
			return nil, err
		}
	}
	fields := map[string]string{"GroupId": lib.GroupID, "ProjectName": lib.Project, "URL": input.URL}
	if input.Name != "" {
		fields["Name"] = input.Name
	}
	if input.AssetType != "" || strings.HasPrefix(input.URL, "data:") {
		fields["AssetType"] = typ
	}
	result, err := provider.call(ctx, "CreateAsset", fields)
	if err != nil {
		return nil, err
	}
	status := result.Status
	if status == "" {
		status = "Processing"
	}
	if !model.ValidSeedanceAssetStatus(status) {
		return nil, ErrSeedanceAssetUpstream
	}
	// Finish recording ownership even if the caller disconnects after the vendor accepted it.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var asset *model.SeedanceAsset
persist:
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-recordCtx.Done():
				break persist
			case <-time.After(time.Duration(attempt) * 100 * time.Millisecond):
			}
		}
		asset, err = model.CreateSeedanceAsset(recordCtx, userID, result.ID, input.Name, typ, status)
		if err == nil || errors.Is(err, model.ErrSeedanceAssetConflict) {
			return asset, err
		}
	}
	logger.LogError(recordCtx, common.LogText("Failed to record Seedance asset ownership (channel %d, user %d, asset %q)", lib.ChannelID, userID, result.ID))
	return nil, err
}

// Get, rename and delete acquire the owner's record before any upstream call.
// The local mutation is committed only after that exact upstream asset confirms it.
func SyncSeedanceUserAsset(ctx context.Context, userID int, id string, method string, name string) (*model.SeedanceAsset, error) {
	if method == http.MethodPatch && (strings.TrimSpace(name) == "" || len(name) > MaxSeedanceAssetNameBytes) {
		return nil, ErrSeedanceAssetInput
	}
	return model.MutateSeedanceAsset(ctx, userID, id, func(ctx context.Context, asset *model.SeedanceAsset) error {
		lib, provider, err := seedanceAssetLibrary(ctx)
		if err != nil || lib.GroupID == "" {
			return ErrSeedanceAssetLibrary
		}
		fields := map[string]string{"Id": asset.UpstreamID, "ProjectName": lib.Project}
		var action string
		switch method {
		case http.MethodGet:
			action = "GetAsset"
		case http.MethodPatch:
			action = "UpdateAsset"
			fields["Name"] = name
		case http.MethodDelete:
			action = "DeleteAsset"
		default:
			return ErrSeedanceAssetInput
		}
		result, err := provider.call(ctx, action, fields)
		if err != nil {
			return err
		}
		if result.ID != asset.UpstreamID || (result.GroupID != "" && result.GroupID != lib.GroupID) || (result.ProjectName != "" && result.ProjectName != lib.Project) {
			if method == http.MethodDelete {
				return errors.Join(ErrSeedanceAssetUpstream, model.ErrSeedanceAssetDeleteUnconfirmed)
			}
			return ErrSeedanceAssetUpstream
		}
		if method == http.MethodGet {
			if !model.ValidSeedanceAssetStatus(result.Status) || (result.AssetType != "" && !model.ValidSeedanceAssetType(result.AssetType)) {
				return ErrSeedanceAssetUpstream
			}
			asset.Status = result.Status
			if result.AssetType != "" {
				asset.AssetType = result.AssetType
			}
			asset.Name = result.Name
		} else if method == http.MethodPatch {
			asset.Name = name
		}
		return nil
	}, method == http.MethodDelete)
}

// SeedanceAssetErrorDetails returns a public translation key only for errors
// identified by the asset service. Other plugin or database errors stay private.
func SeedanceAssetErrorDetails(err error) (int, string) {
	switch {
	case errors.Is(err, ErrSeedanceAssetNotFound):
		return http.StatusNotFound, i18n.MsgSeedanceAssetNotFound
	case errors.Is(err, ErrSeedanceAssetInactive):
		return http.StatusConflict, i18n.MsgSeedanceAssetNotActive
	case errors.Is(err, ErrSeedanceAssetChannel):
		return http.StatusConflict, i18n.MsgSeedanceAssetChannelMismatch
	case errors.Is(err, model.ErrSeedanceAssetConflict):
		return http.StatusConflict, i18n.MsgSeedanceAssetConflict
	case errors.Is(err, ErrSeedanceAssetLibrary):
		return http.StatusServiceUnavailable, i18n.MsgSeedanceAssetLibraryUnavailable
	case errors.Is(err, ErrSeedanceAssetUpstream):
		return http.StatusBadGateway, i18n.MsgSeedanceAssetUpstreamError
	case errors.Is(err, ErrSeedanceAssetInput):
		return http.StatusBadRequest, i18n.MsgSeedanceAssetInvalidRequest
	case errors.Is(err, gorm.ErrRecordNotFound):
		return http.StatusNotFound, ""
	default:
		return http.StatusBadRequest, ""
	}
}

func SeedanceAssetErrorStatus(err error) int {
	status, _ := SeedanceAssetErrorDetails(err)
	return status
}
