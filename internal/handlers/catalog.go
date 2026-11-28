package handlers

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sukamoto/internal/middleware"
	"sukamoto/internal/pricing"
	"sukamoto/internal/repository"
)

type templateView struct {
	ID                int
	Name              string
	ThumbnailURL      string
	PriceFormatted    string
	OriginalFormatted string
	DurationLabel     string
	DiscountLabel     string
	CanSelect         bool
}

type templatesPage struct {
	Title       string
	PackageName string
	Templates   []templateView
}

type offerPage struct {
	Title         string
	TemplateID    int
	TemplateName  string
	PackageName   string
	PackageID     int
	DurationLabel string
	FinalPrice    string
	OriginalPrice string
	DiscountLabel string
	Available     bool
	Unavailable   string
	Error         string
}

func (h *Handler) Templates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pkgID, err := packageID(r)
	if err != nil {
		http.Error(w, "Paket tidak valid", http.StatusBadRequest)
		return
	}
	name, err := h.Repo.PackageName(pkgID)
	if err != nil {
		log.Printf("package: %v", err)
		http.Error(w, "Gagal memuat template", http.StatusInternalServerError)
		return
	}
	rows, err := h.Repo.TemplatesByPackage(pkgID)
	if err != nil {
		log.Printf("query templates: %v", err)
		http.Error(w, "Gagal memuat template", http.StatusInternalServerError)
		return
	}
	list := make([]templateView, 0, len(rows))
	for _, row := range rows {
		list = append(list, presentTemplate(row))
	}
	h.render(w, http.StatusOK, "templates.html", templatesPage{
		Title:       name,
		PackageName: name,
		Templates:   list,
	})
}

func (h *Handler) TemplateActionGet(w http.ResponseWriter, r *http.Request) {
	offer, ok := h.loadOffer(w, r, r.URL.Query().Get("id"))
	if !ok {
		return
	}
	if middleware.UserFrom(r) == nil {
		http.Redirect(w, r, withNext("/login", "/template-action?id="+strconv.Itoa(offer.ID)), http.StatusSeeOther)
		return
	}
	h.render(w, http.StatusOK, "order.html", presentOffer(*offer))
}

func (h *Handler) TemplateActionPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Template tidak valid", http.StatusBadRequest)
		return
	}
	offer, ok := h.loadOffer(w, r, r.PostFormValue("template_id"))
	if !ok {
		return
	}
	user := middleware.UserFrom(r)
	if user == nil {
		http.Redirect(w, r, withNext("/login", "/template-action?id="+strconv.Itoa(offer.ID)), http.StatusSeeOther)
		return
	}
	quote, available, reason := saleQuote(*offer)
	if !available {
		status := http.StatusConflict
		if reason == pricing.ErrInvalidPrice.Error() {
			status = http.StatusBadRequest
		}
		http.Error(w, reason, status)
		return
	}
	if _, err := h.placeOrder(user.ID, *offer, quote.FinalPrice); err != nil {
		log.Printf("order: %v", err)
		http.Error(w, "Gagal membuat pesanan", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, middleware.HomeFor(user.Role), http.StatusSeeOther)
}

func (h *Handler) loadOffer(w http.ResponseWriter, r *http.Request, rawID string) (*repository.TemplateOffer, bool) {
	id, err := positiveID(rawID)
	if err != nil {
		http.Error(w, "Template tidak valid", http.StatusBadRequest)
		return nil, false
	}
	offer, err := h.Repo.TemplateByID(id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return nil, false
	}
	if err != nil {
		log.Printf("template: %v", err)
		http.Error(w, "Gagal memuat template", http.StatusInternalServerError)
		return nil, false
	}
	return offer, true
}

func (h *Handler) placeOrder(userID int64, offer repository.TemplateOffer, amount int64) (string, error) {
	if code, ok, err := h.Repo.FindPendingOrder(userID, offer.ID, amount); err != nil {
		return "", err
	} else if ok {
		return code, nil
	}
	var last error
	for i := 0; i < 5; i++ {
		code, err := newOrderCode(time.Now())
		if err != nil {
			return "", err
		}
		err = h.Repo.CreateOrder(code, userID, offer.PackageID, offer.ID, amount)
		if err == nil {
			return code, nil
		}
		last = err
		if !strings.Contains(err.Error(), "UNIQUE") {
			return "", err
		}
	}
	return "", last
}

func newOrderCode(now time.Time) (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("SM-%s-%s", now.Format("20060102"), strings.ToUpper(hex.EncodeToString(buf))), nil
}

func presentTemplate(row repository.TemplateOffer) templateView {
	view := templateView{
		ID:            row.ID,
		Name:          row.Name,
		ThumbnailURL:  row.ThumbnailURL,
		DurationLabel: pricing.FormatDuration(row.Duration()),
	}
	quote, available, _ := saleQuote(row)
	if !available && quote.ListPrice == 0 {
		view.PriceFormatted = "Harga tidak tersedia"
		return view
	}
	view.PriceFormatted = pricing.FormatRupiah(quote.FinalPrice)
	if quote.HasDiscount() {
		view.OriginalFormatted = pricing.FormatRupiah(quote.ListPrice)
	}
	if quote.DiscountPercent > 0 {
		view.DiscountLabel = fmt.Sprintf("%d%%", quote.DiscountPercent)
	}
	view.CanSelect = available
	return view
}

func presentOffer(row repository.TemplateOffer) offerPage {
	page := offerPage{
		Title:         row.Name,
		TemplateID:    row.ID,
		TemplateName:  row.Name,
		PackageName:   row.PackageName,
		PackageID:     row.PackageID,
		DurationLabel: pricing.FormatDuration(row.Duration()),
	}
	quote, available, reason := saleQuote(row)
	page.Available = available
	if !available {
		page.Unavailable = reason
		if quote.ListPrice > 0 {
			page.FinalPrice = pricing.FormatRupiah(quote.FinalPrice)
		}
		return page
	}
	page.FinalPrice = pricing.FormatRupiah(quote.FinalPrice)
	if quote.HasDiscount() {
		page.OriginalPrice = pricing.FormatRupiah(quote.ListPrice)
	}
	if quote.DiscountPercent > 0 {
		page.DiscountLabel = fmt.Sprintf("%d%%", quote.DiscountPercent)
	}
	return page
}

func saleQuote(row repository.TemplateOffer) (pricing.Quote, bool, string) {
	valid, value, broken := overrideParts(row.PriceOverride)
	if broken || row.PackagePrice < 0 {
		return pricing.Quote{}, false, pricing.ErrInvalidPrice.Error()
	}
	quote, err := pricing.Resolve(valid, value, row.PackagePrice, row.DiscountPercent, 0)
	if err != nil {
		return pricing.Quote{}, false, err.Error()
	}
	if row.PackageStatus != "active" {
		return quote, false, "Paket ini belum dibuka untuk pemesanan."
	}
	return quote, true, ""
}

func overrideParts(n sql.NullInt64) (valid bool, value int64, broken bool) {
	if !n.Valid {
		return false, 0, false
	}
	if n.Int64 < 0 || n.Int64 > math.MaxInt32 {
		return false, 0, true
	}
	return true, n.Int64, false
}

func packageID(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("package_id"))
	if raw == "" {
		return 1, nil
	}
	return positiveID(raw)
}

func positiveID(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errors.New("kosong")
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, errors.New("tidak valid")
	}
	return n, nil
}
