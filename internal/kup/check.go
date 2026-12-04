package kup

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

type Profile struct {
	BusinessName string
	NIP          string
	TaxForm      string // ryczalt | liniowy | skala
	VatPayer     bool
	PKD          []string
	Description  string
}

type Request struct {
	Item        string
	Amount      float64
	Purpose     string
	CashOK      bool
	CashNote    string
}

type Verdict string

const (
	VerdictOK     Verdict = "ok"     // raczej bezpieczne jako koszt / cel firmowy
	VerdictWatch  Verdict = "uwaga"  // szara strefa — dokumentuj mocno
	VerdictRisk   Verdict = "ryzyko" // US może się przyczepić / raczej prywatne
)

type Result struct {
	Verdict     Verdict
	Title       string
	Summary     string
	Reasons     []string
	USFlags     []string // na co US może zwrócić uwagę
	Tips        []string
	TaxFormNote string
	CashNote    string
	Source      string // heuristic | ai | heuristic+ai
	PKDFit      string
}

var riskyKeywords = []string{
	"konsol", "playstation", "xbox", "nintendo", "gra ", "gry ",
	"biżuter", "zegarek luksus", "rolex", "perfum",
	"alkohol", "wino", "whisky", "piwo kraft",
	"wakacj", "all inclusive", "hotel spa", "massage", "masaże",
	"siłownia karnet prywat", "netflix", "spotify rodzinny",
	"rower szosowy carbon", "deskorolk", "hulajnoga elektryczna dla dziecka",
	"meble wypoczynkowe dom", "telewizor 65", "tv oled salon",
}

var mixedKeywords = []string{
	"iphone", "smartphone", "telefon", "macbook", "laptop", "tablet", "ipad",
	"samochód", "auto ", "leasing auto", "paliwo", "olx auto",
	"rower", "zegarek", "airpods", "słuchawki",
	"kawa ekspres", "ekspres do kawy", "drukarka domowa",
	"biurko", "fotel", "monitor", "krzesło gaming",
}

var safeITKeywords = []string{
	"serwer", "vps", "hosting", "domena", "ssl", "github", "jetbrains", "adobe",
	"licenc", "saas", "api ", "cloud", "aws", "google workspace", "microsoft 365",
	"faktura", "księgow", "biuro rachunk", "pieczątk", "kw",
	"notebook firmowy", "laptop firmowy", "monitor", "klawiatura", "mysz",
	"router", "nas ", "dysk ssd", "backup", "antywirus", "vpn",
	"szkolenie", "kurs ", "konferenc", "ksiazka branż", "książka",
}

var safeCraftKeywords = []string{
	"wiertar", "szlifier", "frezark", "spawar", "materiał budowl", "gips",
	"farba", "wałek", "poziomica", "laser krzyż", "rusztowan",
}

func Check(ctx context.Context, p Profile, req Request, ai AIClient) Result {
	item := strings.TrimSpace(req.Item)
	purpose := strings.TrimSpace(req.Purpose)
	base := heuristic(p, req)

	if ai != nil && ai.Enabled() && item != "" {
		aiRes, err := ai.Assess(ctx, p, req, base)
		if err == nil && aiRes != nil {
			aiRes.CashNote = req.CashNote
			aiRes.Source = "heuristic+ai"
			if aiRes.TaxFormNote == "" {
				aiRes.TaxFormNote = base.TaxFormNote
			}
			return *aiRes
		}
		base.Tips = append(base.Tips, "AI niedostępne — pokazano ocenę regułową: "+errString(err))
	}
	base.CashNote = req.CashNote
	base.Source = "heuristic"
	_ = purpose
	return base
}

