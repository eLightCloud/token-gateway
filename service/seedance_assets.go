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
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

var (
	ErrSeedanceAssetNotFound      = fmt.Errorf("asset: %w", gorm.ErrRecordNotFound)
	ErrSeedanceAssetInput         = errors.New("invalid asset request")
	ErrSeedanceAssetLibrary       = errors.New("the asset library is unavailable")
	ErrSeedanceAssetUpstream      = errors.New("the asset provider could not complete the request")
	ErrSeedanceAssetInactive      = errors.New("the asset is not active")
	ErrSeedanceAssetChannel       = errors.New("the selected channel cannot access this asset")
	ErrSeedanceAssetModelRequired = errors.New("select a Seedance model for this upload")
	ErrSeedanceAssetAccessDenied  = errors.New("access to this material channel is not permitted")
)

type seedanceAssetResult struct {
	URL         string `json:"URL"`
	ID          string `json:"Id"`
	AssetID     string `json:"AssetId"`
	Name        string
	AssetType   string
	GroupID     string `json:"GroupId"`
	GroupType   string
	ProjectName string
	Status      string
	requestID   string
	httpStatus  int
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
		return nil, p.failure(ctx, action, 0, "", uncertain)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, p.failure(ctx, action, resp.StatusCode, "", uncertain)
	}
	var envelope struct {
		ResponseMetadata struct {
			RequestID string `json:"RequestId"`
			Error     *struct{ Code string }
		}
		Result *seedanceAssetResult
	}
	parseErr := common.Unmarshal(raw, &envelope)
	requestID := envelope.ResponseMetadata.RequestID
	if parseErr != nil || resp.StatusCode/100 != 2 || envelope.ResponseMetadata.Error != nil || envelope.Result == nil {
		if parseErr == nil && action == "DeleteAsset" && resp.StatusCode == http.StatusOK && envelope.ResponseMetadata.Error != nil && envelope.ResponseMetadata.Error.Code == "AssetNotFound" {
			return &seedanceAssetResult{ID: fields["Id"]}, nil
		}
		if parseErr != nil || resp.StatusCode >= 500 || (envelope.Result == nil && envelope.ResponseMetadata.Error == nil) {
			return nil, p.failure(ctx, action, resp.StatusCode, requestID, uncertain)
		}
		return nil, p.failure(ctx, action, resp.StatusCode, requestID, ErrSeedanceAssetUpstream)
	}
	result := envelope.Result
	if result.ID == "" {
		result.ID = result.AssetID
	}
	if result.ID == "" || (result.AssetID != "" && result.AssetID != result.ID) || len(result.ID) > 255 || strings.ContainsAny(result.ID, " /?#\r\n") {
		return nil, p.failure(ctx, action, resp.StatusCode, requestID, uncertain)
	}
	result.requestID, result.httpStatus = requestID, resp.StatusCode
	return result, nil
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

func CreateSeedanceUserAsset(ctx context.Context, owner model.SeedanceAssetOwner, channelID int, input SeedanceAssetInput) (*model.SeedanceAsset, error) {
	if !owner.Valid() {
		return nil, ErrSeedanceAssetAccessDenied
	}
	typ, err := input.mediaType()
	if err != nil {
		return nil, err
	}
	lib, provider, err := seedanceAssetLibrary(ctx, channelID, true, false)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{"GroupId": lib.GroupID, "ProjectName": lib.Project, "URL": input.URL}
	if input.Name != "" {
		fields["Name"] = input.Name
	}
	if input.AssetType != "" || strings.HasPrefix(input.URL, "data:") {
		fields["AssetType"] = typ
	}
	if err := model.BeginSeedanceAssetUpload(ctx, channelID, provider.version); err != nil {
		return nil, err
	}
	result, err := provider.call(ctx, "CreateAsset", fields)
	if err != nil {
		return nil, err
	}
	status := result.Status
	if status == "" {
		status = "Processing"
	}
	if !model.ValidSeedanceAssetStatus(status) || (result.GroupID != "" && result.GroupID != lib.GroupID) ||
		(result.ProjectName != "" && result.ProjectName != lib.Project) {
		return nil, provider.failure(ctx, "CreateAsset", result.httpStatus, result.requestID, ErrSeedanceAssetUpstream)
	}
	if result.AssetType != "" {
		if !model.ValidSeedanceAssetType(result.AssetType) || (fields["AssetType"] != "" && result.AssetType != typ) {
			return nil, provider.failure(ctx, "CreateAsset", result.httpStatus, result.requestID, ErrSeedanceAssetUpstream)
		}
		typ = result.AssetType // The provider can identify signed URLs with no media extension.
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
		asset, err = model.CreateSeedanceAsset(recordCtx, owner, channelID, result.ID, input.Name, typ, status)
		if err == nil {
			return asset, nil
		}
		if errors.Is(err, model.ErrSeedanceAssetConflict) {
			break
		}
	}
	logger.LogError(recordCtx, common.LogText("Failed to record Seedance asset ownership (channel %d, user %d, asset %q)", channelID, owner.UserID, result.ID))
	return nil, provider.failure(recordCtx, "RecordAsset", result.httpStatus, result.requestID, err)
}

// Get, rename and delete acquire the owner's record before any upstream call.
// The local mutation is committed only after that exact upstream asset confirms it.
func SyncSeedanceUserAsset(ctx context.Context, owner model.SeedanceAssetOwner, id string, method string, name string, authorize func(int) error) (*model.SeedanceAsset, error) {
	apply, err := SeedanceAssetOperation(method, name, authorize)
	if err != nil {
		return nil, err
	}
	return model.MutateSeedanceAsset(ctx, owner, id, apply, method == http.MethodDelete)
}

// SeedanceAssetOperation is shared by the key-scoped and session-scoped leases.
func SeedanceAssetOperation(method, name string, authorize func(int) error) (func(context.Context, *model.SeedanceAsset) error, error) {
	if authorize == nil {
		return nil, ErrSeedanceAssetLibrary
	}
	if method == http.MethodPatch && (strings.TrimSpace(name) == "" || len(name) > MaxSeedanceAssetNameBytes) {
		return nil, ErrSeedanceAssetInput
	}
	return func(ctx context.Context, asset *model.SeedanceAsset) error {
		if err := authorize(asset.ChannelID); err != nil {
			return err
		}
		lib, provider, err := seedanceAssetLibrary(ctx, asset.ChannelID, false, false)
		if err != nil {
			return err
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
				return provider.failure(ctx, action, result.httpStatus, result.requestID, errors.Join(ErrSeedanceAssetUpstream, model.ErrSeedanceAssetDeleteUnconfirmed))
			}
			return provider.failure(ctx, action, result.httpStatus, result.requestID, ErrSeedanceAssetUpstream)
		}
		if method == http.MethodGet {
			if !model.ValidSeedanceAssetStatus(result.Status) || (result.AssetType != "" && !model.ValidSeedanceAssetType(result.AssetType)) {
				return provider.failure(ctx, action, result.httpStatus, result.requestID, ErrSeedanceAssetUpstream)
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
	}, nil
}

// SeedanceAssetErrorDetails returns a public translation key only for errors
// identified by the asset service. Other plugin or database errors stay private.
func SeedanceAssetErrorDetails(err error) (int, string) {
	switch {
	case errors.Is(err, ErrSeedanceAssetModelRequired):
		return http.StatusBadRequest, i18n.MsgSeedanceAssetModelRequired
	case errors.Is(err, ErrSeedanceAssetAccessDenied):
		return http.StatusForbidden, i18n.MsgSeedanceAssetAccessDenied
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
