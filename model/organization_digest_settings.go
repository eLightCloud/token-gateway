package model

import (
	"context"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm/clause"
)

const organizationDigestOption = "OrganizationUsageDigest"
const OrganizationDigestKind = "organization_digest"

type OrganizationDigestSettings struct {
	Enabled   bool   `json:"enabled"`
	Recipient string `json:"recipient"`
	SendAt    string `json:"send_at"`
}

const organizationDigestRecipient = "xiexingyu@elightcloud.com.cn"

// Install the requested schedule only for the matching, configured Graph
// mailbox. An explicit administrator edit (including disabling it) wins.
func ProvisionOrganizationDigest(ctx context.Context, sender common.EmailDeliveryOptions) error {
	microsoft := sender.Microsoft
	if sender.AuthMode != common.EmailAuthMicrosoft ||
		!strings.EqualFold(microsoft.TenantID, "11efbf8b-597a-472f-a9bb-64364c05af26") ||
		!strings.EqualFold(microsoft.ClientID, "fa8cfd57-4330-4334-9612-74f1d9c0538a") ||
		!strings.EqualFold(microsoft.Mailbox, "contact@elightcloud.com") {
		return nil
	}
	settings := OrganizationDigestSettings{Enabled: true, Recipient: organizationDigestRecipient, SendAt: "21:00"}
	data, err := common.Marshal(settings)
	if err != nil {
		return err
	}
	var row Option
	return DB.WithContext(ctx).Where(&Option{Key: organizationDigestOption}).
		Attrs(Option{Value: string(data)}).Clauses(clause.OnConflict{DoNothing: true}).FirstOrCreate(&row).Error
}

func (s OrganizationDigestSettings) Validate() error {
	if !common.ValidEmailDeliveryAddress(s.Recipient) {
		return common.NewMessage("Invalid administrator email address")
	}
	t, err := time.Parse("15:04", s.SendAt)
	if err != nil || t.Format("15:04") != s.SendAt {
		return common.NewMessage("Enter a send time in HH:mm format")
	}
	return nil
}

func LoadOrganizationDigestSettings(ctx context.Context) (OrganizationDigestSettings, error) {
	settings := OrganizationDigestSettings{Recipient: organizationDigestRecipient, SendAt: "21:00"}
	var option Option
	result := DB.WithContext(ctx).Where(&Option{Key: organizationDigestOption}).Limit(1).Find(&option)
	if result.Error != nil || result.RowsAffected == 0 {
		return settings, result.Error
	}
	if err := common.UnmarshalJsonStr(option.Value, &settings); err != nil {
		return settings, err
	}
	return settings, settings.Validate()
}

func SaveOrganizationDigestSettings(ctx context.Context, settings OrganizationDigestSettings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	data, err := common.Marshal(settings)
	if err != nil {
		return err
	}
	return DB.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(&Option{Key: organizationDigestOption, Value: string(data)}).Error
}