func heuristic(p Profile, req Request) Result {
	itemLow := strings.ToLower(req.Item + " " + req.Purpose)
	pkd := normalizePKD(p.PKD)
	r := Result{
		Verdict: VerdictWatch,
		Title:   "Wymaga ostrożności",
		Summary: "Trzeba powiązać zakup z działalnością i mieć dokumentację.",
		PKDFit:  pkdFitLabel(pkd, itemLow),
	}
	r.TaxFormNote = taxFormNote(p.TaxForm, p.VatPayer)

	if strings.TrimSpace(req.Item) == "" {
		r.Verdict = VerdictRisk
		r.Title = "Brak opisu zakupu"
		r.Summary = "Podaj konkretną rzecz — bez tego nie da się ocenić ryzyka US."
		return r
	}

	// Ryczałt: KUP nie obniża PIT
	if p.TaxForm == "ryczalt" {
		r.Reasons = append(r.Reasons, "Przy ryczałcie koszt nie obniża PIT — liczy się głównie cashflow i ewentualnie VAT.")
	}

	hitRisk := containsAny(itemLow, riskyKeywords)
	hitMixed := containsAny(itemLow, mixedKeywords)
	hitSafeIT := containsAny(itemLow, safeITKeywords)
	hitSafeCraft := containsAny(itemLow, safeCraftKeywords)
	itPKD := hasITPKD(pkd)
	craftPKD := hasCraftPKD(pkd)

	switch {
	case hitRisk:
		r.Verdict = VerdictRisk
		r.Title = "Wysokie ryzyko jako koszt firmowy"
		r.Summary = "Wygląda na wydatek prywatny / trudny do obrony przed US jako związany z przychodem."
		r.USFlags = append(r.USFlags, "Charakter typowo konsumpcyjny / prywatny")
		r.USFlags = append(r.USFlags, "Brak oczywistego związku z PKD i przychodem")
		r.Tips = append(r.Tips, "Kup prywatnie albo przygotuj bardzo mocne uzasadnienie biznesowe (zwykle i tak ryzykowne).")
	case hitSafeIT && itPKD:
		r.Verdict = VerdictOK
		r.Title = "Raczej pasuje do działalności IT / usług"
		r.Summary = "Przy Twoich PKD ten typ wydatku zwykle da się obronić jako koszt firmowy (albo narzędzie pracy)."
		r.Reasons = append(r.Reasons, "Zgodność z typowymi kosztami branży IT/usług")
		r.Tips = append(r.Tips, "Faktura na firmę, w opisie celu: projekt / klient / utrzymanie systemów.")
	case hitSafeCraft && craftPKD:
		r.Verdict = VerdictOK
		r.Title = "Raczej pasuje do działalności remont/rzemiosło"
		r.Summary = "Narzędzia i materiały przy PKD budowlano-remontowym zwykle są uzasadnione."
		r.Reasons = append(r.Reasons, "Zgodność z typowymi kosztami branży budowlanej/usług terenowych")
	case hitMixed:
		r.Verdict = VerdictWatch
		r.Title = "Szara strefa — użytek mieszany"
		r.Summary = "Sprzęt bywa firmowy, ale US często pyta o użytek prywatny (telefon, auto, laptop „domowy”)."
		r.USFlags = append(r.USFlags,
			"Możliwy użytek prywatny — ryzyko korekty kosztów / VAT",
			"Warto mieć regulamin / ewidencję użycia służbowego",
		)
		r.Tips = append(r.Tips,
			"Opisz konkretny cel firmowy (np. „laptop do projektów dla klientów X”).",
			"Przy aucie/telefonie licz się z proporcją użytku prywatnego.",
		)
	default:
		r.Verdict = VerdictWatch
		r.Title = "Do uzasadnienia względem PKD"
		r.Summary = "Nie jest to oczywisty koszt branżowy — zwiąż zakup z przychodem i numerami PKD."
		r.USFlags = append(r.USFlags, "US może pytać: w jaki sposób ten wydatek służy uzyskaniu przychodu?")
	}

	if len(pkd) == 0 {
		r.Verdict = worse(r.Verdict, VerdictWatch)
		r.USFlags = append(r.USFlags, "Brak PKD w profilu — uzupełnij, żeby ocena była sensowna")
		r.Tips = append(r.Tips, "Dodaj kody PKD w Profilu JDG.")
	} else if !pkdMentionsFit(pkd, itemLow) && r.Verdict == VerdictOK {
		// keep OK but note
		r.Reasons = append(r.Reasons, "PKD: "+strings.Join(pkd, ", "))
	} else if len(pkd) > 0 {
		r.Reasons = append(r.Reasons, "PKD w profilu: "+strings.Join(pkd, ", "))
	}

	if req.Purpose == "" && r.Verdict != VerdictRisk {
		r.Tips = append(r.Tips, "Dopisz cel firmowy (1–2 zdania) — to właśnie sprawdza logika „związku z przychodem”.")
		r.Verdict = worse(r.Verdict, VerdictWatch)
	}

	if req.Amount >= 10000 && r.Verdict == VerdictOK {
		r.Verdict = VerdictWatch
		r.USFlags = append(r.USFlags, "Wyższa kwota — większa szansa na zainteresowanie przy kontroli")
		r.Tips = append(r.Tips, "Przy droższym środku trwałym rozważ ewidencję / amortyzację (liniowy/skala).")
	}

	if p.TaxForm == "ryczalt" && p.VatPayer && r.Verdict != VerdictRisk {
		r.Tips = append(r.Tips, "Vatowiec na ryczałcie: pilnuj, czy odliczenie VAT ma związek z działalnością opodatkowaną.")
	}

	if !req.CashOK && req.Amount > 0 {
		r.Tips = append(r.Tips, "Cashflow: przy obecnej rezerwie na podatki/ZUS ten zakup może być napięty płynnościowo.")
	}

	return r
}

