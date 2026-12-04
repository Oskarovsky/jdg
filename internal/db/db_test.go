package db

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotParts(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal("open", err)
	}
	p, err := d.Profile(1)
	if err != nil {
		t.Fatal("profile", err)
	}
	t.Log("profile ok", p.TaxForm)
	year := time.Now().Year()
	totals, cashY, err := d.YearTotals(1, year)
	if err != nil {
		t.Fatal("yeartotals", err)
	}
	t.Log("totals", totals, cashY)
	cash, err := d.AllTimeCash(1)
	if err != nil {
		t.Fatal("cash", err)
	}
	t.Log("cash", cash)
	payments, err := d.ListTaxPayments(1, year)
	if err != nil {
		t.Fatal("payments", err)
	}
	t.Log("payments", len(payments))
	var allTaxPaid float64
	err = d.Get(&allTaxPaid, `SELECT COALESCE(SUM(amount),0) FROM tax_payments WHERE user_id=?`, int64(1))
	if err != nil {
		t.Fatal("alltax", err)
	}
	t.Log("alltax", allTaxPaid)
	_, _, _, err = d.Snapshot(1)
	if err != nil {
		t.Fatal("snapshot", err)
	}
}
