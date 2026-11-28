package pricing

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrInvalidPrice berarti harga dasar tidak bisa ditentukan, atau diskon bernilai negatif.
var ErrInvalidPrice = errors.New("harga tidak valid")

// Batas atas harga (rupiah) supaya nilai tetap muat di integer 32-bit STB.
const maxPrice int64 = 2_000_000_000

// Quote adalah satu-satunya hasil perhitungan harga yang dipakai katalog, checkout, dan order.
type Quote struct {
	ListPrice        int64
	DiscountPercent  int
	NominalRequested int64
	NominalApplied   int64
	FinalPrice       int64
	UsedOverride     bool
}

func (q Quote) HasDiscount() bool {
	return q.FinalPrice < q.ListPrice
}

// Resolve memilih harga dasar lalu menerapkan diskon.
// price_override dipakai hanya bila valid dan lebih besar dari nol.
// Nilai kosong atau nol jatuh ke harga paket. Tidak ada harga statis cadangan.
// Diskon nominal opsional (belum ada kolom database) dipotong setelah diskon persen.
// Harga akhir tidak pernah negatif.
func Resolve(overrideValid bool, override, packagePrice int64, discountPercent int, discountNominal int64) (Quote, error) {
	if packagePrice < 0 || packagePrice > maxPrice || discountPercent < 0 || discountNominal < 0 || discountNominal > maxPrice {
		return Quote{}, ErrInvalidPrice
	}
	if overrideValid && (override < 0 || override > maxPrice) {
		return Quote{}, ErrInvalidPrice
	}

	q := Quote{
		DiscountPercent:  discountPercent,
		NominalRequested: discountNominal,
	}
	if overrideValid && override > 0 {
		q.ListPrice = override
		q.UsedOverride = true
	} else if packagePrice > 0 {
		q.ListPrice = packagePrice
	} else {
		return Quote{}, ErrInvalidPrice
	}

	var percentOff int64
	if discountPercent >= 100 {
		percentOff = q.ListPrice
	} else if discountPercent > 0 {
		percentOff = q.ListPrice * int64(discountPercent) / 100
	}
	remaining := q.ListPrice - percentOff
	if remaining < 0 {
		remaining = 0
	}
	applied := discountNominal
	if applied > remaining {
		applied = remaining
	}
	q.NominalApplied = applied
	q.FinalPrice = remaining - applied
	if q.FinalPrice < 0 {
		q.FinalPrice = 0
	}
	return q, nil
}

func FormatRupiah(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	s := strconv.FormatInt(amount, 10)
	if len(s) <= 3 {
		return "Rp " + sign + s
	}
	out := make([]byte, 0, len(s)+len(s)/3+1)
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	return "Rp " + sign + string(out)
}

func FormatDuration(days int) string {
	if days <= 0 {
		return "Durasi menyusul"
	}
	return fmt.Sprintf("%d hari", days)
}
