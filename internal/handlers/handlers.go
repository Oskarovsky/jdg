package handlers

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"github.com/Oskarovsky/jdg/internal/auth"
	"github.com/Oskarovsky/jdg/internal/db"
	"github.com/Oskarovsky/jdg/internal/kup"
	"github.com/Oskarovsky/jdg/internal/tax"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	DB     *db.DB
	Tmpl   *template.Template
	Secret string
	Secure bool
	AI     kup.AIClient
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.Tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), 500)
	}
}

func (h *Handler) Landing(w http.ResponseWriter, r *http.Request) {
	h.render(w, "landing.html", nil)
}

func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "login.html", map[string]any{"Error": ""})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	email := r.FormValue("email")
	pass := r.FormValue("password")
	u, err := h.DB.UserByEmail(email)
	if err != nil || !db.CheckPassword(u.PasswordHash, pass) {
		h.render(w, "login.html", map[string]any{"Error": "Błędny e-mail lub hasło."})
		return
	}
	auth.SetSession(w, h.Secret, u.ID, h.Secure)
	http.Redirect(w, r, "/app", http.StatusFound)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSession(w)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	u, _ := h.DB.UserByID(uid)
	p, est, deadlines, err := h.DB.Snapshot(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	year := time.Now().Year()
	txs, _ := h.DB.ListTransactions(uid, year, 8)
	h.render(w, "dashboard.html", map[string]any{
		"User":      u,
		"Profile":   p,
		"Est":       est,
		"Deadlines": deadlines,
		"Txs":       txs,
		"FormLabel": tax.FormLabel(p.TaxForm),
		"Year":      year,
		"Buy":       nil,
		"BuyItem":   "",
		"BuyAmount": "",
		"BuyPurpose": "",
		"AIReady":   h.AI != nil && h.AI.Enabled(),
	})
}

func (h *Handler) BuyCheck(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	_ = r.ParseForm()
	amount, _ := strconv.ParseFloat(r.FormValue("amount"), 64)
	item := r.FormValue("item")
	purpose := r.FormValue("purpose")
	u, _ := h.DB.UserByID(uid)
	p, est, deadlines, err := h.DB.Snapshot(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cash := tax.CanBuy(est, amount)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	verdict := kup.Check(ctx, kup.Profile{
		BusinessName: p.BusinessName,
		NIP:          p.NIP,
		TaxForm:      p.TaxForm,
		VatPayer:     p.VatPayer == 1,
		PKD:          kup.SplitPKD(p.PKDCodes),
		Description:  p.BusinessDesc,
	}, kup.Request{
		Item:     item,
		Amount:   amount,
		Purpose:  purpose,
		CashOK:   cash.CanBuy || amount <= 0,
		CashNote: cash.Message,
	}, h.AI)
	year := time.Now().Year()
	txs, _ := h.DB.ListTransactions(uid, year, 8)
	h.render(w, "dashboard.html", map[string]any{
		"User":       u,
		"Profile":    p,
		"Est":        est,
		"Deadlines":  deadlines,
		"Txs":        txs,
		"FormLabel":  tax.FormLabel(p.TaxForm),
		"Year":       year,
		"Buy":        &verdict,
		"BuyItem":    item,
		"BuyAmount":  fmt.Sprintf("%.2f", amount),
		"BuyPurpose": purpose,
		"AIReady":    h.AI != nil && h.AI.Enabled(),
	})
}

func (h *Handler) Transactions(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	year := time.Now().Year()
	if y := r.URL.Query().Get("year"); y != "" {
		if n, err := strconv.Atoi(y); err == nil {
			year = n
		}
	}
	txs, err := h.DB.ListTransactions(uid, year, 200)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "transactions.html", map[string]any{
		"Txs":   txs,
		"Year":  year,
		"Flash": r.URL.Query().Get("ok"),
	})
}

