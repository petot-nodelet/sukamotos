package pricing

import "testing"

func TestResolve(t *testing.T) {
	tests := []struct {
		name      string
		valid     bool
		override  int64
		pkg       int64
		percent   int
		nominal   int64
		wantList  int64
		wantFinal int64
		wantUsed  bool
		wantErr   bool
	}{
		{name: "harga paket", pkg: 175000, wantList: 175000, wantFinal: 175000},
		{name: "price override", valid: true, override: 250000, pkg: 100000, wantList: 250000, wantFinal: 250000, wantUsed: true},
		{name: "override kosong", valid: false, override: 999, pkg: 100000, wantList: 100000, wantFinal: 100000},
		{name: "override nol", valid: true, override: 0, pkg: 300000, wantList: 300000, wantFinal: 300000},
		{name: "diskon persen", pkg: 100000, percent: 20, wantList: 100000, wantFinal: 80000},
		{name: "diskon persen gold", pkg: 175000, percent: 15, wantList: 175000, wantFinal: 148750},
		{name: "diskon nominal", pkg: 100000, nominal: 5000, wantList: 100000, wantFinal: 95000},
		{name: "persen lalu nominal", pkg: 100000, percent: 10, nominal: 5000, wantList: 100000, wantFinal: 85000},
		{name: "persen melebihi harga", pkg: 100000, percent: 150, wantList: 100000, wantFinal: 0},
		{name: "nominal melebihi harga", pkg: 100000, nominal: 150000, wantList: 100000, wantFinal: 0},
		{name: "keduanya menghabiskan harga", pkg: 100000, percent: 80, nominal: 50000, wantList: 100000, wantFinal: 0},
		{name: "tanpa harga", wantErr: true},
		{name: "paket nol tanpa override", valid: true, override: 0, pkg: 0, wantErr: true},
		{name: "paket negatif", pkg: -1, wantErr: true},
		{name: "override negatif", valid: true, override: -5, pkg: 100000, wantErr: true},
		{name: "override negatif diabaikan jika tidak valid", valid: false, override: -5, pkg: 100000, wantList: 100000, wantFinal: 100000},
		{name: "diskon persen negatif", pkg: 100000, percent: -1, wantErr: true},
		{name: "diskon nominal negatif", pkg: 100000, nominal: -1, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q, err := Resolve(tc.valid, tc.override, tc.pkg, tc.percent, tc.nominal)
			if tc.wantErr {
				if err == nil {
					t.Fatal("ingin error")
				}
				if q.FinalPrice < 0 {
					t.Fatal("harga akhir negatif")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if q.FinalPrice < 0 {
				t.Fatal("harga akhir negatif")
			}
			if q.ListPrice != tc.wantList || q.FinalPrice != tc.wantFinal || q.UsedOverride != tc.wantUsed {
				t.Fatalf("dapat list=%d final=%d override=%v", q.ListPrice, q.FinalPrice, q.UsedOverride)
			}
		})
	}
}

func TestFormatRupiah(t *testing.T) {
	cases := map[int64]string{
		0:      "Rp 0",
		999:    "Rp 999",
		1000:   "Rp 1.000",
		80000:  "Rp 80.000",
		148750: "Rp 148.750",
		175000: "Rp 175.000",
	}
	for amount, want := range cases {
		if got := FormatRupiah(amount); got != want {
			t.Fatalf("%d: dapat %q ingin %q", amount, got, want)
		}
	}
}
