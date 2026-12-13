package failurereport

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

const accessKeyMode = "access_key"

type ossAccessKey struct {
	ID     string `json:"access_key_id"`
	Secret string `json:"access_key_secret"`
}

var keyPart = regexp.MustCompile(`^[!-~]{1,128}$`)

func (key ossAccessKey) valid() bool {
	return keyPart.MatchString(key.ID) && keyPart.MatchString(key.Secret)
}

func (s OSSSettings) PublicNetwork() bool {
	return s.Endpoint == "https://oss-"+s.Region+".aliyuncs.com"
}

func (s OSSSettings) validConnection() bool {
	if strings.HasSuffix(s.Region, "-internal") {
		return false
	}
	if s.PublicNetwork() {
		return s.AuthMode == "" || s.AuthMode == accessKeyMode
	}
	return s.AuthMode == "" && s.Endpoint == "https://oss-"+s.Region+"-internal.aliyuncs.com"
}

func (s OSSSettings) sameDestination(other OSSSettings) bool {
	return s.Region == other.Region && s.Bucket == other.Bucket && s.Prefix == other.Prefix
}

func (s OSSSettings) RequiresVerification(previous OSSSettings) bool {
	return s.PublicNetwork() || previous.PublicNetwork() ||
		(previous.Bucket != "" && !s.sameDestination(previous))
}

func (s OSSSettings) credentialsProvider() credentials.CredentialsProvider {
	if s.AuthMode == accessKeyMode {
		return credentials.NewStaticCredentialsProvider(s.accessKey.ID, s.accessKey.Secret)
	}
	return newECSCredentials()
}

// Read write-only fields separately so neither Settings nor the console options
// contain the key pair. Only the locked database row may supply an omitted pair.
func (s *OSSSettings) ResolveCredentials(input string, previous OSSSettings) error {
	var update struct {
		OSS ossAccessKey `json:"oss"`
	}
	if err := common.UnmarshalJsonStr(input, &update); err != nil {
		return common.NewMessage("Invalid failure report OSS configuration")
	}
	key := update.OSS
	key.ID = strings.TrimSpace(key.ID)
	key.Secret = strings.TrimSpace(key.Secret)
	if s.AuthMode != accessKeyMode {
		if key != (ossAccessKey{}) {
			return common.NewMessage("Invalid failure report OSS configuration")
		}
		return nil
	}
	if key == (ossAccessKey{}) && s.sameDestination(previous) && previous.AuthMode == accessKeyMode {
		key = previous.accessKey
	}
	if !key.valid() {
		return common.NewMessage("Enter both the OSS access key ID and secret.")
	}
	s.accessKey = key
	s.CredentialsConfigured = true
	return nil
}

// Use the same stable server secret as the existing video storage integration,
// with an independent key and authenticated destination binding.
func archiveKeyCipher() (cipher.AEAD, error) {
	secret := os.Getenv("CRYPTO_SECRET")
	if secret == "" {
		secret = os.Getenv("SESSION_SECRET")
	}
	if len(secret) < 32 {
		return nil, common.NewMessage("A stable server encryption key of at least 32 bytes is required for OSS credentials")
	}
	key := sha256.Sum256([]byte("failure-report-oss-v1\x00" + secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

type storedArchiveSettings struct {
	Settings
	EncryptedKey string         `json:"encrypted_oss_key,omitempty"`
	Prior        []priorArchive `json:"retained_oss,omitempty"`
}

func (s OSSSettings) sealKey() (string, error) {
	if s.AuthMode != accessKeyMode {
		return "", nil
	}
	aead, err := archiveKeyCipher()
	if err != nil {
		return "", err
	}
	plain, err := common.Marshal(s.accessKey)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nil, nil, plain, []byte(s.destinationID()))), nil
}

func (s Settings) StoredValue() (string, error) {
	key, err := s.OSS.sealKey()
	if err != nil {
		return "", err
	}
	record := storedArchiveSettings{Settings: s, EncryptedKey: key}
	record.OSS.CredentialsConfigured = false
	for _, old := range s.prior {
		old.OSS.CredentialsConfigured = false
		old.EncryptedKey, err = old.OSS.sealKey()
		if err != nil {
			return "", err
		}
		record.Prior = append(record.Prior, old)
	}
	data, err := common.Marshal(record)
	return string(data), err
}

func ParseStoredSettings(value string) (Settings, error) {
	cfg, err := ParseSettings(value)
	if err != nil {
		return cfg, err
	}
	var stored storedArchiveSettings
	if err := common.UnmarshalJsonStr(value, &stored); err != nil || len(stored.Prior) > maxPriorArchives {
		return Settings{}, common.NewMessage("Invalid failure report OSS configuration")
	}
	if err := cfg.OSS.restoreKey(stored.EncryptedKey); err != nil {
		return Settings{}, err
	}
	if err := cfg.restoreArchives(stored.Prior); err != nil {
		return Settings{}, err
	}
	return cfg, nil
}

func (s *OSSSettings) restoreKey(encrypted string) error {
	if s.AuthMode != accessKeyMode {
		return nil
	}
	aead, err := archiveKeyCipher()
	if err != nil {
		return err
	}
	badKey := common.NewMessage("Could not decrypt the saved OSS credentials")
	sealed, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return badKey
	}
	plain, err := aead.Open(nil, nil, sealed, []byte(s.destinationID()))
	if err != nil || common.Unmarshal(plain, &s.accessKey) != nil || !s.accessKey.valid() {
		return badKey
	}
	s.CredentialsConfigured = true
	return nil
}
