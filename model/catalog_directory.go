package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/setting/model_visibility"
)

type CatalogSource struct {
	Channel int    `json:"channel"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
}

type DirectoryModel struct {
	ID string `json:"id"`
	CatalogDetails
	Manufacturer string                  `json:"manufacturer"`
	Icon         string                  `json:"icon"`
	Region       model_visibility.Region `json:"region"`
	Sources      []CatalogSource         `json:"sources"`
	Available    bool                    `json:"available"`
	Visitor      bool                    `json:"visitor"`
}

type DirectoryChannel struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Models  []string `json:"models"`
}

type ModelDirectory struct {
	Channels      []DirectoryChannel         `json:"channels"`
	Models        map[string]*DirectoryModel `json:"models"`
	Manufacturers []string                   `json:"manufacturers"`
	Vendors       []PricingVendor            `json:"-"`
	Pricing       []Pricing                  `json:"-"`
}

func manufacturer(name string) string {
	name = strings.ToLower(name)
	if strings.Contains(name, "seedance") || strings.Contains(name, "seedream") {
		return "字节跳动"
	}
	best := ""
	for pattern := range defaultVendorRules {
		if (len(pattern) > len(best) || len(pattern) == len(best) && pattern < best) && strings.Contains(name, pattern) {
			best = pattern
		}
	}
	return defaultVendorRules[best]
}

// BuildModelDirectory projects the configured public IDs without mutating the
// pricing cache. Only Pricing and Vendors may be sent to the public catalog.
func BuildModelDirectory(pricing []Pricing, vendors []PricingVendor) (ModelDirectory, error) {
	d := ModelDirectory{Channels: []DirectoryChannel{}, Models: map[string]*DirectoryModel{}, Vendors: slices.Clone(vendors), Pricing: []Pricing{}}
	overrides, err := CatalogOverrides()
	if err != nil {
		return d, err
	}
	var channels []Channel
	if err := DB.Select("id", "name", "status", "models", "model_mapping").Order("id").Find(&channels).Error; err != nil {
		return d, err
	}
	for _, c := range channels {
		var mapping map[string]string
		raw := c.GetModelMapping()
		valid := raw == "" || common.UnmarshalJsonStr(raw, &mapping) == nil
		ch := DirectoryChannel{ID: c.Id, Name: c.Name, Enabled: c.Status == common.ChannelStatusEnabled, Models: []string{}}
		seen := map[string]bool{}
		for _, id := range c.GetModels() {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ch.Models = append(ch.Models, id)
			m := d.Models[id]
			if m == nil {
				m = &DirectoryModel{ID: id}
				d.Models[id] = m
			}
			target, _, mappingErr := ResolveChannelMapping(mapping, id)
			enabled := ch.Enabled && valid && mappingErr == nil && target != ""
			m.Sources = append(m.Sources, CatalogSource{c.Id, target, enabled})
			m.Available = m.Available || enabled
		}
		d.Channels = append(d.Channels, ch)
	}
	byID := map[int]string{}
	byName := map[string]PricingVendor{}
	for _, v := range vendors {
		byID[v.ID] = v.Name
		byName[v.Name] = v
	}
	for name, id := range defaultVendorDisplayIDs {
		if _, ok := byName[name]; !ok {
			byName[name] = PricingVendor{ID: id, Name: name, Icon: getDefaultVendorIcon(name)}
		}
	}
	d.Manufacturers = slices.Sorted(maps.Keys(byName))
	legacy := map[string]Pricing{}
	for _, p := range pricing {
		legacy[p.ModelName] = p
		// Enhanced Seedance IDs are generated from a configured base channel.
		if base, enhanced := seedanceenhance.SplitEnhanced(p.ModelName); enhanced && d.Models[p.ModelName] == nil && d.Models[base] != nil {
			source := d.Models[base]
			d.Models[p.ModelName] = &DirectoryModel{ID: p.ModelName, Sources: slices.Clone(source.Sources), Available: source.Available}
		}
	}
	settings := model_visibility.Current()
	used := map[int]bool{}
	for _, m := range d.Models {
		p := legacy[m.ID]
		details, ok := overrides[m.ID]
		if !ok {
			details = CatalogDetails{Description: p.Description, Tags: p.Tags}
		}
		m.CatalogDetails = details
		brands := map[string]bool{}
		for _, source := range m.Sources {
			if source.Target != "" {
				if brand := manufacturer(source.Target); brand != "" {
					brands[brand] = true
				}
			}
		}
		if len(brands) == 0 {
			m.Manufacturer = byID[p.VendorID]
			if m.Manufacturer == "" {
				m.Manufacturer = manufacturer(m.ID)
			}
		} else if len(brands) == 1 {
			for name := range brands {
				m.Manufacturer = name
			}
		}
		if details.Brand != "" {
			m.Manufacturer = details.Brand
		}
		vendor := byName[m.Manufacturer]
		m.Icon = vendor.Icon
		if m.Icon == "" {
			m.Icon = getDefaultVendorIcon(m.Manufacturer)
		}
		m.Region = settings.ClassifyVendor(m.Manufacturer).Region
		if _, exists := byID[vendor.ID]; !exists && vendor.Name != "" && !used[vendor.ID] {
			d.Vendors = append(d.Vendors, vendor)
			used[vendor.ID] = true
		}
	}
	for _, p := range pricing {
		m := d.Models[p.ModelName]
		if m == nil || !m.Available || m.Hidden {
			continue
		}
		p.Description, p.Tags = m.Description, m.Tags
		if byID[p.VendorID] != m.Manufacturer {
			p.Icon = m.Icon
			p.VendorID = byName[m.Manufacturer].ID
		}
		d.Pricing = append(d.Pricing, p)
	}
	return d, nil
}
