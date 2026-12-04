package handlers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Oskarovsky/jdg/internal/auth"
	"github.com/Oskarovsky/jdg/internal/db"
	"github.com/Oskarovsky/jdg/internal/ksef"
)

func (h *Handler) KSeFPage(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	p, _ := h.DB.Profile(uid)
	ks, err := h.DB.KSeFSettings(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	invs, _ := h.DB.ListKSeFInvoices(uid, 40)
	h.render(w, "ksef.html", map[string]any{
		"Profile":  p,
		"KSeF":     ks,
		"HasToken": ks.TokenEnc != "",
		"Invoices": invs,
		"Flash":    r.URL.Query().Get("ok"),
		"Error":    r.URL.Query().Get("err"),
		"SyncMsg":  r.URL.Query().Get("sync"),
	})
}

func (h *Handler) SaveKSeF(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	_ = r.ParseForm()
	ks, err := h.DB.KSeFSettings(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	env := r.FormValue("env")
	if env != "test" && env != "demo" && env != "prod" {
		env = "test"
	}
	enabled := 0
	if r.FormValue("enabled") == "1" {
		enabled = 1
	}
	tokenPlain := r.FormValue("token")
	tokenEnc := ""
	if tokenPlain != "" {
		sealed, err := ksef.Seal(h.Secret, tokenPlain)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		tokenEnc = sealed
	}
	ks.Env = env
	ks.Enabled = enabled
	ks.TokenEnc = tokenEnc
	ks.LastError = ""
	if err := h.DB.SaveKSeFSettings(*ks); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/app/ksef?ok=1", http.StatusFound)
}

func (h *Handler) SyncKSeF(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	p, err := h.DB.Profile(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ks, err := h.DB.KSeFSettings(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	token, err := ksef.Open(h.Secret, ks.TokenEnc)
	if err != nil || token == "" {
		http.Redirect(w, r, "/app/ksef?err="+urlQuery("Brak tokenu KSeF — wklej token z Aplikacji Podatnika."), http.StatusFound)
		return
	}
	if p.NIP == "" {
		http.Redirect(w, r, "/app/ksef?err="+urlQuery("Uzupełnij NIP w profilu JDG."), http.StatusFound)
		return
	}
	days := 90
	if n, err := strconv.Atoi(r.FormValue("days")); err == nil && n > 0 && n <= 365 {
		days = n
	}
	client := ksef.New(ksef.ParseEnv(ks.Env), p.NIP, token)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	res, err := ksef.SyncMetadata(ctx, client, uid, p.NIP, days, func(inv ksef.ImportedInvoice) (bool, error) {
		cat := "ksef-sprzedaż"
		if inv.Kind == "expense" {
			cat = "ksef-zakup"
		}
		return h.DB.ImportKSeFInvoice(uid, db.KSeFInvoice{
			KSeFNumber:       inv.KSeFNumber,
			InvoiceNumber:    inv.InvoiceNumber,
			Kind:             inv.Kind,
			IssueDate:        inv.IssueDate,
			NetAmount:        inv.NetAmount,
			VATAmount:        inv.VATAmount,
			CounterpartyNIP:  inv.CounterpartyNIP,
			CounterpartyName: inv.CounterpartyName,
		}, cat)
	})
	now := time.Now().Format(time.RFC3339)
	if err != nil {
		_ = h.DB.SetKSeFSyncResult(uid, now, err.Error())
		http.Redirect(w, r, "/app/ksef?err="+urlQuery(err.Error()), http.StatusFound)
		return
	}
	msg := fmt.Sprintf("OK: sprzedaż %d, zakup %d → nowe %d, pominięte %d", res.SalesFound, res.PurchasesFound, res.Created, res.Skipped)
	_ = h.DB.SetKSeFSyncResult(uid, now, "")
	http.Redirect(w, r, "/app/ksef?sync="+urlQuery(msg), http.StatusFound)
}

func (h *Handler) UploadKSeFXML(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	p, err := h.DB.Profile(uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Redirect(w, r, "/app/ksef?err="+urlQuery("Nie udało się wczytać pliku."), http.StatusFound)
		return
	}
	file, _, err := r.FormFile("xml")
	if err != nil {
		http.Redirect(w, r, "/app/ksef?err="+urlQuery("Wybierz plik XML FA(3)."), http.StatusFound)
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 4<<20))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	inv, err := ksef.FromFA3(raw, p.NIP)
	if err != nil {
		http.Redirect(w, r, "/app/ksef?err="+urlQuery(err.Error()), http.StatusFound)
		return
	}
	cat := "ksef-xml"
	created, err := h.DB.ImportKSeFInvoice(uid, db.KSeFInvoice{
		KSeFNumber:       inv.KSeFNumber,
		InvoiceNumber:    inv.InvoiceNumber,
		Kind:             inv.Kind,
		IssueDate:        inv.IssueDate,
		NetAmount:        inv.NetAmount,
		VATAmount:        inv.VATAmount,
		CounterpartyNIP:  inv.CounterpartyNIP,
		CounterpartyName: inv.CounterpartyName,
	}, cat)
	if err != nil {
		http.Redirect(w, r, "/app/ksef?err="+urlQuery(err.Error()), http.StatusFound)
		return
	}
	if !created {
		http.Redirect(w, r, "/app/ksef?sync="+urlQuery("Ta faktura była już zaimportowana."), http.StatusFound)
		return
	}
	http.Redirect(w, r, "/app/ksef?sync="+urlQuery("Zaimportowano XML → "+inv.Kind+" "+inv.InvoiceNumber), http.StatusFound)
}

func urlQuery(s string) string {
	return url.QueryEscape(s)
}
