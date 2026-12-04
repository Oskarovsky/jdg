package tax

import (
	"fmt"
	"math"
	"time"
)

// Profile holds tax settings for a JDG.
type Profile struct {
	TaxForm             string  // ryczalt | liniowy | skala
	RyczaltRate         float64 // e.g. 12.0 means 12%
	PitPeriod           string  // monthly | quarterly
	VatPayer            bool
	ZusSpoleczneMonthly float64
	ZusZdrowotneMonthly float64
	SafetyBuffer        float64
}

type Totals struct {
	IncomeNet     float64
	ExpenseNet    float64
	DeductibleNet float64
	VatCollected  float64 // VAT on income
	VatPaid       float64 // VAT on expenses
}

type Estimate struct {
	TaxForm        string
	TaxableBase    float64
	PitDueYTD      float64
	PitPaidYTD     float64
	PitRemaining   float64
	ZusMonthly     float64
	VatDue         float64
	VatPaid        float64
	VatRemaining   float64
	ReservedTotal  float64
	CashBalance    float64
	AvailableCash  float64
	EffectiveRate  float64
	Explanation    string
}

type BuyCheck struct {
	Amount        float64
	CanBuy        bool
	Available     float64
	AfterPurchase float64
	Message       string
}

type Deadline struct {
	Key         string
	Kind        string // pit | zus | vat
	Title       string
	DueOn       time.Time
	AmountHint  float64
	DaysLeft    int
	Urgent      bool
	Description string
}

func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func EstimateYear(p Profile, t Totals, pitPaid, vatPaidCash, cashBalance float64) Estimate {
	var base, pit float64
	var expl string
	switch p.TaxForm {
	case "liniowy":
		base = t.IncomeNet - t.DeductibleNet
		if base < 0 {
			base = 0
		}
		pit = base * 0.19
		expl = "Podatek liniowy 19% od dochodu (przychód − koszty podatkowe)."
	case "skala":
		base = t.IncomeNet - t.DeductibleNet
		if base < 0 {
			base = 0
		}
		pit = skalaTax(base)
		expl = "Skala podatkowa 12%/32% (uproszczenie MVP, z kwotą zmniejszającą)."
	default: // ryczalt
		base = t.IncomeNet
		rate := p.RyczaltRate / 100
		pit = base * rate
		expl = fmt.Sprintf("Ryczałt %.2f%% od przychodu (koszty nie obniżają podatku).", p.RyczaltRate)
	}
	pit = Round2(pit)
	base = Round2(base)
	pitRem := Round2(pit - pitPaid)
	if pitRem < 0 {
		pitRem = 0
	}

	vatDue := Round2(t.VatCollected - t.VatPaid)
	if vatDue < 0 {
		vatDue = 0
	}
	vatRem := Round2(vatDue - vatPaidCash)
	if vatRem < 0 {
		vatRem = 0
	}
	if !p.VatPayer {
		vatDue, vatRem = 0, 0
	}

	zus := Round2(p.ZusSpoleczneMonthly + p.ZusZdrowotneMonthly)
	reserved := Round2(pitRem + vatRem + zus + p.SafetyBuffer)
	available := Round2(cashBalance - reserved)
	eff := 0.0
	if t.IncomeNet > 0 {
		eff = Round2((pit / t.IncomeNet) * 100)
	}

	return Estimate{
		TaxForm:       p.TaxForm,
		TaxableBase:   base,
		PitDueYTD:     pit,
		PitPaidYTD:    Round2(pitPaid),
		PitRemaining:  pitRem,
		ZusMonthly:    zus,
		VatDue:        vatDue,
		VatPaid:       Round2(vatPaidCash),
		VatRemaining:  vatRem,
		ReservedTotal: reserved,
		CashBalance:   Round2(cashBalance),
		AvailableCash: available,
		EffectiveRate: eff,
		Explanation:   expl,
	}
}

func skalaTax(taxable float64) float64 {
	const threshold = 120_000.0
	const reduce = 3600.0 // uproszczenie kwoty zmniejszającej podatek
	if taxable <= 0 {
		return 0
	}
	var tax float64
	if taxable <= threshold {
		tax = taxable*0.12 - reduce
	} else {
		tax = threshold*0.12 - reduce + (taxable-threshold)*0.32
	}
	if tax < 0 {
		return 0
	}
	return tax
}

