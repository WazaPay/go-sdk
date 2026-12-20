package wazapay

import (
	"context"
	"net/url"
	"strings"
)

// Checkouts são os checkouts hospedados. A página vive em
// /hosted/checkout/{id} e é onde o cliente paga.
type Checkouts struct{ client *Client }

// Checkout é um checkout hospedado.
type Checkout struct {
	ID              string         `json:"id"`
	OwnerAccountID  string         `json:"ownerAccountId"`
	HostedURL       string         `json:"hostedUrl,omitempty"`
	Title           string         `json:"title"`
	Description     string         `json:"description,omitempty"`
	Amount          Money          `json:"amount"`
	Methods         []string       `json:"methods"`
	RedirectURL     string         `json:"redirectUrl,omitempty"`
	Metadata        map[string]any `json:"metadata,omitempty"`
	PaymentIntentID string         `json:"paymentIntentId"`
	CreatedAt       string         `json:"createdAt"`
}

// CheckoutStatusResult é o estado do pagamento de um checkout.
type CheckoutStatusResult struct {
	CheckoutID  string `json:"checkoutId"`
	Status      string `json:"status"`
	RedirectURL string `json:"redirectUrl,omitempty"`
}

// CheckoutMobileMoneyPayment é o pedido de pagamento por telemóvel acabado de
// enviar. Status diz o ponto do PEDIDO, não do pagamento — o desfecho vem por
// Status() ou pelo webhook.
type CheckoutMobileMoneyPayment struct {
	CheckoutID      string `json:"checkoutId"`
	ChargeID        string `json:"chargeId"`
	Status          string `json:"status"`
	ExpiresAt       string `json:"expiresAt,omitempty"`
	PaymentIntentID string `json:"paymentIntentId,omitempty"`
}

// CreateCheckoutParams são os campos para criar um checkout.
type CreateCheckoutParams struct {
	// OwnerAccountID: omissão, a conta do negócio da chave sk_.
	OwnerAccountID string `json:"ownerAccountId,omitempty"`
	Title          string `json:"title"`
	Description    string `json:"description,omitempty"`
	Amount         Money  `json:"amount"`
	// Methods: omissão ["wallet","card","mobile_money"].
	Methods        []string       `json:"methods,omitempty"`
	RedirectURL    string         `json:"redirectUrl,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
}

// PayWithMobileMoneyParams são os campos para enviar o pedido de pagamento ao
// telemóvel do cliente.
type PayWithMobileMoneyParams struct {
	// Provider: "mpesa", "emola" ou "mkesh".
	Provider string `json:"provider"`
	// MSISDN: o telemóvel, p.ex. "258840000000".
	MSISDN         string `json:"msisdn"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

// Create cria um checkout. Mande o cliente para o HostedURL devolvido.
func (r *Checkouts) Create(ctx context.Context, p CreateCheckoutParams) (*Checkout, error) {
	if p.IdempotencyKey == "" {
		p.IdempotencyKey = NewIdempotencyKey()
	}
	if len(p.Methods) == 0 {
		p.Methods = []string{"wallet", "card", "mobile_money"}
	}
	var out Checkout
	if err := r.client.Do(ctx, "POST", "/ledger/v1/checkouts", p, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Retrieve lê um checkout pelo id.
func (r *Checkouts) Retrieve(ctx context.Context, id string) (*Checkout, error) {
	var out Checkout
	if err := r.client.Do(ctx, "GET", "/ledger/v1/checkouts/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Status lê o estado do pagamento pela rota pública. Serve para o seu servidor
// confirmar antes de entregar — não a use em vez dos webhooks. paymentIntentID
// vazio dá o estado do checkout.
func (r *Checkouts) Status(ctx context.Context, id, paymentIntentID string) (*CheckoutStatusResult, error) {
	var q url.Values
	if paymentIntentID != "" {
		q = url.Values{"paymentIntentId": {paymentIntentID}}
	}
	var out CheckoutStatusResult
	if err := r.client.Do(ctx, "GET", "/ledger/v1/public/checkouts/"+url.PathEscape(id)+"/status", nil, q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PayWithMobileMoney envia o pedido de pagamento para o telemóvel do cliente,
// pela rota pública. Devolve quando foi ENVIADO, não quando foi pago.
func (r *Checkouts) PayWithMobileMoney(ctx context.Context, id string, p PayWithMobileMoneyParams) (*CheckoutMobileMoneyPayment, error) {
	if p.IdempotencyKey == "" {
		p.IdempotencyKey = NewIdempotencyKey()
	}
	var out CheckoutMobileMoneyPayment
	if err := r.client.Do(ctx, "POST", "/ledger/v1/public/checkouts/"+url.PathEscape(id)+"/pay", p, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// HostedURL é o URL da página onde o cliente paga.
func (r *Checkouts) HostedURL(id string) string {
	return strings.TrimRight(r.client.baseURL, "/") + "/hosted/checkout/" + url.PathEscape(id)
}
