package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

// An Ark video channel must also implement the separate material-management API.
// Unknown endpoints can only use the Kopix contract when the operator opts in.
func SeedanceAssetChannelSupported(ch *model.Channel) bool {
	if ch == nil || ch.Status != common.ChannelStatusEnabled || ch.Type == constant.ChannelTypeNewAPI ||
		ch.ChannelInfo.IsMultiKey || !ch.SupportsSeedanceV3() {
		return false
	}
	target, err := url.Parse(ch.GetBaseURL())
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil ||
		target.ForceQuery || target.RawQuery != "" || target.Fragment != "" {
		return false
	}
	switch ch.GetSetting().SeedanceAssetProtocol {
	case "kopix":
		return true
	case "":
		host := strings.ToLower(target.Hostname())
		return (host == "www.kopix.ai" || host == "kopix.ai") &&
			(target.Port() == "" || target.Port() == "443") && (target.EscapedPath() == "" || target.EscapedPath() == "/")
	default:
		return false
	}
}

type seedanceAssetClient struct {
	channelID int
	version   string
	endpoint  string
	key       string
	http      *http.Client
}

type seedanceAssetFailure struct {
	cause     error
	requestID string
}

func (e *seedanceAssetFailure) Error() string             { return e.cause.Error() }
func (e *seedanceAssetFailure) Unwrap() error             { return e.cause }
func (e *seedanceAssetFailure) SeedanceRequestID() string { return e.requestID }

var seedanceAssetRequestID = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,128}$`)

// Only retain a bounded request identifier, never the upstream message, payload
// or credentials. The gateway request ID also appears in the correlated log.
func (p *seedanceAssetClient) failure(ctx context.Context, action string, status int, requestID string, cause error) error {
	if !seedanceAssetRequestID.MatchString(requestID) || strings.Contains(requestID, p.key) {
		requestID = ""
	}
	logger.LogWarn(ctx, common.LogText("Seedance channel %d asset action %s failed (HTTP %d, upstream request %q)", p.channelID, action, status, requestID))
	if requestID == "" {
		requestID, _ = ctx.Value(common.RequestIdKey).(string)
		if !seedanceAssetRequestID.MatchString(requestID) {
			requestID = ""
		}
	}
	if requestID != "" {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := model.RecordSeedanceAssetFailure(saveCtx, p.channelID, requestID); err != nil {
			logger.LogError(ctx, common.LogText("Failed to record Seedance asset diagnostic for channel %d", p.channelID))
		}
	}
	return &seedanceAssetFailure{cause: cause, requestID: requestID}
}

func seedanceAssetProvider(channelID int) (*seedanceAssetClient, error) {
	ch, err := model.GetChannelById(channelID, true)
	if err != nil || !SeedanceAssetChannelSupported(ch) {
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
	// Do not redirect the channel credential or replay a material creation POST.
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	endpoint, err := url.JoinPath(ch.GetBaseURL(), "v1/video")
	if err != nil {
		return nil, ErrSeedanceAssetLibrary
	}
	return &seedanceAssetClient{channelID: channelID, version: model.SeedanceAssetChannelVersion(ch), endpoint: endpoint, key: key, http: &httpClient}, nil
}

// Existing assets may verify their original group after a credential rotation.
// Only an upload or an explicit channel initialization may create a group.
func seedanceAssetLibrary(ctx context.Context, channelID int, allowCreate, forceVerify bool) (*model.SeedanceChannelAssetGroup, *seedanceAssetClient, error) {
	provider, err := seedanceAssetProvider(channelID)
	if err != nil {
		return nil, nil, err
	}
	if !allowCreate {
		binding, err := model.GetSeedanceChannelAssetGroup(ctx, channelID)
		if err != nil || binding.GroupID == "" {
			return nil, nil, ErrSeedanceAssetLibrary
		}
	}
	group, err := model.EnsureSeedanceChannelAssetGroup(ctx, channelID, "default", "kopix", provider.version, forceVerify, func(ctx context.Context, binding *model.SeedanceChannelAssetGroup) (string, error) {
		if binding.GroupID == "" {
			if !allowCreate {
				return "", ErrSeedanceAssetLibrary
			}
			got, err := provider.call(ctx, "CreateAssetGroup", map[string]string{"Name": "平台默认素材组", "GroupType": "AIGC", "ProjectName": binding.Project})
			if err != nil {
				return "", err
			}
			if (got.ProjectName != "" && got.ProjectName != binding.Project) || (got.GroupType != "" && got.GroupType != "AIGC") {
				return "", provider.failure(ctx, "CreateAssetGroup", got.httpStatus, got.requestID, ErrSeedanceAssetLibrary)
			}
			return got.ID, nil
		}
		got, err := provider.call(ctx, "GetAssetGroup", map[string]string{"Id": binding.GroupID, "ProjectName": binding.Project})
		if err != nil {
			return "", err
		}
		if got.ID != binding.GroupID || got.ProjectName != binding.Project || got.GroupType != "AIGC" {
			return "", provider.failure(ctx, "GetAssetGroup", got.httpStatus, got.requestID, ErrSeedanceAssetLibrary)
		}
		return got.ID, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return group, provider, nil
}

type SeedanceAssetChannelStatus struct {
	ChannelID     int    `json:"channel_id"`
	Protocol      string `json:"protocol"`
	State         string `json:"state"`
	LastRequestID string `json:"last_request_id,omitempty"`
}

func InspectSeedanceAssetChannel(ctx context.Context, channelID int) (*SeedanceAssetChannelStatus, error) {
	ch, err := model.GetChannelById(channelID, true)
	if err != nil {
		return nil, err
	}
	status := &SeedanceAssetChannelStatus{ChannelID: channelID, State: "uninitialized"}
	group, err := model.GetSeedanceChannelAssetGroup(ctx, channelID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if group != nil && err == nil {
		status.State, status.LastRequestID = group.State, group.LastRequestID
		switch status.State {
		case "pending":
			status.State = "uninitialized"
		case "initializing":
			status.State = "provisioning"
		case "ready":
			if group.VerifiedVersion != model.SeedanceAssetChannelVersion(ch) {
				status.State = "verification_required"
			}
		}
	}
	if !SeedanceAssetChannelSupported(ch) {
		status.State = "unavailable"
		return status, nil
	}
	status.Protocol = "kopix"
	if strings.TrimSpace(ch.Key) == "" || strings.ContainsAny(strings.TrimSpace(ch.Key), "\r\n") {
		status.State = "unavailable"
	}
	return status, nil
}

func RetrySeedanceAssetChannel(ctx context.Context, channelID int) (*SeedanceAssetChannelStatus, error) {
	if _, _, err := seedanceAssetLibrary(ctx, channelID, true, true); err != nil {
		return nil, err
	}
	return InspectSeedanceAssetChannel(ctx, channelID)
}
