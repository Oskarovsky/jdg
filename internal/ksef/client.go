package ksef

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Client struct {
	Env    Env
	HTTP   *http.Client
	NIP    string
	Token  string // long-lived KSeF API token from Aplikacja Podatnika
	Access string // short-lived JWT after auth
}

func New(env Env, nip, token string) *Client {
	return &Client{
		Env:   env,
		HTTP:  &http.Client{Timeout: 45 * time.Second},
		NIP:   digitsOnly(nip),
		Token: token,
	}
}

type challengeResp struct {
	Challenge   string `json:"challenge"`
	TimestampMs int64  `json:"timestampMs"`
}

type publicKeyCert struct {
	Certificate string   `json:"certificate"`
	PublicKeyID string   `json:"publicKeyId"`
	Usage       []string `json:"usage"`
}

type authInitResp struct {
	ReferenceNumber     string `json:"referenceNumber"`
	AuthenticationToken struct {
		Token string `json:"token"`
	} `json:"authenticationToken"`
}

type authStatusResp struct {
	Status struct {
		Code        int      `json:"code"`
		Description string   `json:"description"`
		Details     []string `json:"details"`
	} `json:"status"`
}

type tokensResp struct {
	AccessToken struct {
		Token string `json:"token"`
	} `json:"accessToken"`
	RefreshToken struct {
		Token string `json:"token"`
	} `json:"refreshToken"`
}

type InvoiceMeta struct {
	KSeFNumber    string  `json:"ksefNumber"`
	InvoiceNumber string  `json:"invoiceNumber"`
	IssueDate     string  `json:"issueDate"`
	NetAmount     float64 `json:"netAmount"`
	VATAmount     float64 `json:"vatAmount"`
	GrossAmount   float64 `json:"grossAmount"`
	Currency      string  `json:"currency"`
	Seller        struct {
		NIP  string `json:"nip"`
		Name string `json:"name"`
	} `json:"seller"`
	Buyer struct {
		Identifier struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"identifier"`
		Name string `json:"name"`
	} `json:"buyer"`
}

type queryResp struct {
	HasMore   bool          `json:"hasMore"`
	Invoices  []InvoiceMeta `json:"invoices"`
}

func (c *Client) Authenticate(ctx context.Context) error {
	if c.NIP == "" || c.Token == "" {
		return fmt.Errorf("brak NIP lub tokenu KSeF")
	}
	var ch challengeResp
	if err := c.doJSON(ctx, http.MethodPost, "/auth/challenge", nil, "", &ch); err != nil {
		return fmt.Errorf("challenge: %w", err)
	}
	var certs []publicKeyCert
	if err := c.doJSON(ctx, http.MethodGet, "/security/public-key-certificates", nil, "", &certs); err != nil {
		return fmt.Errorf("public keys: %w", err)
	}
	var encCert *publicKeyCert
	for i := range certs {
		for _, u := range certs[i].Usage {
			if u == "KsefTokenEncryption" {
				encCert = &certs[i]
				break
			}
		}
		if encCert != nil {
			break
		}
	}
	if encCert == nil {
		return fmt.Errorf("brak certyfikatu KsefTokenEncryption")
	}
	encrypted, err := EncryptTokenOAEP(encCert.Certificate, c.Token, ch.TimestampMs)
	if err != nil {
		return err
	}
	body := map[string]any{
		"challenge": ch.Challenge,
		"contextIdentifier": map[string]string{
			"type":  "Nip",
			"value": c.NIP,
		},
		"encryptedToken": encrypted,
		"publicKeyId":    encCert.PublicKeyID,
	}
	var init authInitResp
	if err := c.doJSON(ctx, http.MethodPost, "/auth/ksef-token", body, "", &init); err != nil {
		return fmt.Errorf("ksef-token: %w", err)
	}
	opTok := init.AuthenticationToken.Token
	deadline := time.Now().Add(90 * time.Second)
	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout auth status")
		}
		var st authStatusResp
		if err := c.doJSON(ctx, http.MethodGet, "/auth/"+url.PathEscape(init.ReferenceNumber), nil, opTok, &st); err != nil {
			return fmt.Errorf("auth status: %w", err)
		}
		switch st.Status.Code {
		case 200:
			var tok tokensResp
			if err := c.doJSON(ctx, http.MethodPost, "/auth/token/redeem", nil, opTok, &tok); err != nil {
				return fmt.Errorf("redeem: %w", err)
			}
			c.Access = tok.AccessToken.Token
			return nil
		case 100:
			time.Sleep(800 * time.Millisecond)
			continue
		default:
			detail := st.Status.Description
			if len(st.Status.Details) > 0 {
				detail += ": " + st.Status.Details[0]
			}
			return fmt.Errorf("auth failed (%d): %s", st.Status.Code, detail)
		}
	}
}

// QuerySubject pulls invoice metadata. subjectType: Subject1=seller(sales), Subject2=buyer(purchases).
func (c *Client) QuerySubject(ctx context.Context, subjectType string, from, to time.Time) ([]InvoiceMeta, error) {
	if c.Access == "" {
		if err := c.Authenticate(ctx); err != nil {
			return nil, err
		}
	}
	var all []InvoiceMeta
	page := 0
	for {
		body := map[string]any{
			"subjectType": subjectType,
			"dateRange": map[string]any{
				"dateType": "Issue",
				"from":     from.UTC().Format(time.RFC3339),
				"to":       to.UTC().Format(time.RFC3339),
			},
		}
		q := url.Values{}
		q.Set("pageOffset", strconv.Itoa(page))
		q.Set("pageSize", "100")
		q.Set("sortOrder", "Asc")
		path := "/invoices/query/metadata?" + q.Encode()
		var resp queryResp
		if err := c.doJSON(ctx, http.MethodPost, path, body, c.Access, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Invoices...)
		if !resp.HasMore {
			break
		}
		page++
		if page > 50 {
			break
		}
	}
	return all, nil
}

func (c *Client) DownloadXML(ctx context.Context, ksefNumber string) ([]byte, error) {
	if c.Access == "" {
		if err := c.Authenticate(ctx); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Env.BaseURL()+"/invoices/ksef/"+url.PathEscape(ksefNumber), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Access)
	req.Header.Set("Accept", "application/xml")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("download %s: %s", res.Status, truncate(string(b), 300))
	}
	return b, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, bearer string, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Env.BaseURL()+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s — %s", method, path, res.Status, truncate(string(b), 400))
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
