package ksef

import "testing"

func TestParseFA3(t *testing.T) {
	xml := `<?xml version="1.0"?>
<Faktura>
  <Podmiot1><DaneIdentyfikacyjne><NIP>5252445767</NIP><Nazwa>Demo Studio</Nazwa></DaneIdentyfikacyjne></Podmiot1>
  <Podmiot2><DaneIdentyfikacyjne><NIP>1130000000</NIP><Nazwa>Klient</Nazwa></DaneIdentyfikacyjne></Podmiot2>
  <Fa>
    <KodWaluty>PLN</KodWaluty>
    <P_1>2026-03-10</P_1>
    <P_2>FV/03/2026</P_2>
    <P_13_1>1000.00</P_13_1>
    <P_14_1>230.00</P_14_1>
    <P_15>1230.00</P_15>
  </Fa>
</Faktura>`
	inv, err := ParseFA3([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	if inv.NetAmount != 1000 || inv.VATAmount != 230 || inv.InvoiceNumber != "FV/03/2026" {
		t.Fatalf("%+v", inv)
	}
	if KindForNIP("5252445767", inv) != "income" {
		t.Fatal("expected income")
	}
	if KindForNIP("1130000000", inv) != "expense" {
		t.Fatal("expected expense")
	}
}

func TestSealOpen(t *testing.T) {
	s, err := Seal("secret", "ksef-token-xyz")
	if err != nil {
		t.Fatal(err)
	}
	pt, err := Open("secret", s)
	if err != nil || pt != "ksef-token-xyz" {
		t.Fatalf("%v %q", err, pt)
	}
}
