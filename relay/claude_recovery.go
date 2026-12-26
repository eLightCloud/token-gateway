package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/samber/hot"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	recoveryTTL           = 72 * time.Hour
	pendingClaudeRecovery = "pending_claude_recovery"
)

// A slower turn must not overwrite a newer checkpoint or renew another branch.
const renewClaudeRecovery = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
return 0`

type claudeRecoveryStore struct {
	*cachex.HybridCache[string]
	client      *redis.Client
	memoryWrite sync.Mutex
}

var claudeRecoveryCache = sync.OnceValue(func() *claudeRecoveryStore {
	if common.RedisEnabled {
		return newClaudeRecoveryStore(common.RDB)
	}
	return newClaudeRecoveryStore(nil)
})

// The client remains the source of truth. Never store messages, user IDs or
// opaque thinking blocks in the recovery cache. A branch must match the old
// history exactly before we can reuse the same visible conversation.
func newClaudeRecoveryStore(client *redis.Client) *claudeRecoveryStore {
	cache := cachex.NewHybridCache(cachex.HybridCacheConfig[string]{
		Namespace: "new-api:claude-recovery:v1", Redis: client,
		RedisCodec: cachex.StringCodec{},
		Memory: func() *hot.HotCache[string, string] {
			return hot.NewHotCache[string, string](hot.LRU, 10000).WithTTL(recoveryTTL).WithJanitor().Build()
		},
	})
	return &claudeRecoveryStore{HybridCache: cache, client: client}
}

type claudeRecovery struct {
	store      *claudeRecoveryStore
	key        string
	matched    string
	checkpoint string
}

func newClaudeRecovery(c *gin.Context, info *relaycommon.RelayInfo, req *dto.ClaudeRequest) *claudeRecovery {
	if info.ChannelType != constant.ChannelTypeAnthropic || info.RelayFormat != types.RelayFormatClaude ||
		!strings.HasPrefix(strings.ToLower(info.OriginModelName), "claude-") || c.Request.URL.Path != "/v1/messages" ||
		len(req.Messages) < 3 || !model.CurrentRequestPolicy().ClaudeRecovery.Allows(info.ChannelId) ||
		service.GetChannelConstraints(c).SuppressesRetry() {
		return nil
	}
	return claudeRecoveryForHistory(info, req)
}

func claudeRecoveryForHistory(info *relaycommon.RelayInfo, req *dto.ClaudeRequest) *claudeRecovery {
	first, err := common.Marshal(req.Messages[0])
	if err != nil {
		return nil
	}
	user := gjson.GetBytes(req.Metadata, "user_id").String()
	scope := fmt.Sprintf("%d/%d/%d/%q/%q/%q/%q/%x", info.UserId, info.TokenId, info.ChannelId,
		info.UsingGroup, info.OriginModelName, info.UpstreamModelName, user, sha256.Sum256(first))
	return &claudeRecovery{store: claudeRecoveryCache(), key: fmt.Sprintf("%x", sha256.Sum256([]byte(scope)))}
}

// Only the explicit Anthropic validation error qualifies. AWS request
// authentication, generic 400s, model errors and stream errors never do.
func rejectedClaudeThinking(err *types.NewAPIError) (int, int, bool) {
	if err == nil || err.StatusCode != http.StatusBadRequest {
		return 0, 0, false
	}
	upstream, ok := err.RelayError.(types.OpenAIError)
	if !ok || len(upstream.Metadata) != 0 {
		return 0, 0, false
	}
	// Some Bedrock relays report "<nil>" as the error type.
	if upstream.Type != "invalid_request_error" && !strings.Contains(upstream.Message, "ValidationException: messages.") {
		return 0, 0, false
	}
	message := strings.ToLower(strings.ReplaceAll(upstream.Message, "`", ""))
	prefix, _, found := strings.Cut(message, ": invalid signature in thinking block")
	if !found {
		return 0, 0, false
	}
	path := prefix[strings.LastIndexByte(prefix, ' ')+1:]
	msg, block, ok := strings.Cut(path, ".content.")
	msg, isMessage := strings.CutPrefix(msg, "messages.")
	i, err1 := strconv.Atoi(msg)
	j, err2 := strconv.Atoi(block)
	return i, j, ok && isMessage && err1 == nil && err2 == nil && i >= 0 && j >= 0
}

