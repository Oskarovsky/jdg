package kup

import "testing"

func TestHeuristicLaptopIT(t *testing.T) {
	p := Profile{TaxForm: "liniowy", VatPayer: true, PKD: []string{"62.01.Z"}, Description: "software"}
	r := heuristic(p, Request{Item: "MacBook Pro 14 do projektów klientów", Amount: 9000, Purpose: "praca dla klientów SaaS"})
	if r.Verdict == VerdictRisk {
		t.Fatalf("expected not risk: %+v", r)
	}
}

func TestHeuristicConsole(t *testing.T) {
	p := Profile{TaxForm: "liniowy", PKD: []string{"62.01.Z"}}
	r := heuristic(p, Request{Item: "PlayStation 5", Amount: 2500, Purpose: "relaks"})
	if r.Verdict != VerdictRisk {
		t.Fatalf("expected risk got %s", r.Verdict)
	}
}

func TestRyczaltNote(t *testing.T) {
	p := Profile{TaxForm: "ryczalt", VatPayer: true, PKD: []string{"62.01.Z"}}
	r := heuristic(p, Request{Item: "Licencja JetBrains", Amount: 800, Purpose: "IDE"})
	if !containsAny(stringsJoin(r.Reasons)+r.TaxFormNote, []string{"ryczałt", "Ryczałt"}) {
		t.Fatalf("expected ryczalt note: %+v", r)
	}
}

func stringsJoin(s []string) string {
	out := ""
	for _, x := range s {
		out += x + " "
	}
	return out
}
