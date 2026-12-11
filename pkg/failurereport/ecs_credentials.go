package failurereport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

const ecsMetadataEndpoint = "http://100.100.100.200/latest"
const metadataTokenHeader = "X-aliyun-ecs-metadata-token"

var ramRoleName = regexp.MustCompile(`^[A-Za-z0-9.@_-]{1,128}$`)

type ecsRoleCredentials struct {
	endpoint string
	client   *http.Client
}

func newECSCredentials() credentials.CredentialsProvider {
	metadata := ecsRoleCredentials{
		endpoint: ecsMetadataEndpoint,
		client: &http.Client{
			Timeout:       2 * time.Second,
			Transport:     &http.Transport{},
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	return credentials.NewCredentialsFetcherProvider(credentials.CredentialsFetcherFunc(metadata.fetch))
}

func (m ecsRoleCredentials) fetch(ctx context.Context) (credentials.Credentials, error) {
	var value credentials.Credentials
	token, err := m.request(ctx, http.MethodPut, "/api/token", "")
	if err != nil || strings.TrimSpace(string(token)) == "" {
		return value, errors.New("could not obtain ECS metadata token")
	}
	rolePath := "/meta-data/ram/security-credentials/"
	role, err := m.request(ctx, http.MethodGet, rolePath, string(token))
	name := strings.TrimSpace(string(role))
	if err != nil || !ramRoleName.MatchString(name) || name == "." || name == ".." {
		return value, errors.New("could not obtain ECS instance role")
	}
	payload, err := m.request(ctx, http.MethodGet, rolePath+name, string(token))
	var data struct {
		AccessKeyID     string    `json:"AccessKeyId"`
		AccessKeySecret string    `json:"AccessKeySecret"`
		SecurityToken   string    `json:"SecurityToken"`
		Expiration      time.Time `json:"Expiration"`
		Code            string    `json:"Code"`
	}
	if err != nil || common.Unmarshal(payload, &data) != nil || !strings.EqualFold(data.Code, "Success") ||
		data.AccessKeyID == "" || data.AccessKeySecret == "" || data.SecurityToken == "" || !time.Now().Before(data.Expiration) {
		return value, errors.New("could not obtain ECS instance role credentials")
	}
	return credentials.Credentials{
		AccessKeyID: data.AccessKeyID, AccessKeySecret: data.AccessKeySecret,
		SecurityToken: data.SecurityToken, Expires: &data.Expiration,
	}, nil
}

func (m ecsRoleCredentials) request(ctx context.Context, method, endpoint, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, m.endpoint+endpoint, nil)
	if err != nil {
		return nil, err
	}
	if method == http.MethodPut {
		req.Header.Set("X-aliyun-ecs-metadata-token-ttl-seconds", "60")
	} else {
		req.Header.Set(metadataTokenHeader, strings.TrimSpace(token))
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("ECS metadata request rejected")
	}
	const maxMetadataBytes = 16 << 10
	result, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes+1))
	if err != nil || len(result) > maxMetadataBytes {
		return nil, errors.New("could not read ECS metadata response")
	}
	return result, nil
}
