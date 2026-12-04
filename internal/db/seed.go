package db

import (
	"fmt"
	"time"
)

func (d *DB) EnsureDemo() error {
	var n int
	if err := d.Get(&n, `SELECT COUNT(*) FROM users`); err != nil {
		return err
	}
	if n > 0 {
		// backfill PKD on older demo profiles
		_, _ = d.Exec(`UPDATE profiles SET pkd_codes=?, business_desc=?
			WHERE user_id IN (SELECT id FROM users WHERE email='demo@jdg.pl')
			  AND (pkd_codes='' OR pkd_codes IS NULL)`,
			"62.01.Z, 62.02.Z, 63.11.Z",
			"Usługi programistyczne, utrzymanie systemów, konsultacje IT dla firm.",
		)
		return nil
	}
	hash, err := HashPassword("demo")
	if err != nil {
		return err
	}
	res, err := d.Exec(`INSERT INTO users (email, password_hash, name) VALUES (?, ?, ?)`,
		"demo@jdg.pl", hash, "Demo JDG")
	if err != nil {
		return err
	}
	uid, _ := res.LastInsertId()
	_, err = d.Exec(`
		INSERT INTO profiles (
			user_id, business_name, nip, tax_form, ryczalt_rate, pit_period,
			vat_payer, zus_spoleczne_monthly, zus_zdrowotne_monthly, safety_buffer,
			pkd_codes, business_desc
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uid, "Demo Studio IT", "5252445767", "ryczalt", 12.0, "monthly",
		1, 1600.0, 461.66, 2500.0,
		"62.01.Z, 62.02.Z, 63.11.Z",
		"Usługi programistyczne, utrzymanie systemów, konsultacje IT dla firm.",
	)
	if err != nil {
		return err
	}

	now := time.Now()
	year := now.Year()
	seedTx := []struct {
		kind, cat, note, day string
		net, vat             float64
		deduct               int
	}{
		{"income", "usługi", "Faktura FV/01 — utrzymanie", fmt.Sprintf("%04d-01-15", year), 8000, 1840, 1},
		{"income", "usługi", "Faktura FV/02 — projekt", fmt.Sprintf("%04d-02-10", year), 12000, 2760, 1},
		{"income", "usługi", "Faktura FV/03 — konsultacje", fmt.Sprintf("%04d-03-05", year), 6500, 1495, 1},
		{"expense", "sprzęt", "Monitor + uchwyt", fmt.Sprintf("%04d-01-20", year), 1800, 414, 1},
		{"expense", "software", "GitHub + tools", fmt.Sprintf("%04d-02-01", year), 320, 73.6, 1},
		{"expense", "biuro", "Coworking", fmt.Sprintf("%04d-02-28", year), 900, 207, 1},
		{"expense", "prywatne", "Nowy rower (niekoszt)", fmt.Sprintf("%04d-03-01", year), 2500, 0, 0},
		{"income", "usługi", "Faktura FV/04 — retainer", fmt.Sprintf("%04d-03-18", year), 9000, 2070, 1},
	}
	for _, t := range seedTx {
		if _, err := d.Exec(`
			INSERT INTO transactions (user_id, kind, amount_net, vat_amount, category, tax_deductible, occurred_on, note)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			uid, t.kind, t.net, t.vat, t.cat, t.deduct, t.day, t.note,
		); err != nil {
			return err
		}
	}
	_, err = d.Exec(`
		INSERT INTO tax_payments (user_id, kind, amount, paid_on, period_label, note)
		VALUES (?, 'pit', 960, ?, '01', 'Zaliczka ryczałt styczeń'),
		       (?, 'zus', 2061.66, ?, '01', 'ZUS styczeń'),
		       (?, 'vat', 1426, ?, '01', 'VAT styczeń')`,
		uid, fmt.Sprintf("%04d-02-20", year),
		uid, fmt.Sprintf("%04d-02-20", year),
		uid, fmt.Sprintf("%04d-02-25", year),
	)
	if err != nil {
		return err
	}
	_, err = d.Exec(`INSERT INTO ksef_settings (user_id, env, enabled) VALUES (?, 'test', 0)`, uid)
	return err
}
