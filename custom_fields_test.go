package zeny

import (
	"encoding/json"
	"testing"
)

// TestCustomFields_wire pins the questions' and answers' wire shape: a
// create sends the questions it sets and leaves out the ones it does not,
// and a payment reads its payer's answers and a type this version does not
// know.
func TestCustomFields_wire(t *testing.T) {
	body, err := json.Marshal(CreatePaymentLinkParams{Name: "Kelas", CustomFields: []CustomFieldInput{
		{Label: "Pekerjaan", Type: CustomFieldDropdown, Required: true, Options: []string{"Mahasiswa", "Karyawan"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"name":"Kelas","customFields":[{"label":"Pekerjaan","type":"dropdown","required":true,"options":["Mahasiswa","Karyawan"]}]}`
	if string(body) != want {
		t.Fatalf("create body\n got %s\nwant %s", body, want)
	}
	none, err := json.Marshal(CreatePaymentLinkParams{Name: "Kelas"})
	if err != nil {
		t.Fatal(err)
	}
	if string(none) != `{"name":"Kelas"}` {
		t.Fatalf("a link without questions sends none: %s", none)
	}

	var p Payment
	if err := json.Unmarshal([]byte(`{"payer":{"name":"Rina","customFields":[{"key":"pekerjaan","label":"Pekerjaan","value":"Mahasiswa"}]}}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.Payer == nil || len(p.Payer.CustomFields) != 1 || p.Payer.CustomFields[0].Value != "Mahasiswa" {
		t.Fatalf("payer answers not read: %+v", p.Payer)
	}
	var l PaymentLink
	if err := json.Unmarshal([]byte(`{"customFields":[{"key":"k","label":"L","type":"date","required":false,"options":[]}]}`), &l); err != nil {
		t.Fatal(err)
	}
	if l.CustomFields[0].Type != "date" {
		t.Fatalf("an unknown type must pass through, got %q", l.CustomFields[0].Type)
	}
}
