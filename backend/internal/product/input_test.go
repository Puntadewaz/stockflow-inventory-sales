package product

import "testing"

func TestCreateInput_PriceIsRequired(t *testing.T) {
	in := CreateInput{SKU: "A-1", Name: "Barang", IsActive: true}
	if err := in.Validate(); err == nil {
		t.Fatal("missing price must be a validation error, not a silent 0")
	}
	zero := 0
	in = CreateInput{SKU: "A-1", Name: "Barang", Price: &zero, IsActive: true}
	if err := in.Validate(); err != nil {
		t.Fatalf("explicit price 0 is valid: %v", err)
	}
}

func TestUpdateInput_PriceIsRequired(t *testing.T) {
	in := UpdateInput{Name: "Barang"}
	if err := in.Validate(); err == nil {
		t.Fatal("PUT without price must fail instead of setting price to 0")
	}
}

func TestSKUAndNameRules(t *testing.T) {
	price := 1
	cases := []struct {
		sku, name string
		ok        bool
	}{
		{"KOPI-1KG", "Kopi", true},
		{"  KOPI  ", " Kopi ", true},
		{"", "Kopi", false},
		{"KOPI 1KG", "Kopi", false},
		{"KOPI", "", false},
	}
	for _, c := range cases {
		in := CreateInput{SKU: c.sku, Name: c.name, Price: &price, IsActive: true}
		err := in.Validate()
		if (err == nil) != c.ok {
			t.Errorf("sku=%q name=%q: got err=%v, want ok=%v", c.sku, c.name, err, c.ok)
		}
	}
}
