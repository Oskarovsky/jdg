package handlers

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Oskarovsky/jdg/internal/auth"
	"github.com/Oskarovsky/jdg/internal/db"
	"github.com/Oskarovsky/jdg/internal/tax"
)

func TestDashboardRenders(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	database, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	p, est, deadlines, err := database.Snapshot(1)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	t.Logf("profile=%+v est=%+v deadlines=%d", p, est, len(deadlines))
	tmpl, err := template.ParseGlob(filepath.Join(root, "templates", "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	data := map[string]any{
		"User":      &db.User{ID: 1, Name: "Demo"},
		"Profile":   p,
		"Est":       est,
		"Deadlines": deadlines,
		"Txs":       []db.Transaction{},
		"FormLabel": tax.FormLabel(p.TaxForm),
		"Year":      time.Now().Year(),
		"Buy":       nil,
		"BuyAmount": "",
	}
	if err := tmpl.ExecuteTemplate(&buf, "dashboard.html", data); err != nil {
		t.Fatalf("tmpl: %v", err)
	}
	h := &Handler{DB: database, Tmpl: tmpl, Secret: "test"}
	req := httptest.NewRequest(http.MethodGet, "/app", nil)
	req = req.WithContext(auth.SetUserID(req.Context(), 1))
	rec := httptest.NewRecorder()
	h.Dashboard(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