func taxFormNote(form string, vat bool) string {
	switch form {
	case "ryczalt":
		msg := "Ryczałt: wydatki nie zmniejszają PIT. "
		if vat {
			msg += "Sensowność zakupu firmowego dotyczy głównie VAT i organizacji kosztów, nie „wrzutki w koszty” PIT."
		} else {
			msg += "Zakup firmowy nie da ulgi w PIT — decyzja to głównie gotówka i sens biznesowy."
		}
		return msg
	case "liniowy":
		return "Liniowy 19%: koszt może obniżyć podstawę, jeśli jest poniesiony w celu osiągnięcia przychodów i prawidłowo udokumentowany."
	default:
		return "Skala podatkowa: jak wyżej — koszt KUP musi mieć związek z przychodem; US kwestionuje wydatki prywatne i słabo udokumentowane."
	}
}

func normalizePKD(codes []string) []string {
	var out []string
	for _, c := range codes {
		c = strings.TrimSpace(c)
		c = strings.ReplaceAll(c, " ", "")
		if c == "" {
			continue
		}
		out = append(out, strings.ToUpper(c))
	}
	return out
}

func hasITPKD(pkd []string) bool {
	for _, c := range pkd {
		if strings.HasPrefix(c, "62") || strings.HasPrefix(c, "63") || strings.HasPrefix(c, "58") || strings.HasPrefix(c, "70") || strings.HasPrefix(c, "73") {
			return true
		}
	}
	return false
}

func hasCraftPKD(pkd []string) bool {
	for _, c := range pkd {
		if strings.HasPrefix(c, "41") || strings.HasPrefix(c, "42") || strings.HasPrefix(c, "43") || strings.HasPrefix(c, "81") {
			return true
		}
	}
	return false
}

func pkdFitLabel(pkd []string, itemLow string) string {
	if len(pkd) == 0 {
		return "brak PKD w profilu"
	}
	if hasITPKD(pkd) && containsAny(itemLow, safeITKeywords) {
		return "wysokie dopasowanie do PKD IT/usług"
	}
	if hasCraftPKD(pkd) && containsAny(itemLow, safeCraftKeywords) {
		return "wysokie dopasowanie do PKD budowlanych"
	}
	if containsAny(itemLow, riskyKeywords) {
		return "słabe / brak dopasowania do typowej działalności"
	}
	return "do indywidualnej oceny względem PKD: " + strings.Join(pkd, ", ")
}

func pkdMentionsFit(pkd []string, itemLow string) bool {
	return (hasITPKD(pkd) && containsAny(itemLow, safeITKeywords)) ||
		(hasCraftPKD(pkd) && containsAny(itemLow, safeCraftKeywords))
}

func containsAny(hay string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(hay, n) {
			return true
		}
	}
	return false
}

func worse(a, b Verdict) Verdict {
	rank := map[Verdict]int{VerdictOK: 0, VerdictWatch: 1, VerdictRisk: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func SplitPKD(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '/' || unicode.IsSpace(r)
	})
	return normalizePKD(fields)
}

func FormatVerdict(v Verdict) string {
	switch v {
	case VerdictOK:
		return "Raczej OK dla firmy"
	case VerdictRisk:
		return "Ryzykowne wobec US"
	default:
		return "Uwaga — szara strefa"
	}
}

func ExplainAmount(amount float64) string {
	if amount <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f zł", amount)
}
