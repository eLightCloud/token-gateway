package service

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/shopspring/decimal"
)

const channelBillProviderBodyLimit = 256 * 1024

var openRouterGenerationID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type channelBillCostBody struct {
	io.ReadCloser
	mu           sync.Mutex
	prefix, tail []byte
	stream       bool
	truncated    bool
}

func (body *channelBillCostBody) Read(data []byte) (int, error) {
	n, err := body.ReadCloser.Read(data)
	body.mu.Lock()
	defer body.mu.Unlock()
	if body.stream {
		// Retain only the end of the stream, including any terminal usage.
		chunk := data[:n]
		if len(chunk) >= channelBillProviderBodyLimit {
			body.tail = append(body.tail[:0], chunk[len(chunk)-channelBillProviderBodyLimit:]...)
			body.truncated = true
		} else {
			if over := len(body.tail) + n - channelBillProviderBodyLimit; over > 0 {
				body.tail = body.tail[:copy(body.tail, body.tail[over:])]
				body.truncated = true
			}
			body.tail = append(body.tail, chunk...)
		}
	} else if len(body.prefix) <= channelBillProviderBodyLimit {
		body.prefix = append(body.prefix, data[:min(n, channelBillProviderBodyLimit+1-len(body.prefix))]...)
	}
	return n, err
}

// ObserveChannelTestProviderCost sees the original diagnostic response while
// its adaptor reads it. It never makes a second request or alters the body.
func ObserveChannelTestProviderCost(info *relaycommon.RelayInfo, resp *http.Response) func() *model.ChannelBillCost {
	if info.ChannelType != constant.ChannelTypeOpenRouter || info.ChannelSetting.TLSInsecureSkipVerify ||
		resp == nil || resp.StatusCode != http.StatusOK || resp.Request == nil || resp.Body == nil {
		return nil
	}
	target := resp.Request.URL
	if target == nil || target.Scheme != "https" || (target.Port() != "" && target.Port() != "443") {
		return nil
	}
	switch strings.ToLower(target.Hostname()) {
	case "openrouter.ai", "us.openrouter.ai", "eu.openrouter.ai":
	default:
		return nil
	}
	body := &channelBillCostBody{ReadCloser: resp.Body, stream: info.IsStream || strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream")}
	resp.Body = body
	return body.cost
}

func (body *channelBillCostBody) cost() *model.ChannelBillCost {
	body.mu.Lock()
	defer body.mu.Unlock()
	if !body.stream {
		if len(body.prefix) > channelBillProviderBodyLimit {
			return nil
		}
		cost, _ := readOpenRouterCost(body.prefix)
		return cost
	}
	data := body.tail
	if body.truncated {
		_, data, _ = bytes.Cut(data, []byte("\n"))
	}
	var cost *model.ChannelBillCost
	scan := bufio.NewScanner(bytes.NewReader(data))
	scan.Buffer(make([]byte, 4096), channelBillProviderBodyLimit)
	for scan.Scan() {
		raw, ok := bytes.CutPrefix(scan.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		raw = bytes.TrimSpace(raw)
		if bytes.Equal(raw, []byte("[DONE]")) {
			return cost
		}
		receipt, terminal := readOpenRouterCost(raw)
		if terminal {
			return receipt
		}
		if receipt != nil {
			cost = receipt
		}
	}
	return nil
}

type openRouterCostNumber string

func (value *openRouterCostNumber) UnmarshalJSON(raw []byte) error {
	// Preserve the numeric spelling rather than converting through float64.
	*value = openRouterCostNumber(raw)
	return nil
}

func readOpenRouterCost(payload []byte) (*model.ChannelBillCost, bool) {
	type receipt struct {
		ID    string `json:"id"`
		Usage struct {
			Cost openRouterCostNumber `json:"cost"`
		} `json:"usage"`
	}
	var response struct {
		receipt
		Type     string  `json:"type"`
		Response receipt `json:"response"`
	}
	if err := common.Unmarshal(payload, &response); err != nil {
		return nil, false
	}
	fact := response.receipt
	terminal := response.Type == "response.completed" || response.Type == "response.incomplete"
	if terminal {
		fact = response.Response
	}
	raw := string(fact.Usage.Cost)
	if len(raw) == 0 || len(raw) > 32 || !openRouterGenerationID.MatchString(fact.ID) {
		return nil, terminal
	}
	value, err := decimal.NewFromString(raw)
	if err != nil || value.IsNegative() || value.Exponent() < -18 || value.Exponent() > 15 || value.GreaterThanOrEqual(decimal.New(1, 15)) {
		return nil, terminal
	}
	return &model.ChannelBillCost{Source: "provider", Original: value.String(), Currency: "USD", Reference: fact.ID}, terminal
}