// Operate on the final outbound representation, preserving all overrides,
// tool schemas, cache controls and request parameters. A complete tool exchange
// is part of the visible transcript. Never synthesize a missing tool result.
func visibleClaudeHistory(body common.ReplayableBody, checkpoint string, rejectedMessage, rejectedBlock int) ([]byte, string) {
	// The replay requires parsing and repacking a full JSON document. Keep
	// large disk-backed requests on the ordinary forwarding path.
	if body.Size() > 32<<20 {
		return nil, ""
	}
	reader, err := body.NewReader()
	if err != nil {
		return nil, ""
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil || !gjson.ValidBytes(data) {
		return nil, ""
	}
	root := gjson.ParseBytes(data)
	if root.Get("thread").Exists() || root.Get("container").Exists() || !root.Get("messages").IsArray() {
		return nil, ""
	}
	messages := root.Get("messages").Array()
	if len(messages) < 3 || messages[len(messages)-1].Get("role").Str != "user" {
		return nil, ""
	}
	boundary := len(messages) - 1
	if !canReplayClaudeHistory(messages) {
		return nil, ""
	}
	if checkpoint != "" {
		length, _, ok := strings.Cut(checkpoint, ":")
		n, err := strconv.Atoi(length)
		if !ok || err != nil || n < 2 || n > boundary {
			return nil, ""
		}
		boundary = n
	} else {
		if rejectedMessage < 0 || rejectedMessage >= boundary || messages[rejectedMessage].Get("role").Str != "assistant" {
			return nil, ""
		}
		target := messages[rejectedMessage].Get(fmt.Sprintf("content.%d.type", rejectedBlock))
		if target.Str != "thinking" {
			return nil, ""
		}
	}
	hash := sha256.New()
	for _, name := range []string{"system", "tools", "model"} {
		io.WriteString(hash, root.Get(name).Raw)
		hash.Write([]byte{0})
	}
	// Include the user prompt that triggered recovery. A different follow-up
	// on the same earlier transcript must get its own unmodified first try.
	for _, message := range messages[:boundary+1] {
		io.WriteString(hash, message.Raw)
	}
	marker := fmt.Sprintf("%d:%x", boundary, hash.Sum(nil))
	if checkpoint != "" && checkpoint != marker {
		return nil, ""
	}
	return rebuildClaudeHistory(data, messages, boundary), marker
}

func canReplayClaudeHistory(messages []gjson.Result) bool {
	pending := make(map[string]bool)
	for _, message := range messages {
		role := message.Get("role").Str
		content := message.Get("content")
		if role != "user" && role != "assistant" || !content.IsArray() && content.Type != gjson.String {
			return false
		}
		if len(pending) != 0 && role != "user" {
			return false
		}
		if content.IsArray() {
			for _, block := range content.Array() {
				switch block.Get("type").Str {
				case "tool_use":
					id := block.Get("id").Str
					if role != "assistant" || id == "" || pending[id] || block.Get("name").Str == "" || !block.Get("input").IsObject() {
						return false
					}
					pending[id] = true
				case "tool_result":
					id := block.Get("tool_use_id").Str
					if role != "user" || !pending[id] {
						return false
					}
					delete(pending, id)
				case "thinking", "redacted_thinking", "text", "image", "document":
				default:
					// Server tools, pauses and opaque state cannot safely be replayed.
					return false
				}
			}
		}
		if role == "user" && len(pending) != 0 {
			return false
		}
	}
	return len(pending) == 0
}

func rebuildClaudeHistory(data []byte, messages []gjson.Result, boundary int) []byte {
	history := make([]common.RawMessage, 0, len(messages))
	changed := false
	for i, message := range messages {
		raw := common.RawMessage(message.Raw)
		content := message.Get("content")
		if i < boundary && message.Get("role").Str == "assistant" && content.IsArray() {
			blocks := content.Array()
			visible := make([]common.RawMessage, 0, len(blocks))
			for _, block := range blocks {
				switch block.Get("type").Str {
				case "thinking", "redacted_thinking":
					changed = true
				default:
					visible = append(visible, common.RawMessage(block.Raw))
				}
			}
			if len(visible) == 0 {
				return nil
			}
			if len(visible) != len(blocks) {
				payload, err := common.Marshal(visible)
				if err != nil {
					return nil
				}
				raw, err = sjson.SetRawBytes(raw, "content", payload)
				if err != nil {
					return nil
				}
			}
		}
		history = append(history, raw)
	}
	if !changed {
		return nil
	}
	payload, err := common.Marshal(history)
	if err != nil {
		return nil
	}
	next, err := sjson.SetRawBytes(data, "messages", payload)
	if err != nil {
		return nil
	}
	return next
}

// Retry inside the selected channel before DoResponse can start a downstream
// message. Both HTTP exchanges are audited, but only one response is settled.
func (r *claudeRecovery) send(c *gin.Context, info *relaycommon.RelayInfo, adaptor channel.Adaptor, original common.ReplayableBody) (*http.Response, *types.NewAPIError) {
	var body io.Reader = original
	var resumed []byte
	if r != nil {
		if previous, found, _ := r.store.Get(r.key); found {
			if data, _ := visibleClaudeHistory(original, previous, 0, 0); data != nil {
				if err := requestplugin.Egress(c, info, data); err != nil {
					return nil, err
				}
				r.matched = previous
				resumed = data
				body = bytes.NewReader(data)
				service.RequestPolicy(c).AddEvent(service.PolicyEvent{ChannelID: info.ChannelId,
					Decision: service.PolicyDecision{Action: "match", Reason: "claude_recovery_resume", Source: "system"}})
			}
		}
	}
	for {
		response, err := adaptor.DoRequest(c, info, body)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
		}
		resp, ok := response.(*http.Response)
		if !ok || resp == nil {
			return nil, types.NewError(fmt.Errorf("empty Claude response"), types.ErrorCodeEmptyResponse)
		}
		if resp.StatusCode == http.StatusOK {
			info.IsStream = info.IsStream || strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream")
			return resp, nil
		}
		apiErr := service.RelayErrorHandler(c.Request.Context(), resp, false)
		if r == nil || r.checkpoint != "" ||
			c.Request.Context().Err() != nil || info.HasSendResponse() || info.SendResponseCount > 0 ||
			(!info.IsStream && c.Writer.Written()) {
			return nil, apiErr
		}
		i, j, rejected := rejectedClaudeThinking(apiErr)
		if !rejected {
			return nil, apiErr
		}
		data, marker := visibleClaudeHistory(original, "", i, j)
		if data == nil || bytes.Equal(data, resumed) {
			return nil, apiErr
		}
		if err := requestplugin.Egress(c, info, data); err != nil {
			return nil, err
		}
		if c.Request.Context().Err() != nil {
			return nil, apiErr
		}
		r.checkpoint = marker
		body = bytes.NewReader(data)
		state := service.RequestPolicy(c)
		state.ClaudeRecoveryAttempted = true
		service.RecordPolicyFailure(c, info.ChannelId, apiErr, service.PolicyDecision{Action: "retry", Reason: "claude_recovery_retry", Source: "system"})
		state.BeginAttempt(&model.Channel{Id: info.ChannelId}, info.UsingGroup)
		// This retry reuses the channel without calling AppendUsedChannel.
		c.Set(common.UpstreamRequestIdKey, "")
		capture := failurereport.FromGin(c)
		capture.EndAttempt("claude_invalid_thinking_signature")
		capture.Attempt(info.RetryIndex+1, info.ChannelId)
	}
}