func CanBuy(est Estimate, amount float64) BuyCheck {
	amount = Round2(amount)
	after := Round2(est.AvailableCash - amount)
	ok := amount > 0 && amount <= est.AvailableCash
	msg := ""
	if amount <= 0 {
		msg = "Podaj kwotę większą od zera."
	} else if ok {
		msg = fmt.Sprintf("Tak — po zakupie zostanie ok. %.2f zł „wolnej” gotówki (po rezerwie na podatki/ZUS/bufor).", after)
	} else {
		short := Round2(amount - est.AvailableCash)
		msg = fmt.Sprintf("Raczej nie — brakuje ok. %.2f zł do bezpiecznego zakupu (wolne: %.2f zł).", short, est.AvailableCash)
	}
	return BuyCheck{
		Amount:        amount,
		CanBuy:        ok,
		Available:     est.AvailableCash,
		AfterPurchase: after,
		Message:       msg,
	}
}

// UpcomingDeadlines builds the next PIT/ZUS/VAT due dates from today.
func UpcomingDeadlines(p Profile, est Estimate, now time.Time, months int) []Deadline {
	if months < 1 {
		months = 3
	}
	var out []Deadline
	y, m, _ := now.Date()
	loc := now.Location()

	for i := 0; i < months+1; i++ {
		ref := time.Date(y, m, 1, 0, 0, 0, 0, loc).AddDate(0, i, 0)
		// ZUS: 20th of current month for previous month contributions
		zusDue := time.Date(ref.Year(), ref.Month(), 20, 0, 0, 0, 0, loc)
		if !zusDue.Before(now.Truncate(24 * time.Hour)) {
			out = append(out, Deadline{
				Key:         fmt.Sprintf("zus-%04d-%02d", zusDue.Year(), int(zusDue.Month())),
				Kind:        "zus",
				Title:       "ZUS (składki)",
				DueOn:       zusDue,
				AmountHint:  est.ZusMonthly,
				Description: "Termin opłacenia składek społecznych i zdrowotnych.",
			})
		}

		// PIT zaliczka: 20th of month for previous month (or quarter end+20)
		if p.PitPeriod == "quarterly" {
			qm := int(ref.Month())
			if qm == 1 || qm == 4 || qm == 7 || qm == 10 {
				pitDue := time.Date(ref.Year(), ref.Month(), 20, 0, 0, 0, 0, loc)
				if !pitDue.Before(now.Truncate(24 * time.Hour)) {
					out = append(out, Deadline{
						Key:         fmt.Sprintf("pit-q-%04d-%02d", pitDue.Year(), int(pitDue.Month())),
						Kind:        "pit",
						Title:       "Zaliczka PIT (kwartał)",
						DueOn:       pitDue,
						AmountHint:  Round2(est.PitRemaining / 2), // rough split hint
						Description: "Kwartalna zaliczka na podatek dochodowy.",
					})
				}
			}
		} else {
			pitDue := time.Date(ref.Year(), ref.Month(), 20, 0, 0, 0, 0, loc)
			if !pitDue.Before(now.Truncate(24 * time.Hour)) {
				out = append(out, Deadline{
					Key:         fmt.Sprintf("pit-%04d-%02d", pitDue.Year(), int(pitDue.Month())),
					Kind:        "pit",
					Title:       "Zaliczka PIT",
					DueOn:       pitDue,
					AmountHint:  est.PitRemaining,
					Description: "Miesięczna zaliczka na podatek dochodowy (szacunek YTD − zapłacone).",
				})
			}
		}

		if p.VatPayer {
			vatDue := time.Date(ref.Year(), ref.Month(), 25, 0, 0, 0, 0, loc)
			if !vatDue.Before(now.Truncate(24 * time.Hour)) {
				out = append(out, Deadline{
					Key:         fmt.Sprintf("vat-%04d-%02d", vatDue.Year(), int(vatDue.Month())),
					Kind:        "vat",
					Title:       "VAT-7 / JPK_V7",
					DueOn:       vatDue,
					AmountHint:  est.VatRemaining,
					Description: "Deklaracja i wpłata VAT za poprzedni miesiąc.",
				})
			}
		}
	}

	// Deduplicate by key, keep soonest unique, sort by date, annotate days
	seen := map[string]bool{}
	var filtered []Deadline
	for _, d := range out {
		if seen[d.Key] {
			continue
		}
		seen[d.Key] = true
		d.DaysLeft = int(d.DueOn.Sub(now.Truncate(24*time.Hour)).Hours() / 24)
		d.Urgent = d.DaysLeft <= 7
		filtered = append(filtered, d)
	}
	// simple insertion sort by date
	for i := 1; i < len(filtered); i++ {
		j := i
		for j > 0 && filtered[j].DueOn.Before(filtered[j-1].DueOn) {
			filtered[j], filtered[j-1] = filtered[j-1], filtered[j]
			j--
		}
	}
	if len(filtered) > 12 {
		filtered = filtered[:12]
	}
	return filtered
}

func FormLabel(form string) string {
	switch form {
	case "liniowy":
		return "Podatek liniowy 19%"
	case "skala":
		return "Skala podatkowa"
	default:
		return "Ryczałt ewidencjonowany"
	}
}
