package model

import (
	"cmp"
	"container/heap"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"slices"

	"github.com/QuantumNous/new-api/common"
)

const BillingStatementPageSize = 50

// Keep only the requested page and its predecessors in memory. A version
// covers the entire visible row multiset, including rows outside that page.
type billingStatementRows struct {
	items statementRowHeap
	keep  int
	count int
	sum   [4]uint64
	err   error
}

func (s *BillingStatement) addRow(row BillingStatementRow) {
	if row.Kind == "settle" && row.PricingStatus != "not_applicable" && len(row.Usage) > 0 {
		s.Usage = addBillingStatementUsage(s.Usage, row.Usage)
	}
	p := s.versionRows
	if p == nil {
		s.Items = append(s.Items, row)
		return
	}
	value, err := common.Marshal(row)
	if err != nil {
		p.err = err
		return
	}
	digest := sha256.Sum256(value)
	var carry uint64
	for i := range p.sum {
		p.sum[i], carry = bits.Add64(p.sum[i], binary.LittleEndian.Uint64(digest[i*8:]), carry)
	}
	p.count++
	if p.count > billingStatementLimit {
		return
	}
	if p.keep == 0 {
		s.Items = append(s.Items, row)
	} else if len(p.items) < p.keep {
		heap.Push(&p.items, row)
	} else if compareBillingStatementRow(row, p.items[0]) < 0 {
		p.items[0] = row
		heap.Fix(&p.items, 0)
	}
}

func (s *BillingStatement) finishVersion(filter BillingStatementFilter) error {
	p := s.versionRows
	if p.err != nil {
		return p.err
	}
	if p.count > billingStatementLimit {
		return ErrBillingReadLimit
	}
	manifest, err := common.Marshal([]any{filter, s.Totals, s.Customers, s.LoggingEnabled, s.Balance, s.Reserved, s.ProjectionRevision, p.count, p.sum})
	if err != nil {
		return err
	}
	digest := sha256.Sum256(manifest)
	s.Version = "v2-" + hex.EncodeToString(digest[:])
	if p.keep > 0 && len(p.items) > 0 {
		s.Items = p.items
	}
	slices.SortFunc(s.Items, compareBillingStatementRow)
	return nil
}

type statementRowHeap []BillingStatementRow

func (h statementRowHeap) Len() int           { return len(h) }
func (h statementRowHeap) Less(i, j int) bool { return compareBillingStatementRow(h[i], h[j]) > 0 }
func (h statementRowHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *statementRowHeap) Push(v any)        { *h = append(*h, v.(BillingStatementRow)) }
func (h *statementRowHeap) Pop() any {
	rows := *h
	last := len(rows) - 1
	value := rows[last]
	rows[last] = BillingStatementRow{}
	*h = rows[:last]
	return value
}

func compareBillingStatementRow(a, b BillingStatementRow) int {
	if order := cmp.Compare(b.At, a.At); order != 0 {
		return order
	}
	if order := cmp.Compare(b.Request, a.Request); order != 0 {
		return order
	}
	if order := cmp.Compare(b.Operation, a.Operation); order != 0 {
		return order
	}
	if order := cmp.Compare(b.Customer, a.Customer); order != 0 {
		return order
	}
	if order := cmp.Compare(b.Model, a.Model); order != 0 {
		return order
	}
	if order := cmp.Compare(b.Channel, a.Channel); order != 0 {
		return order
	}
	if order := cmp.Compare(b.Kind, a.Kind); order != 0 {
		return order
	}
	return cmp.Compare(b.RefundNumber, a.RefundNumber)
}