func (h *Handler) AddTransaction(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	_ = r.ParseForm()
	net, _ := strconv.ParseFloat(r.FormValue("amount_net"), 64)
	vat, _ := strconv.ParseFloat(r.FormValue("vat_amount"), 64)
	deduct := 1
	if r.FormValue("tax_deductible") == "0" {
		deduct = 0
	}
	kind := r.FormValue("kind")
	if kind != "income" && kind != "expense" {
		kind = "expense"
	}
	day := r.FormValue("occurred_on")
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	err := h.DB.AddTransaction(db.Transaction{
		UserID:        uid,
		Kind:          kind,
		AmountNet:     net,
		VatAmount:     vat,
		Category:      r.FormValue("category"),
		TaxDeductible: deduct,
		OccurredOn:    day,
		Note:          r.FormValue("note"),
	})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/app/transactions?ok=1", http.StatusFound)
}

func (h *Handler) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	_ = h.DB.DeleteTransaction(uid, id)
	http.Redirect(w, r, "/app/transactions", http.StatusFound)
}

func (h *Handler) Taxes(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	p, est, deadlines, err := h.DB.Snapshot(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	year := time.Now().Year()
	payments, _ := h.DB.ListTaxPayments(uid, year)
	h.render(w, "taxes.html", map[string]any{
		"Profile":   p,
		"Est":       est,
		"Deadlines": deadlines,
		"Payments":  payments,
		"FormLabel": tax.FormLabel(p.TaxForm),
		"Year":      year,
		"Flash":     r.URL.Query().Get("ok"),
	})
}

func (h *Handler) AddTaxPayment(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	_ = r.ParseForm()
	amount, _ := strconv.ParseFloat(r.FormValue("amount"), 64)
	day := r.FormValue("paid_on")
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	kind := r.FormValue("kind")
	if kind == "" {
		kind = "pit"
	}
	_ = h.DB.AddTaxPayment(db.TaxPayment{
		UserID:      uid,
		Kind:        kind,
		Amount:      amount,
		PaidOn:      day,
		PeriodLabel: r.FormValue("period_label"),
		Note:        r.FormValue("note"),
	})
	http.Redirect(w, r, "/app/taxes?ok=1", http.StatusFound)
}

func (h *Handler) AckDeadline(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	_ = r.ParseForm()
	key := r.FormValue("key")
	if key != "" {
		_ = h.DB.AckDeadline(uid, key)
	}
	http.Redirect(w, r, "/app/taxes", http.StatusFound)
}

func (h *Handler) SettingsPage(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	p, err := h.DB.Profile(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "settings.html", map[string]any{"Profile": p, "Flash": r.URL.Query().Get("ok")})
}

func (h *Handler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	_ = r.ParseForm()
	rate, _ := strconv.ParseFloat(r.FormValue("ryczalt_rate"), 64)
	zusS, _ := strconv.ParseFloat(r.FormValue("zus_spoleczne_monthly"), 64)
	zusZ, _ := strconv.ParseFloat(r.FormValue("zus_zdrowotne_monthly"), 64)
	buf, _ := strconv.ParseFloat(r.FormValue("safety_buffer"), 64)
	vat := 0
	if r.FormValue("vat_payer") == "1" {
		vat = 1
	}
	form := r.FormValue("tax_form")
	if form != "ryczalt" && form != "liniowy" && form != "skala" {
		form = "ryczalt"
	}
	period := r.FormValue("pit_period")
	if period != "monthly" && period != "quarterly" {
		period = "monthly"
	}
	err := h.DB.SaveProfile(db.Profile{
		UserID:              uid,
		BusinessName:        r.FormValue("business_name"),
		NIP:                 r.FormValue("nip"),
		TaxForm:             form,
		RyczaltRate:         rate,
		PitPeriod:           period,
		VatPayer:            vat,
		ZusSpoleczneMonthly: zusS,
		ZusZdrowotneMonthly: zusZ,
		SafetyBuffer:        buf,
		YearStartMonth:      1,
		PKDCodes:            r.FormValue("pkd_codes"),
		BusinessDesc:        r.FormValue("business_desc"),
	})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/app/settings?ok=1", http.StatusFound)
}
