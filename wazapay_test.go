package wazapay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMoneyFromString(t *testing.T) {
	m, err := MoneyFromString("150.00", "MZN")
	if err != nil {
		t.Fatal(err)
	}
	if m.MinorUnits() != 1_500_000 {
		t.Fatalf("150.00 devia dar 1500000, deu %d", m.MinorUnits())
	}
	if m.Currency() != "MZN" {
		t.Fatalf("moeda %q", m.Currency())
	}

	// A escala tem 4 casas: 19,99 são 199900, não 1999.
	if m2, _ := MoneyFromString("19.99", ""); m2.MinorUnits() != 199_900 {
		t.Fatalf("19.99 devia dar 199900, deu %d", m2.MinorUnits())
	}

	// Mais casas do que a escala é erro, não arredondamento silencioso.
	if _, err := MoneyFromString("1.23456", "MZN"); err == nil {
		t.Fatal("esperava erro por mais de 4 casas decimais")
	}
	// Um número disfarçado de string inválida.
	if _, err := MoneyFromString("abc", "MZN"); err == nil {
		t.Fatal("esperava erro de formato")
	}

	if got := MustMoneyFromString("150.00", "MZN").DecimalString(); got != "150.0000" {
		t.Fatalf("DecimalString %q", got)
	}
}

