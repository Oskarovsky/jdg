package ksef

import (
	"context"
	"fmt"
	"time"
)

// InvoiceSink persists a KSeF invoice as cashflow transaction.
type InvoiceSink interface {
	ImportKSeFInvoice(userID int64, inv ImportedInvoice) (created bool, err error)
}

type ImportedInvoice struct {
	KSeFNumber       string
	InvoiceNumber    string
	Kind             string
	IssueDate        string
	NetAmount        float64
	VATAmount        float64
	CounterpartyNIP  string
	CounterpartyName string
}

type SyncResult struct {
	SalesFound     int
	PurchasesFound int
	Created        int
	Skipped        int
}

// SyncMetadata pulls Subject1 (sales) + Subject2 (purchases) for the last `days` and imports new ones.
func SyncMetadata(ctx context.Context, c *Client, userID int64, ourNIP string, days int, sink func(ImportedInvoice) (bool, error)) (SyncResult, error) {
	if days < 1 {
		days = 90
	}
	to := time.Now()
	from := to.AddDate(0, 0, -days)
	var res SyncResult

	sales, err := c.QuerySubject(ctx, "Subject1", from, to)
	if err != nil {
		return res, fmt.Errorf("sprzedaż (Subject1): %w", err)
	}
	res.SalesFound = len(sales)
	for _, m := range sales {
		inv := metaToImport(m, "income", ourNIP)
		created, err := sink(inv)
		if err != nil {
			return res, err
		}
		if created {
			res.Created++
		} else {
			res.Skipped++
		}
	}

	buys, err := c.QuerySubject(ctx, "Subject2", from, to)
	if err != nil {
		return res, fmt.Errorf("zakup (Subject2): %w", err)
	}
	res.PurchasesFound = len(buys)
	for _, m := range buys {
		inv := metaToImport(m, "expense", ourNIP)
		created, err := sink(inv)
		if err != nil {
			return res, err
		}
		if created {
			res.Created++
		} else {
			res.Skipped++
		}
	}
	return res, nil
}

func metaToImport(m InvoiceMeta, kind, ourNIP string) ImportedInvoice {
	issue := m.IssueDate
	if len(issue) >= 10 {
		issue = issue[:10]
	}
	cpNIP, cpName := m.Buyer.Identifier.Value, m.Buyer.Name
	if kind == "expense" {
		cpNIP, cpName = m.Seller.NIP, m.Seller.Name
	}
	_ = ourNIP
	return ImportedInvoice{
		KSeFNumber:       m.KSeFNumber,
		InvoiceNumber:    m.InvoiceNumber,
		Kind:             kind,
		IssueDate:        issue,
		NetAmount:        m.NetAmount,
		VATAmount:        m.VATAmount,
		CounterpartyNIP:  cpNIP,
		CounterpartyName: cpName,
	}
}

func FromFA3(xml []byte, ourNIP string) (ImportedInvoice, error) {
	p, err := ParseFA3(xml)
	if err != nil {
		return ImportedInvoice{}, err
	}
	kind := KindForNIP(ourNIP, p)
	cpNIP, cpName := p.BuyerNIP, p.BuyerName
	if kind == "expense" {
		cpNIP, cpName = p.SellerNIP, p.SellerName
	}
	ksefNo := "xml-" + digitsOnly(p.InvoiceNumber) + "-" + p.IssueDate
	if p.InvoiceNumber == "" {
		ksefNo = fmt.Sprintf("xml-%s-%.2f", p.IssueDate, p.GrossAmount)
	}
	return ImportedInvoice{
		KSeFNumber:       ksefNo,
		InvoiceNumber:    p.InvoiceNumber,
		Kind:             kind,
		IssueDate:        p.IssueDate,
		NetAmount:        p.NetAmount,
		VATAmount:        p.VATAmount,
		CounterpartyNIP:  cpNIP,
		CounterpartyName: cpName,
	}, nil
}
