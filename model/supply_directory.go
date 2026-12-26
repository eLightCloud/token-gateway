package model

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// These private records never enter the public option map. The supplier record
// serializes address changes and channel assignments across gateway instances.
const suppliersKey = "supply.directory"
const catalogKey = "supply.catalog"

type SupplierAddress struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type Supplier struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Alias     string            `json:"alias"`
	Console   string            `json:"console"`
	Remark    string            `json:"remark"`
	Addresses []SupplierAddress `json:"addresses"`
}

type SupplyBinding struct {
	Supplier string `json:"supplier"`
	Address  string `json:"address"`
}

type SupplyDirectory struct {
	Revision  string                `json:"revision"`
	Suppliers []Supplier            `json:"suppliers"`
	Bindings  map[int]SupplyBinding `json:"bindings"`
}

type SupplierChange struct {
	Supplier Supplier `json:"supplier"`
	Revision string   `json:"revision"`
	Remove   bool     `json:"remove"`
	Confirm  []int    `json:"confirm"`
}

type CatalogDetails struct {
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	Tags        string `json:"tags"`
	Brand       string `json:"brand"`
	Hidden      bool   `json:"hidden"`
}

func privateDirectoryKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case suppliersKey, catalogKey:
		return true
	}
	return false
}

func readDirectory(tx *gorm.DB, key string, lock bool, value any) error {
	row := Option{Key: key}
	if lock {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		tx = lockForUpdate(tx)
	}
	err := tx.Where(&Option{Key: key}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && !lock {
		return nil
	}
	if err != nil || row.Value == "" {
		return err
	}
	return common.UnmarshalJsonStr(row.Value, value)
}

func writeDirectory(tx *gorm.DB, key string, value any) error {
	data, err := common.Marshal(value)
	if err != nil {
		return err
	}
	return tx.Model(&Option{}).Where(&Option{Key: key}).Update("value", string(data)).Error
}

func CatalogOverrides() (map[string]CatalogDetails, error) {
	data := map[string]CatalogDetails{}
	err := readDirectory(DB, catalogKey, false, &data)
	return data, err
}

func UpdateCatalogDetails(id string, details CatalogDetails) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		data := map[string]CatalogDetails{}
		if err := readDirectory(tx, catalogKey, true, &data); err != nil {
			return err
		}
		data[id] = details
		return writeDirectory(tx, catalogKey, data)
	})
}

func LoadSuppliers(tx *gorm.DB, lock bool) (SupplyDirectory, error) {
	d := SupplyDirectory{Suppliers: []Supplier{}, Bindings: map[int]SupplyBinding{}}
	err := readDirectory(tx, suppliersKey, lock, &d)
	return d, err
}

func (d SupplyDirectory) address(b SupplyBinding) string {
	for _, s := range d.Suppliers {
		if s.ID != b.Supplier {
			continue
		}
		for _, a := range s.Addresses {
			if a.ID == b.Address {
				return a.URL
			}
		}
	}
	return ""
}

func supplierURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#\\") {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(u.String(), "/")
}

func (d *SupplyDirectory) apply(change SupplierChange) error {
	s := change.Supplier
	i := slices.IndexFunc(d.Suppliers, func(v Supplier) bool { return v.ID == s.ID })
	if d.Revision != change.Revision || (i < 0 && (s.ID != "" || change.Remove)) {
		return common.NewMessage("Supplier data changed. Reload and try again.")
	}
	if change.Remove {
		d.Suppliers = slices.Delete(d.Suppliers, i, i+1)
		return nil
	}
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || len(s.Addresses) == 0 {
		return common.NewMessage("Supplier name and API addresses are required")
	}
	for _, v := range d.Suppliers {
		if v.ID != s.ID && strings.EqualFold(s.Name, v.Name) {
			return common.NewMessage("Supplier name already exists")
		}
	}
	if s.Console != "" {
		s.Console = supplierURL(s.Console)
		if s.Console == "" {
			return common.NewMessage("Invalid supplier URL")
		}
	}
	ids, urls := map[string]bool{}, map[string]bool{}
	for j, a := range s.Addresses {
		a.Name = strings.TrimSpace(a.Name)
		a.URL = supplierURL(a.URL)
		if a.ID == "" {
			a.ID = uuid.NewString()
		} else if d.address(SupplyBinding{s.ID, a.ID}) == "" {
			return common.NewMessage("Invalid supplier address")
		}
		if a.Name == "" || a.URL == "" || a.URL == s.Console || ids[a.ID] || urls[a.URL] {
			return common.NewMessage("Check address names and URLs. Each URL must be valid and unique.")
		}
		ids[a.ID], urls[a.URL] = true, true
		s.Addresses[j] = a
	}
	if i < 0 {
		s.ID = uuid.NewString()
		d.Suppliers = append(d.Suppliers, s)
	} else {
		d.Suppliers[i] = s
	}
	return nil
}

