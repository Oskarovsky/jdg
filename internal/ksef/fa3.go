package ksef

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// Minimal FA(3) fields needed for cashflow.
type FA3 struct {
	XMLName xml.Name `xml:"Faktura"`
	Naglowek struct {
		DataWytworzeniaFa string `xml:"DataWytworzeniaFa"`
	} `xml:"Naglowek"`
	Podmiot1 struct {
		DaneIdentyfikacyjne struct {
			NIP  string `xml:"NIP"`
			Nazwa string `xml:"Nazwa"`
		} `xml:"DaneIdentyfikacyjne"`
	} `xml:"Podmiot1"`
	Podmiot2 struct {
		DaneIdentyfikacyjne struct {
			NIP  string `xml:"NIP"`
			Nazwa string `xml:"Nazwa"`
		} `xml:"DaneIdentyfikacyjne"`
	} `xml:"Podmiot2"`
	Fa struct {
		KodWaluty string `xml:"KodWaluty"`
		P1        string `xml:"P_1"` // issue date
		P2        string `xml:"P_2"` // invoice number
		P13_1     string `xml:"P_13_1"`
		P14_1     string `xml:"P_14_1"`
		P15       string `xml:"P_15"` // gross
	} `xml:"Fa"`
}

type ParsedInvoice struct {
	InvoiceNumber    string
	IssueDate        string
	SellerNIP        string
	SellerName       string
	BuyerNIP         string
	BuyerName        string
	NetAmount        float64
	VATAmount        float64
	GrossAmount      float64
	Currency         string
}

func ParseFA3(xmlBytes []byte) (*ParsedInvoice, error) {
	// strip default xmlns noise by replacing common prefixes loosely
	s := string(xmlBytes)
	s = strings.ReplaceAll(s, `xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/"`, "")
	s = strings.ReplaceAll(s, `xmlns="http://crd.gov.pl/wzor/2023/06/29/12648/"`, "")
	var doc FA3
	if err := xml.Unmarshal([]byte(s), &doc); err != nil {
		return nil, fmt.Errorf("fa3 xml: %w", err)
	}
	net := firstFloat(doc.Fa.P13_1)
	vat := firstFloat(doc.Fa.P14_1)
	gross := firstFloat(doc.Fa.P15)
	if gross == 0 && (net != 0 || vat != 0) {
		gross = net + vat
	}
	date := doc.Fa.P1
	if len(date) >= 10 {
		date = date[:10]
	}
	return &ParsedInvoice{
		InvoiceNumber: strings.TrimSpace(doc.Fa.P2),
		IssueDate:     date,
		SellerNIP:     strings.TrimSpace(doc.Podmiot1.DaneIdentyfikacyjne.NIP),
		SellerName:    strings.TrimSpace(doc.Podmiot1.DaneIdentyfikacyjne.Nazwa),
		BuyerNIP:      strings.TrimSpace(doc.Podmiot2.DaneIdentyfikacyjne.NIP),
		BuyerName:     strings.TrimSpace(doc.Podmiot2.DaneIdentyfikacyjne.Nazwa),
		NetAmount:     net,
		VATAmount:     vat,
		GrossAmount:   gross,
		Currency:      strings.TrimSpace(doc.Fa.KodWaluty),
	}, nil
}

func firstFloat(vals ...string) float64 {
	for _, v := range vals {
		v = strings.TrimSpace(strings.ReplaceAll(v, ",", "."))
		if v == "" {
			continue
		}
		f, err := strconv.ParseFloat(v, 64)
		if err == nil {
			return f
		}
	}
	return 0
}

// KindForNIP returns income if ourNIP is seller, expense if buyer.
func KindForNIP(ourNIP string, inv *ParsedInvoice) string {
	our := digitsOnly(ourNIP)
	if our != "" && digitsOnly(inv.SellerNIP) == our {
		return "income"
	}
	return "expense"
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
