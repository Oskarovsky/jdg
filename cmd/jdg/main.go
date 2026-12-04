package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Oskarovsky/jdg/internal/auth"
	"github.com/Oskarovsky/jdg/internal/config"
	"github.com/Oskarovsky/jdg/internal/db"
	"github.com/Oskarovsky/jdg/internal/handlers"
	"github.com/Oskarovsky/jdg/internal/kup"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()

	tmpl, err := template.ParseGlob(filepath.Join(findRoot(), "templates", "*.html"))
	if err != nil {
		log.Fatalf("templates: %v", err)
	}

	ai := kup.NewAIFromEnv()
	h := &handlers.Handler{
		DB:     database,
		Tmpl:   tmpl,
		Secret: cfg.SessionSecret,
		Secure: cfg.SecureCookies,
		AI:     ai,
	}
	if ai.Enabled() {
		log.Printf("KUP AI: włączone (LLM)")
	} else {
		log.Printf("KUP AI: wyłączone — ustaw OPENAI_API_KEY lub LLM_API_KEY (działa też ocena regułowa)")
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	staticDir := filepath.Join(findRoot(), "static")
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	r.Get("/", h.Landing)
	r.Get("/login", h.LoginPage)
	r.Post("/login", h.Login)
	r.Post("/logout", h.Logout)

	r.Group(func(r chi.Router) {
		r.Use(auth.Middleware(cfg.SessionSecret))
		r.Get("/app", h.Dashboard)
		r.Post("/app/buy", h.BuyCheck)
		r.Get("/app/transactions", h.Transactions)
		r.Post("/app/transactions", h.AddTransaction)
		r.Post("/app/transactions/{id}/delete", h.DeleteTransaction)
		r.Get("/app/taxes", h.Taxes)
		r.Post("/app/taxes/pay", h.AddTaxPayment)
		r.Post("/app/taxes/ack", h.AckDeadline)
		r.Get("/app/settings", h.SettingsPage)
		r.Post("/app/settings", h.SaveSettings)
		r.Get("/app/ksef", h.KSeFPage)
		r.Post("/app/ksef", h.SaveKSeF)
		r.Post("/app/ksef/sync", h.SyncKSeF)
		r.Post("/app/ksef/upload", h.UploadKSeFXML)
	})

	log.Printf("JDG cashflow → http://%s  (demo@jdg.pl / demo)", cfg.Addr)
	if err := http.ListenAndServe(cfg.Addr, r); err != nil {
		log.Fatal(err)
	}
}

func findRoot() string {
	candidates := []string{".", "..", "../.."}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "templates", "landing.html")); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	abs, _ := filepath.Abs(".")
	return abs
}
