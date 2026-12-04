package db

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Oskarovsky/jdg/internal/tax"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaFS embed.FS

type DB struct {
	*sqlx.DB
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)", path)
	raw, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := raw.Ping(); err != nil {
		_ = raw.Close()
		return nil, err
	}
	schema, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(string(schema)); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	d := &DB{raw}
	if err := d.EnsureDemo(); err != nil {
		_ = raw.Close()
		return nil, err
	}
	return d, nil
}

type User struct {
	ID           int64  `db:"id"`
	Email        string `db:"email"`
	PasswordHash string `db:"password_hash"`
	Name         string `db:"name"`
}

type Profile struct {
	UserID              int64   `db:"user_id"`
	BusinessName        string  `db:"business_name"`
	NIP                 string  `db:"nip"`
	TaxForm             string  `db:"tax_form"`
	RyczaltRate         float64 `db:"ryczalt_rate"`
	PitPeriod           string  `db:"pit_period"`
	VatPayer            int     `db:"vat_payer"`
	ZusSpoleczneMonthly float64 `db:"zus_spoleczne_monthly"`
	ZusZdrowotneMonthly float64 `db:"zus_zdrowotne_monthly"`
	SafetyBuffer        float64 `db:"safety_buffer"`
	YearStartMonth      int     `db:"year_start_month"`
}

func (p Profile) TaxProfile() tax.Profile {
	return tax.Profile{
		TaxForm:             p.TaxForm,
		RyczaltRate:         p.RyczaltRate,
		PitPeriod:           p.PitPeriod,
		VatPayer:            p.VatPayer == 1,
		ZusSpoleczneMonthly: p.ZusSpoleczneMonthly,
		ZusZdrowotneMonthly: p.ZusZdrowotneMonthly,
		SafetyBuffer:        p.SafetyBuffer,
	}
}

type Transaction struct {
	ID            int64   `db:"id"`
	UserID        int64   `db:"user_id"`
	Kind          string  `db:"kind"`
	AmountNet     float64 `db:"amount_net"`
	VatAmount     float64 `db:"vat_amount"`
	Category      string  `db:"category"`
	TaxDeductible int     `db:"tax_deductible"`
	OccurredOn    string  `db:"occurred_on"`
	Note          string  `db:"note"`
	CreatedAt     string  `db:"created_at"`
}

type TaxPayment struct {
	ID          int64   `db:"id"`
	UserID      int64   `db:"user_id"`
	Kind        string  `db:"kind"`
	Amount      float64 `db:"amount"`
	PaidOn      string  `db:"paid_on"`
	PeriodLabel string  `db:"period_label"`
	Note        string  `db:"note"`
}

