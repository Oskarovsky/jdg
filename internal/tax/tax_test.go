package tax

import "testing"

func TestRyczaltEstimate(t *testing.T) {
	p := Profile{TaxForm: "ryczalt", RyczaltRate: 12, ZusSpoleczneMonthly: 1600, ZusZdrowotneMonthly: 400, SafetyBuffer: 1000}
	tot := Totals{IncomeNet: 10000, ExpenseNet: 2000, DeductibleNet: 2000}
	est := EstimateYear(p, tot, 500, 0, 15000)
	if est.PitDueYTD != 1200 {
		t.Fatalf("pit want 1200 got %v", est.PitDueYTD)
	}
	if est.PitRemaining != 700 {
		t.Fatalf("remaining want 700 got %v", est.PitRemaining)
	}
	// reserved = 700 + 0 + 2000 + 1000 = 3700; available = 15000-3700 = 11300
	if est.AvailableCash != 11300 {
		t.Fatalf("available want 11300 got %v", est.AvailableCash)
	}
}

func TestCanBuy(t *testing.T) {
	est := Estimate{AvailableCash: 5000}
	ok := CanBuy(est, 3000)
	if !ok.CanBuy {
		t.Fatal("expected can buy")
	}
	no := CanBuy(est, 6000)
	if no.CanBuy {
		t.Fatal("expected cannot buy")
	}
}

func TestSkala(t *testing.T) {
	if skalaTax(0) != 0 {
		t.Fatal("zero")
	}
	// 50k * 12% - 3600 = 2400
	if Round2(skalaTax(50000)) != 2400 {
		t.Fatalf("got %v", skalaTax(50000))
	}
}