func TestMoneyJSON(t *testing.T) {
	b, err := json.Marshal(MustMoneyFromString("150.00", "MZN"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"amountMinorUnits":1500000,"currency":"MZN"}` {
		t.Fatalf("serialização %s", b)
	}

	// Lê número ou string, e normaliza a moeda.
	var m Money
	if err := json.Unmarshal([]byte(`{"amountMinorUnits":"1500000","currency":"mzn"}`), &m); err != nil {
		t.Fatal(err)
	}
	if m.MinorUnits() != 1_500_000 || m.Currency() != "MZN" {
		t.Fatalf("leu %d %s", m.MinorUnits(), m.Currency())
	}
}

func TestVerifyWebhookSimple(t *testing.T) {
	secret := "whsec_abc"
	body := []byte(`{"id":"evt_1","eventType":"payment.succeeded","createdAt":"2020-01-01T00:00:00Z"}`)
	sig := hmacHex(secret, body)

	ev, err := VerifyWebhook(body, sig, secret, 0) // tolerância 0 salta a idade
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "evt_1" || ev.EventType != "payment.succeeded" {
		t.Fatalf("evento %+v", ev)
	}

	// Aceita o prefixo sha256=.
	if _, err := VerifyWebhook(body, "sha256="+sig, secret, 0); err != nil {
		t.Fatalf("prefixo sha256=: %v", err)
	}
	// Segredo errado falha.
	if _, err := VerifyWebhook(body, sig, "whsec_errado", 0); !errors.Is(err, ErrSignatureVerification) {
		t.Fatalf("segredo errado: %v", err)
	}
	// Corpo adulterado falha.
	if _, err := VerifyWebhook([]byte(string(body)+" "), sig, secret, 0); !errors.Is(err, ErrSignatureVerification) {
		t.Fatalf("corpo adulterado: %v", err)
	}
	// TryVerify devolve nil em vez de erro.
	if TryVerifyWebhook(body, "lixo", secret, 0) != nil {
		t.Fatal("TryVerify devia dar nil")
	}
}

func TestVerifyWebhookTimed(t *testing.T) {
	secret := "whsec_abc"
	createdAt := time.Now().UTC().Format(time.RFC3339)
	body := []byte(fmt.Sprintf(`{"id":"evt_2","eventType":"payment.succeeded","createdAt":%q}`, createdAt))

	now := time.Now().Unix()
	sig := hmacHex(secret, []byte(fmt.Sprintf("%d.", now)), body)
	header := fmt.Sprintf("t=%d,v1=%s", now, sig)

	ev, err := VerifyWebhook(body, header, secret, DefaultWebhookTolerance)
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "evt_2" {
		t.Fatalf("evento %+v", ev)
	}

	// Carimbo velho fora da tolerância falha, mesmo com HMAC certo para esse t.
	old := time.Now().Add(-time.Hour).Unix()
	sigOld := hmacHex(secret, []byte(fmt.Sprintf("%d.", old)), body)
	if _, err := VerifyWebhook(body, fmt.Sprintf("t=%d,v1=%s", old, sigOld), secret, DefaultWebhookTolerance); !errors.Is(err, ErrSignatureVerification) {
		t.Fatalf("carimbo velho: %v", err)
	}
}

func TestToError(t *testing.T) {
	err := toError(409, map[string]any{"error": "PAYMENT_ALREADY_IN_PROGRESS", "message": "em curso", "request_id": "req_1"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("409 devia ser ErrConflict: %v", err)
	}
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != "PAYMENT_ALREADY_IN_PROGRESS" || ae.RequestID != "req_1" {
		t.Fatalf("APIError %+v", ae)
	}
	if !errors.Is(toError(401, nil), ErrAuthentication) {
		t.Fatal("401 devia ser ErrAuthentication")
	}
	if !errors.Is(toError(422, nil), ErrValidation) {
		t.Fatal("422 devia ser ErrValidation")
	}
}

func TestCheckoutsCreate(t *testing.T) {
	var gotAuth, gotUA, gotIdem, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		gotIdem = r.Header.Get("Idempotency-Key")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":"chk_1","status":"created","amount":{"amountMinorUnits":1500000,"currency":"MZN"},"ownerAccountId":"acc_1","title":"Encomenda","methods":["wallet"],"paymentIntentId":"pi_1","createdAt":"2026-01-01T00:00:00Z"}}`))
	}))
	defer srv.Close()

	cli, err := New("sk_test_x", WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	chk, err := cli.Checkouts.Create(context.Background(), CreateCheckoutParams{
		Title:  "Encomenda",
		Amount: MustMoneyFromString("150.00", "MZN"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if chk.ID != "chk_1" || chk.PaymentIntentID != "pi_1" {
		t.Fatalf("checkout %+v", chk)
	}
	if chk.Amount.MinorUnits() != 1_500_000 {
		t.Fatalf("amount %d", chk.Amount.MinorUnits())
	}
	if gotAuth != "Bearer sk_test_x" {
		t.Fatalf("Authorization %q", gotAuth)
	}
	if !strings.HasPrefix(gotUA, "wazapay-go/") {
		t.Fatalf("User-Agent %q", gotUA)
	}
	if gotIdem == "" {
		t.Fatal("faltou a Idempotency-Key automática")
	}
	if !strings.Contains(gotBody, `"amountMinorUnits":1500000`) {
		t.Fatalf("Money mal serializado: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"methods":["wallet","card","mobile_money"]`) {
		t.Fatalf("faltaram os methods por omissão: %s", gotBody)
	}
	if got := cli.Checkouts.HostedURL("chk_1"); got != srv.URL+"/hosted/checkout/chk_1" {
		t.Fatalf("HostedURL %q", got)
	}
	if !cli.IsTestMode() {
		t.Fatal("sk_test_ devia ser modo de teste")
	}
}

func TestErrorResponseNoRetryOn409(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success":false,"error":"CHECKOUT_ALREADY_PAID","message":"já pago"}`))
	}))
	defer srv.Close()

	cli, _ := New("sk_test_x", WithBaseURL(srv.URL), WithMaxRetries(2), WithBackoffBase(time.Millisecond))
	_, err := cli.Checkouts.Retrieve(context.Background(), "chk_1")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("esperava ErrConflict, deu %v", err)
	}
	if calls != 1 {
		t.Fatalf("um 409 não se repete: %d chamadas", calls)
	}
}

func TestRetryOn500(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"error":"UPSTREAM","message":"transitório"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":"chk_1","amount":{"amountMinorUnits":0,"currency":"MZN"}}}`))
	}))
	defer srv.Close()

	cli, _ := New("sk_test_x", WithBaseURL(srv.URL), WithMaxRetries(2), WithBackoffBase(time.Millisecond))
	chk, err := cli.Checkouts.Retrieve(context.Background(), "chk_1")
	if err != nil {
		t.Fatal(err)
	}
	if chk.ID != "chk_1" {
		t.Fatalf("checkout %+v", chk)
	}
	if calls != 2 {
		t.Fatalf("esperava 2 chamadas (1 falha + 1 ok), deu %d", calls)
	}
}