func SaveSupplier(change SupplierChange) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		d, err := LoadSuppliers(tx, true)
		if err != nil {
			return err
		}
		previous := d
		d.Suppliers = slices.Clone(d.Suppliers)
		if err = d.apply(change); err != nil {
			return err
		}
		var live []int
		if err = tx.Model(&Channel{}).Pluck("id", &live).Error; err != nil {
			return err
		}
		bindings := map[int]SupplyBinding{}
		affected := []int{}
		updates := map[string][]int{}
		for _, id := range live {
			b, ok := d.Bindings[id]
			if !ok {
				continue
			}
			bindings[id] = b
			next := d.address(b)
			if next == "" {
				return common.NewMessage("Move linked channels before removing this address or supplier")
			}
			if next != previous.address(b) {
				affected = append(affected, id)
				updates[next] = append(updates[next], id)
			}
		}
		slices.Sort(affected)
		slices.Sort(change.Confirm)
		if !slices.Equal(affected, change.Confirm) {
			return common.NewMessage("Review and confirm all affected channels")
		}
		for address, ids := range updates {
			if err = tx.Model(&Channel{}).Where("id IN ?", ids).Update("base_url", address).Error; err != nil {
				return err
			}
		}
		d.Revision = uuid.NewString()
		d.Bindings = bindings
		return writeDirectory(tx, suppliersKey, d)
	})
}

func (d SupplyDirectory) ValidateBinding(c *Channel) error {
	if c.Supply == nil {
		return common.NewMessage("Select a supplier and API address")
	}
	endpoint := d.address(*c.Supply)
	if endpoint == "" || c.BaseURL == nil || *c.BaseURL != endpoint {
		return common.NewMessage("Invalid supplier address")
	}
	return nil
}

func bindChannels(tx *gorm.DB, channels []Channel) error {
	d, err := LoadSuppliers(tx, true)
	if err != nil {
		return err
	}
	for i := range channels {
		c := &channels[i]
		if err = d.ValidateBinding(c); err != nil {
			return err
		}
		d.Bindings[c.Id] = *c.Supply
	}
	d.Revision = uuid.NewString()
	return writeDirectory(tx, suppliersKey, d)
}

// UpdateConfiguration serializes a credential change with address validation
// and routing updates. Lock the directory before the channel, like SaveSupplier.
func (channel *Channel) UpdateConfiguration(original *Channel, changeKey func(string) (string, error)) error {
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		lock := sqliteChannelKeyLock(channel.Id)
		lock.Lock()
		defer lock.Unlock()
	}
	var saved Channel
	err := DB.Transaction(func(tx *gorm.DB) error {
		if channel.Supply != nil {
			if err := bindChannels(tx, []Channel{*channel}); err != nil {
				return err
			}
		}
		var stored Channel
		if err := lockForUpdate(tx).First(&stored, channel.Id).Error; err != nil {
			return err
		}
		if original != nil && stored.GetBaseURL() != original.GetBaseURL() {
			return common.NewMessage("Supplier data changed. Reload and try again.")
		}
		update := tx.Model(channel)
		if changeKey == nil {
			update = update.Omit("key")
		} else {
			next, err := changeKey(stored.Key)
			if err != nil {
				return err
			}
			channel.Key = next
			stored.Key = next
		}
		if channel.ChannelInfo.IsMultiKey {
			size := len(stored.GetKeys())
			channel.ChannelInfo.MultiKeySize = size
			for index := range channel.ChannelInfo.MultiKeyStatusList {
				if index >= size {
					delete(channel.ChannelInfo.MultiKeyStatusList, index)
				}
			}
		}
		if err := update.Updates(channel).Error; err != nil {
			return err
		}
		if err := tx.First(&saved, channel.Id).Error; err != nil {
			return err
		}
		return saved.UpdateAbilities(tx)
	})
	if err != nil {
		return err
	}
	saved.Supply = channel.Supply
	*channel = saved
	// The controller reloads the complete channel after commit. Publishing
	// the key alone could send it to the old cached address.
	BumpSyncTopic(SyncTopicChannels)
	return nil
}

func supplierChannelMatches(keyword string) ([]int, error) {
	d, err := LoadSuppliers(DB, false)
	if err != nil {
		return nil, err
	}
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	matched := map[string]bool{}
	for _, s := range d.Suppliers {
		if strings.Contains(strings.ToLower(s.Name), keyword) || strings.Contains(strings.ToLower(s.Alias), keyword) {
			matched[s.ID] = true
		}
	}
	var ids []int
	for id, b := range d.Bindings {
		if matched[b.Supplier] {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
