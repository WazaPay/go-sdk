package wazapay

import (
	"context"
	"net/url"
)

// PaymentIntents são as cobranças. O payment intent é a cobrança em si; links,
// códigos e QR são maneiras de a apresentar.
type PaymentIntents struct{ client *Client }

// PaymentIntent é uma cobrança.
type PaymentIntent struct {
	ID                string         `json:"id"`
	Amount            Money          `json:"amount"`
	Status            string         `json:"status"`
	ReceiverAccountID string         `json:"receiverAccountId"`
	PayerAccountID    string         `json:"payerAccountId,omitempty"`
	Method            string         `json:"method,omitempty"`
	Metadata          map[string]any `json:"metadata,omitempty"`
	// Fee é a taxa do comerciante (MDR).
	Fee *Money `json:"fee,omitempty"`
	// Net é o que o comerciante recebeu; nil até ao pagamento.
	Net            *Money `json:"net,omitempty"`
	RefundedAmount *Money `json:"refundedAmount,omitempty"`
	FeeRefunded    *Money `json:"feeRefunded,omitempty"`
	// RefundStatus: "none", "partially_refunded" ou "refunded".
	RefundStatus string `json:"refundStatus,omitempty"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

// PaymentRefund é um reembolso, total ou parcial, de uma cobrança paga.
type PaymentRefund struct {
	ID              string `json:"id"`
	PaymentIntentID string `json:"paymentIntentId"`
	// Amount é o valor devolvido a quem pagou.
	Amount Money `json:"amount"`
	// FeeRefund é a parte da taxa que a WazaPay devolve ao comerciante.
	FeeRefund Money `json:"feeRefund"`
	// MerchantDebit é o que sai do saldo do comerciante (amount − feeRefund).
	MerchantDebit Money  `json:"merchantDebit"`
	Reason        string `json:"reason,omitempty"`
	// Status: "pending" (repita com a mesma chave), "succeeded" ou "failed".
	Status        string `json:"status"`
	FailureReason string `json:"failureReason,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

// PaymentIntentRefundResult é a resposta de Refund: o reembolso e a cobrança
// depois dele.
type PaymentIntentRefundResult struct {
	Refund        PaymentRefund `json:"refund"`
	PaymentIntent PaymentIntent `json:"paymentIntent"`
}

// PaymentIntentRefundList é a resposta de ListRefunds.
type PaymentIntentRefundList struct {
	PaymentIntent PaymentIntent   `json:"paymentIntent"`
	Refunds       []PaymentRefund `json:"refunds"`
}

// CreatePaymentIntentParams são os campos para criar uma cobrança.
type CreatePaymentIntentParams struct {
	// ReceiverAccountID: a conta que recebe (tem de lhe pertencer). Omissão: a
	// conta do negócio da chave sk_.
	ReceiverAccountID string         `json:"receiverAccountId,omitempty"`
	Amount            Money          `json:"amount"`
	PayerAccountID    string         `json:"payerAccountId,omitempty"`
	Metadata          map[string]any `json:"metadata,omitempty"`
	IdempotencyKey    string         `json:"idempotencyKey,omitempty"`
}

// RefundParams são os campos para reembolsar uma cobrança paga.
type RefundParams struct {
	// Amount: nil devolve o que falta devolver. Na moeda da cobrança.
	Amount *Money `json:"amount,omitempty"`
	// Reason: até 500 caracteres; vai no aviso payment.refunded.
	Reason         string `json:"reason,omitempty"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

// Create cria uma cobrança.
func (r *PaymentIntents) Create(ctx context.Context, p CreatePaymentIntentParams) (*PaymentIntent, error) {
	if p.IdempotencyKey == "" {
		p.IdempotencyKey = NewIdempotencyKey()
	}
	var out PaymentIntent
	if err := r.client.Do(ctx, "POST", "/ledger/v1/payment-intents", p, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Retrieve lê uma cobrança pelo id.
func (r *PaymentIntents) Retrieve(ctx context.Context, id string) (*PaymentIntent, error) {
	var out PaymentIntent
	if err := r.client.Do(ctx, "GET", "/ledger/v1/payment-intents/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update junta chaves à metadata, ou cancela (status "failed"/"canceled"). Só
// quem recebe o pode fazer. Um PATCH que repõe os mesmos campos é idempotente
// por natureza, por isso não leva chave.
func (r *PaymentIntents) Update(ctx context.Context, id string, status string, metadata map[string]any) (*PaymentIntent, error) {
	body := map[string]any{}
	if status != "" {
		body["status"] = status
	}
	if metadata != nil {
		body["metadata"] = metadata
	}
	var out PaymentIntent
	if err := r.client.Do(ctx, "PATCH", "/ledger/v1/payment-intents/"+url.PathEscape(id), body, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Cancel cancela uma cobrança por pagar (fica "failed"; cancelar outra vez não
// faz mal). Uma com pagamento em curso responde ErrConflict
// (PAYMENT_ALREADY_IN_PROGRESS); uma já paga, PAYMENT_INTENT_TERMINAL — para
// essa, Refund.
func (r *PaymentIntents) Cancel(ctx context.Context, id string) (*PaymentIntent, error) {
	return r.Update(ctx, id, "canceled", nil)
}

// Refund reembolsa, total ou parcialmente, uma cobrança paga. Só quem recebeu.
// Leva chave idempotente: repetir com a mesma chave devolve o mesmo reembolso,
// sem devolver duas vezes.
func (r *PaymentIntents) Refund(ctx context.Context, id string, p RefundParams) (*PaymentIntentRefundResult, error) {
	if p.IdempotencyKey == "" {
		p.IdempotencyKey = NewIdempotencyKey()
	}
	var out PaymentIntentRefundResult
	if err := r.client.Do(ctx, "POST", "/ledger/v1/payment-intents/"+url.PathEscape(id)+"/refunds", p, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListRefunds lê os reembolsos de uma cobrança, com a cobrança como está agora.
func (r *PaymentIntents) ListRefunds(ctx context.Context, id string) (*PaymentIntentRefundList, error) {
	var out PaymentIntentRefundList
	if err := r.client.Do(ctx, "GET", "/ledger/v1/payment-intents/"+url.PathEscape(id)+"/refunds", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
