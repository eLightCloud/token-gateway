package model

// OrganizationInvoiceExportContext contains the unmasked identity data that is
// available only to the authorized Invoice CSV export path.
type OrganizationInvoiceExportContext struct {
	OrganizationName    string
	AccountDisplayNames map[int]string
}

// The public response contains masked names only. Names for authorized CSV
// downloads come from the same publication; older snapshots carry no raw name.
func (inv *OrganizationInvoice) SetExportOrganization(name string) {
	inv.exportOrganizationName = name
}

func (inv *OrganizationInvoice) ExportContext() *OrganizationInvoiceExportContext {
	names := make(map[int]string, len(inv.Accounts))
	for _, a := range inv.Accounts {
		names[a.UserId] = a.exportName
	}
	return &OrganizationInvoiceExportContext{OrganizationName: inv.exportOrganizationName, AccountDisplayNames: names}
}
