package kup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type AIClient interface {
	Enabled() bool
	Assess(ctx context.Context, p Profile, req Request, base Result) (*Result, error)
}

type OpenAICompat struct {
	APIKey  string
	BaseURL string
	Model   string
	HTTP    *http.Client
}

func NewAIFromEnv() AIClient {
	key := os.Getenv("OPENAI_API_KEY")
	if key == "" {
		key = os.Getenv("LLM_API_KEY")
	}
	if key == "" {
		return &OpenAICompat{}
	}
	base := os.Getenv("LLM_BASE_URL")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &OpenAICompat{
		APIKey:  key,
		BaseURL: strings.TrimRight(base, "/"),
		Model:   model,
		HTTP:    &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *OpenAICompat) Enabled() bool {
	return c != nil && c.APIKey != ""
}

type aiJSON struct {
	Verdict string   `json:"verdict"` // ok|uwaga|ryzyko
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Reasons []string `json:"reasons"`
	USFlags []string `json:"us_flags"`
	Tips    []string `json:"tips"`
	PKDFit  string   `json:"pkd_fit"`
}

func (c *OpenAICompat) Assess(ctx context.Context, p Profile, req Request, base Result) (*Result, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("brak API key")
	}
	sys := `Jesteś asystentem dla polskiej JDG (jednoosobowa działalność). Oceniasz, czy planowany zakup ma sens jako wydatek firmowy względem PKD i czy Urząd Skarbowy może się przyczepić.
Nie jesteś doradcą podatkowym — to ocena zarządcza / edukacyjna.
Zasady:
- skala/liniowy: koszt musi mieć związek z przychodem (KUP); prywatne = ryzyko
- ryczałt: koszt NIE obniża PIT; nadal oceń sens firmowy i VAT jeśli vatowiec
- użytek mieszany (telefon, auto, laptop) = często "uwaga"
- luksus / hobby / konsumpcja = "ryzyko"
Odpowiedz WYŁĄCZNIE JSON:
{"verdict":"ok|uwaga|ryzyko","title":"...","summary":"...","reasons":["..."],"us_flags":["..."],"tips":["..."],"pkd_fit":"..."}`

	user := fmt.Sprintf(`Firma: %s
NIP: %s
Forma: %s (VAT płatnik: %v)
PKD: %s
Opis działalności: %s

Zakup: %s
Kwota: %.2f PLN
Cel podany przez użytkownika: %s

Wstępna ocena regułowa: verdict=%s, summary=%s
`, p.BusinessName, p.NIP, p.TaxForm, p.VatPayer, strings.Join(p.PKD, ", "), p.Description,
		req.Item, req.Amount, req.Purpose, base.Verdict, base.Summary)

	body := map[string]any{
		"model": c.Model,
		"messages": []map[string]string{
			{"role": "system", "content": sys},
			{"role": "user", "content": user},
		},
		"temperature": 0.2,
		"response_format": map[string]string{
			"type": "json_object",
		},
	}
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("llm %s: %s", res.Status, truncate(string(raw), 240))
	}
	var envelope struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Choices) == 0 {
		return nil, fmt.Errorf("pusta odpowiedź LLM")
	}
	content := strings.TrimSpace(envelope.Choices[0].Message.Content)
	var parsed aiJSON
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return nil, fmt.Errorf("json LLM: %w", err)
	}
	v := VerdictWatch
	switch strings.ToLower(parsed.Verdict) {
	case "ok":
		v = VerdictOK
	case "ryzyko", "risk":
		v = VerdictRisk
	case "uwaga", "watch", "caution":
		v = VerdictWatch
	}
	out := &Result{
		Verdict:     v,
		Title:       nonEmpty(parsed.Title, FormatVerdict(v)),
		Summary:     nonEmpty(parsed.Summary, base.Summary),
		Reasons:     parsed.Reasons,
		USFlags:     parsed.USFlags,
		Tips:        parsed.Tips,
		TaxFormNote: base.TaxFormNote,
		PKDFit:      nonEmpty(parsed.PKDFit, base.PKDFit),
	}
	if len(out.Reasons) == 0 {
		out.Reasons = base.Reasons
	}
	return out, nil
}

func nonEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