func (r *claudeRecovery) stage(c *gin.Context) {
	if r != nil && (r.checkpoint != "" || r.matched != "") {
		c.Set(pendingClaudeRecovery, r)
	}
}

// CommitClaudeRecovery runs after reply checks and successful settlement.
func CommitClaudeRecovery(c *gin.Context, info *relaycommon.RelayInfo) {
	r, ok := common.GetContextKeyType[*claudeRecovery](c, pendingClaudeRecovery)
	if !ok || c.Writer.Status() < 200 || c.Writer.Status() >= 300 {
		return
	}
	if stream := info.StreamStatus; stream != nil {
		if !stream.IsNormalEnd() || stream.HasErrors() || stream.ResponseOutcome() != "completed" {
			return
		}
	} else if info.IsStream {
		return
	} else {
		// The proxy can close its connection as soon as the last JSON byte
		// is flushed, before settlement finishes. Check the actual write.
		length, err := strconv.Atoi(c.Writer.Header().Get("Content-Length"))
		if err != nil || length <= 0 || length != c.Writer.Size() {
			return
		}
	}
	if err := r.remember(); err != nil {
		common.ReportOperationsFault("claude_recovery_cache_write")
	}
}

func (r *claudeRecovery) remember() error {
	store := r.store
	if store.client == nil {
		store.memoryWrite.Lock()
		defer store.memoryWrite.Unlock()
	}
	// A new rejection during a resumed turn advances the recovery boundary.
	if r.checkpoint != "" {
		return store.SetWithTTL(r.key, r.checkpoint, recoveryTTL)
	}
	if store.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return store.client.Eval(ctx, renewClaudeRecovery, []string{store.FullKey(r.key)}, r.matched, recoveryTTL.Milliseconds()).Err()
	}
	current, found, err := store.Get(r.key)
	if err != nil || !found || current != r.matched {
		return err
	}
	return store.SetWithTTL(r.key, current, recoveryTTL)
}
