package product

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
)

const (
	maxSKULen    = 64
	maxNameLen   = 120
	maxPrice     = 100_000_000 // IDR 100 juta per unit; keeps line totals inside INTEGER.
	maxInitStock = 1_000_000
)

var skuPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// CreateInput is the POST /api/products body. Pointers mark optional fields.
type CreateInput struct {
	SKU   string `json:"sku"`
	Name  string `json:"name"`
	Price *int   `json:"price"` // pointer: a missing price must fail, not default to 0
	Stock int    `json:"stock"`
	// IsActive defaults to true when omitted (set by the handler before decoding).
	IsActive bool `json:"is_active"`
}

// UpdateInput is the PUT /api/products/{id} body. SKU and stock are not accepted;
// unknown fields are rejected at decode time.
type UpdateInput struct {
	Name     string `json:"name"`
	Price    *int   `json:"price"` // required: PUT replaces the mutable fields
	IsActive *bool  `json:"is_active"`
}

// Validate normalises the input in place and returns field-level errors.
// Client-side validation is for UX only; this is the authoritative check.
func (in *CreateInput) Validate() error {
	in.SKU = strings.TrimSpace(in.SKU)
	in.Name = strings.TrimSpace(in.Name)

	f := fieldErrors{}
	f.sku(in.SKU)
	f.name(in.Name)
	f.price(in.Price)
	if in.Stock < 0 || in.Stock > maxInitStock {
		f.add("stock", fmt.Sprintf("must be an integer between 0 and %d", maxInitStock))
	}
	return f.err()
}

func (in *UpdateInput) Validate() error {
	in.Name = strings.TrimSpace(in.Name)

	f := fieldErrors{}
	f.name(in.Name)
	f.price(in.Price)
	return f.err()
}

type fieldErrors map[string][]string

func (f fieldErrors) add(field, msg string) {
	f[field] = append(f[field], msg)
}

func (f fieldErrors) sku(v string) {
	switch {
	case v == "":
		f.add("sku", "is required")
	case utf8.RuneCountInString(v) > maxSKULen:
		f.add("sku", fmt.Sprintf("must be at most %d characters", maxSKULen))
	case !skuPattern.MatchString(v):
		f.add("sku", "may contain only letters, digits, '.', '_', '/' and '-'")
	}
}

func (f fieldErrors) name(v string) {
	switch {
	case v == "":
		f.add("name", "is required")
	case utf8.RuneCountInString(v) > maxNameLen:
		f.add("name", fmt.Sprintf("must be at most %d characters", maxNameLen))
	}
}

func (f fieldErrors) price(v *int) {
	if v == nil {
		f.add("price", "is required")
		return
	}
	if *v < 0 || *v > maxPrice {
		f.add("price", fmt.Sprintf("must be an integer between 0 and %d", maxPrice))
	}
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return apperr.Validation(f)
}