func (d *DB) UserByEmail(email string) (*User, error) {
	var u User
	err := d.Get(&u, `SELECT id, email, password_hash, name FROM users WHERE email = ?`, email)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (d *DB) UserByID(id int64) (*User, error) {
	var u User
	err := d.Get(&u, `SELECT id, email, password_hash, name FROM users WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (d *DB) Profile(userID int64) (*Profile, error) {
	var p Profile
	err := d.Get(&p, `SELECT * FROM profiles WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (d *DB) SaveProfile(p Profile) error {
	_, err := d.Exec(`
		UPDATE profiles SET
			business_name=?, nip=?, tax_form=?, ryczalt_rate=?, pit_period=?,
			vat_payer=?, zus_spoleczne_monthly=?, zus_zdrowotne_monthly=?,
			safety_buffer=?, year_start_month=?
		WHERE user_id=?`,
		p.BusinessName, p.NIP, p.TaxForm, p.RyczaltRate, p.PitPeriod,
		p.VatPayer, p.ZusSpoleczneMonthly, p.ZusZdrowotneMonthly,
		p.SafetyBuffer, p.YearStartMonth, p.UserID,
	)
	return err
}

func (d *DB) AddTransaction(t Transaction) error {
	_, err := d.Exec(`
		INSERT INTO transactions (user_id, kind, amount_net, vat_amount, category, tax_deductible, occurred_on, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.UserID, t.Kind, t.AmountNet, t.VatAmount, t.Category, t.TaxDeductible, t.OccurredOn, t.Note,
	)
	return err
}

func (d *DB) DeleteTransaction(userID, id int64) error {
	_, err := d.Exec(`DELETE FROM transactions WHERE id=? AND user_id=?`, id, userID)
	return err
}

func (d *DB) ListTransactions(userID int64, year int, limit int) ([]Transaction, error) {
	if limit <= 0 {
		limit = 100
	}
	start := fmt.Sprintf("%04d-01-01", year)
	end := fmt.Sprintf("%04d-12-31", year)
	var rows []Transaction
	err := d.Select(&rows, `
		SELECT * FROM transactions
		WHERE user_id=? AND occurred_on >= ? AND occurred_on <= ?
		ORDER BY occurred_on DESC, id DESC
		LIMIT ?`, userID, start, end, limit)
	return rows, err
}

func (d *DB) AddTaxPayment(p TaxPayment) error {
	_, err := d.Exec(`
		INSERT INTO tax_payments (user_id, kind, amount, paid_on, period_label, note)
		VALUES (?, ?, ?, ?, ?, ?)`,
		p.UserID, p.Kind, p.Amount, p.PaidOn, p.PeriodLabel, p.Note,
	)
	return err
}

func (d *DB) ListTaxPayments(userID int64, year int) ([]TaxPayment, error) {
	start := fmt.Sprintf("%04d-01-01", year)
	end := fmt.Sprintf("%04d-12-31", year)
	var rows []TaxPayment
	err := d.Select(&rows, `
		SELECT * FROM tax_payments
		WHERE user_id=? AND paid_on >= ? AND paid_on <= ?
		ORDER BY paid_on DESC, id DESC`, userID, start, end)
	return rows, err
}

func (d *DB) YearTotals(userID int64, year int) (tax.Totals, float64, error) {
	start := fmt.Sprintf("%04d-01-01", year)
	end := fmt.Sprintf("%04d-12-31", year)
	type agg struct {
		IncomeNet     float64 `db:"income_net"`
		ExpenseNet    float64 `db:"expense_net"`
		DeductibleNet float64 `db:"deductible_net"`
		VatCollected  float64 `db:"vat_collected"`
		VatPaid       float64 `db:"vat_paid"`
		Cash          float64 `db:"cash"`
	}
	var a agg
	err := d.Get(&a, `
		SELECT
			COALESCE(SUM(CASE WHEN kind='income' THEN amount_net ELSE 0 END), 0) AS income_net,
			COALESCE(SUM(CASE WHEN kind='expense' THEN amount_net ELSE 0 END), 0) AS expense_net,
			COALESCE(SUM(CASE WHEN kind='expense' AND tax_deductible=1 THEN amount_net ELSE 0 END), 0) AS deductible_net,
			COALESCE(SUM(CASE WHEN kind='income' THEN vat_amount ELSE 0 END), 0) AS vat_collected,
			COALESCE(SUM(CASE WHEN kind='expense' THEN vat_amount ELSE 0 END), 0) AS vat_paid,
			COALESCE(SUM(CASE WHEN kind='income' THEN amount_net+vat_amount ELSE -(amount_net+vat_amount) END), 0) AS cash
		FROM transactions
		WHERE user_id=? AND occurred_on >= ? AND occurred_on <= ?`,
		userID, start, end)
	if err != nil {
		return tax.Totals{}, 0, err
	}
	return tax.Totals{
		IncomeNet:     a.IncomeNet,
		ExpenseNet:    a.ExpenseNet,
		DeductibleNet: a.DeductibleNet,
		VatCollected:  a.VatCollected,
		VatPaid:       a.VatPaid,
	}, a.Cash, nil
}

func (d *DB) PaidByKind(userID int64, year int, kind string) (float64, error) {
	start := fmt.Sprintf("%04d-01-01", year)
	end := fmt.Sprintf("%04d-12-31", year)
	var sum float64
	err := d.Get(&sum, `
		SELECT COALESCE(SUM(amount),0) FROM tax_payments
		WHERE user_id=? AND kind=? AND paid_on >= ? AND paid_on <= ?`,
		userID, kind, start, end)
	return sum, err
}

func (d *DB) AllTimeCash(userID int64) (float64, error) {
	var cash float64
	err := d.Get(&cash, `
		SELECT COALESCE(SUM(
			CASE WHEN kind='income' THEN amount_net+vat_amount
			ELSE -(amount_net+vat_amount) END
		), 0)
		FROM transactions WHERE user_id=?`, userID)
	return cash, err
}

func (d *DB) AckDeadline(userID int64, key string) error {
	_, err := d.Exec(`
		INSERT INTO deadline_acks (user_id, deadline_key) VALUES (?, ?)
		ON CONFLICT(user_id, deadline_key) DO UPDATE SET acked_at=datetime('now')`,
		userID, key)
	return err
}

func (d *DB) AckedKeys(userID int64) (map[string]bool, error) {
	var keys []string
	err := d.Select(&keys, `SELECT deadline_key FROM deadline_acks WHERE user_id=?`, userID)
	if err != nil {
		return nil, err
	}
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m, nil
}

func (d *DB) Snapshot(userID int64) (Profile, tax.Estimate, []tax.Deadline, error) {
	p, err := d.Profile(userID)
	if err != nil {
		return Profile{}, tax.Estimate{}, nil, err
	}
	year := time.Now().Year()
	totals, _, err := d.YearTotals(userID, year)
	if err != nil {
		return *p, tax.Estimate{}, nil, err
	}
	cash, err := d.AllTimeCash(userID)
	if err != nil {
		return *p, tax.Estimate{}, nil, err
	}
	// Subtract tax payments from cash (they are not in transactions)
	payments, err := d.ListTaxPayments(userID, year)
	if err != nil {
		return *p, tax.Estimate{}, nil, err
	}
	var pitPaid, vatPaid, allPaid float64
	for _, pay := range payments {
		allPaid += pay.Amount
		switch pay.Kind {
		case "pit":
			pitPaid += pay.Amount
		case "vat":
			vatPaid += pay.Amount
		}
	}
	// Also subtract prior-year payments from cash? For MVP: subtract all tax_payments ever
	var allTaxPaid float64
	_ = d.Get(&allTaxPaid, `SELECT COALESCE(SUM(amount),0) FROM tax_payments WHERE user_id=?`, userID)
	cash = cash - allTaxPaid

	est := tax.EstimateYear(p.TaxProfile(), totals, pitPaid, vatPaid, cash)
	_ = allPaid
	deadlines := tax.UpcomingDeadlines(p.TaxProfile(), est, time.Now(), 4)
	acked, _ := d.AckedKeys(userID)
	var open []tax.Deadline
	for _, dl := range deadlines {
		if !acked[dl.Key] {
			open = append(open, dl)
		}
	}
	return *p, est, open, nil
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}
