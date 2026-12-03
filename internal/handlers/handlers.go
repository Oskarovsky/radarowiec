package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/Oskarovsky/radarowiec/internal/auth"
	"github.com/Oskarovsky/radarowiec/internal/db"
	"github.com/Oskarovsky/radarowiec/internal/ingest"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

type Handler struct {
	DB     *db.DB
	Tmpl   *template.Template
	Secret string
	Secure bool
}

func (h *Handler) Landing(w http.ResponseWriter, r *http.Request) {
	h.render(w, "landing", map[string]any{"Title": "Radarowiec"})
}

func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "login", map[string]any{"Title": "Logowanie", "Error": ""})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	email := strings.TrimSpace(r.FormValue("email"))
	pass := r.FormValue("password")
	u, err := h.DB.GetUserByEmail(email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pass)) != nil {
		h.render(w, "login", map[string]any{"Title": "Logowanie", "Error": "Błędny e-mail lub hasło."})
		return
	}
	auth.SetSession(w, h.Secret, u.ID, h.Secure)
	h.DB.Audit(u.CompanyID, u.Email, "login", "")
	http.Redirect(w, r, "/app", http.StatusFound)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSession(w)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	stats, err := h.DB.Dashboard(c.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "dashboard", map[string]any{
		"Title":   "Dashboard",
		"User":    u,
		"Company": c,
		"Stats":   stats,
	})
}

func (h *Handler) Alerts(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	rows, err := h.DB.ListAlerts(c.ID, status)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "alerts", map[string]any{
		"Title":   "Alerty",
		"User":    u,
		"Company": c,
		"Alerts":  rows,
		"Status":  status,
	})
}

func (h *Handler) ResolveAlert(w http.ResponseWriter, r *http.Request) {
	_, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	_ = h.DB.ResolveAlert(c.ID, id)
	h.DB.Audit(c.ID, "user", "resolve_alert", fmt.Sprintf("%d", id))
	http.Redirect(w, r, "/app/alerts", http.StatusFound)
}

func (h *Handler) Suppliers(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.ListSuppliers(c.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "suppliers", map[string]any{
		"Title":     "Dostawcy",
		"User":      u,
		"Company":   c,
		"Suppliers": rows,
	})
}

func (h *Handler) ToggleSupplier(w http.ResponseWriter, r *http.Request) {
	_, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	ignore := r.FormValue("ignored") == "1"
	_ = h.DB.SetSupplierIgnored(c.ID, id, ignore)
	http.Redirect(w, r, "/app/suppliers", http.StatusFound)
}

func (h *Handler) Invoices(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.ListInvoices(c.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "invoices", map[string]any{
		"Title":    "Faktury",
		"User":     u,
		"Company":  c,
		"Invoices": rows,
		"Flash":    r.URL.Query().Get("ok"),
	})
}

func (h *Handler) ImportPage(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	h.render(w, "import", map[string]any{
		"Title":   "Import",
		"User":    u,
		"Company": c,
		"Error":   "",
	})
}

func (h *Handler) ImportCSV(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		h.render(w, "import", map[string]any{"Title": "Import", "User": u, "Company": c, "Error": "Nie udało się wczytać pliku."})
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		h.render(w, "import", map[string]any{"Title": "Import", "User": u, "Company": c, "Error": "Wybierz plik CSV."})
		return
	}
	defer f.Close()
	lines, err := ingest.ParsePurchaseCSV(f)
	if err != nil {
		h.render(w, "import", map[string]any{"Title": "Import", "User": u, "Company": c, "Error": err.Error()})
		return
	}
	n, err := h.DB.IngestLines(c.ID, lines)
	if err != nil {
		h.render(w, "import", map[string]any{"Title": "Import", "User": u, "Company": c, "Error": err.Error()})
		return
	}
	h.DB.Audit(c.ID, u.Email, "import_csv", fmt.Sprintf("%d lines", n))
	http.Redirect(w, r, fmt.Sprintf("/app/invoices?ok=Zaimportowano+%d+pozycji", n), http.StatusFound)
}

func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	rules, err := h.DB.GetRules(c.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	h.render(w, "settings", map[string]any{
		"Title":   "Reguły",
		"User":    u,
		"Company": c,
		"Rules":   rules,
		"Saved":   r.URL.Query().Get("saved") == "1",
	})
}

func (h *Handler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	u, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	pct, _ := strconv.ParseFloat(strings.ReplaceAll(r.FormValue("pct"), ",", "."), 64)
	abs, _ := strconv.ParseFloat(strings.ReplaceAll(r.FormValue("abs"), ",", "."), 64)
	days, _ := strconv.Atoi(r.FormValue("days"))
	digest := 0
	if r.FormValue("digest") == "1" {
		digest = 1
	}
	if pct <= 0 {
		pct = 5
	}
	if days <= 0 {
		days = 90
	}
	_ = h.DB.UpdateRules(c.ID, pct, abs, days, digest, strings.TrimSpace(r.FormValue("webhook")))
	h.DB.Audit(c.ID, u.Email, "update_rules", fmt.Sprintf("pct=%.2f abs=%.2f days=%d", pct, abs, days))
	http.Redirect(w, r, "/app/settings?saved=1", http.StatusFound)
}

func (h *Handler) ReportCSV(w http.ResponseWriter, r *http.Request) {
	_, c, ok := h.userCompany(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.InflationReport(c.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=radarowiec-inflacja-7d.csv")
	_, _ = fmt.Fprintf(w, "dostawca,liczba_alertow,sredni_wzrost_pct,max_wzrost_pct\n")
	for _, row := range rows {
		_, _ = fmt.Fprintf(w, "%q,%d,%.2f,%.2f\n", row.SupplierName, row.AlertCount, row.AvgDeltaPct, row.MaxDeltaPct)
	}
}

func (h *Handler) userCompany(w http.ResponseWriter, r *http.Request) (*db.User, *db.Company, bool) {
	uid, ok := auth.UserID(r.Context())
	if !ok {
		http.Redirect(w, r, "/login", http.StatusFound)
		return nil, nil, false
	}
	u, err := h.DB.GetUserByID(uid)
	if err != nil {
		auth.ClearSession(w)
		http.Redirect(w, r, "/login", http.StatusFound)
		return nil, nil, false
	}
	c, err := h.DB.GetCompany(u.CompanyID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return nil, nil, false
	}
	return u, c, true
}

func (h *Handler) render(w http.ResponseWriter, name string, data map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.Tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), 500)
	}
}
