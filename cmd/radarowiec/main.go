package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Oskarovsky/radarowiec/internal/auth"
	"github.com/Oskarovsky/radarowiec/internal/config"
	"github.com/Oskarovsky/radarowiec/internal/db"
	"github.com/Oskarovsky/radarowiec/internal/handlers"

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

	h := &handlers.Handler{
		DB:     database,
		Tmpl:   tmpl,
		Secret: cfg.SessionSecret,
		Secure: cfg.SecureCookies,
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
		r.Get("/app/alerts", h.Alerts)
		r.Post("/app/alerts/{id}/resolve", h.ResolveAlert)
		r.Get("/app/suppliers", h.Suppliers)
		r.Post("/app/suppliers/{id}/ignore", h.ToggleSupplier)
		r.Get("/app/invoices", h.Invoices)
		r.Get("/app/import", h.ImportPage)
		r.Post("/app/import", h.ImportCSV)
		r.Get("/app/settings", h.Settings)
		r.Post("/app/settings", h.SaveSettings)
		r.Get("/app/report.csv", h.ReportCSV)
	})

	log.Printf("Radarowiec → http://127.0.0.1%s  (demo@radarowiec.pl / demo)", cfg.Addr)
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
