package wazapay

import (
	"errors"
	"fmt"
)

// Sentinelas para errors.Is. O errorCode (campo Code de APIError) é estável e é
// o que se deve programar; estas sentinelas agrupam-no por categoria de HTTP.
//
//	_, err := cli.PaymentIntents.Refund(ctx, id, wazapay.RefundParams{})
//	if errors.Is(err, wazapay.ErrConflict) { ... }
var (
	// ErrConnection: não houve resposta. O pedido PODE ter sido processado —
	// repita com a MESMA chave idempotente.
	ErrConnection = errors.New("wazapay: sem resposta do servidor")
	// ErrSignatureVerification: o webhook não veio de nós, veio adulterado, ou
	// é velho de mais.
	ErrSignatureVerification = errors.New("wazapay: assinatura de webhook inválida")
	// ErrAuthentication (401): chave em falta, inválida, revogada, ou negócio
	// ainda por verificar.
	ErrAuthentication = errors.New("wazapay: autenticação falhou")
	// ErrPermission (403): a chave é válida mas não chega (conta de outro
	// negócio, ou uma chave pk_ numa escrita).
	ErrPermission = errors.New("wazapay: sem permissão")
	// ErrNotFound (404).
	ErrNotFound = errors.New("wazapay: não encontrado")
	// ErrConflict (409): o pedido colide com o estado actual (por exemplo
	// PAYMENT_ALREADY_IN_PROGRESS — que NÃO é uma avaria).
	ErrConflict = errors.New("wazapay: conflito com o estado actual")
	// ErrValidation (400 e 422).
	ErrValidation = errors.New("wazapay: pedido inválido")
	// ErrRateLimit (429).
	ErrRateLimit = errors.New("wazapay: demasiados pedidos")
)

// ConnectionError: não houve resposta do servidor.
type ConnectionError struct{ Message string }

func (e *ConnectionError) Error() string        { return e.Message }
func (e *ConnectionError) Is(target error) bool { return target == ErrConnection }

// SignatureError: a verificação de um webhook falhou.
type SignatureError struct{ Message string }

func (e *SignatureError) Error() string        { return e.Message }
func (e *SignatureError) Is(target error) bool { return target == ErrSignatureVerification }

// APIError: a API respondeu, e disse que não.
//
// Code é estável e é o que se deve programar; Message é para humanos e pode
// mudar.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	Body       map[string]any

	kind error
}

func (e *APIError) Error() string {
	if e.RequestID != "" {
		return fmt.Sprintf("[%d %s] %s (request %s)", e.StatusCode, e.Code, e.Message, e.RequestID)
	}
	return fmt.Sprintf("[%d %s] %s", e.StatusCode, e.Code, e.Message)
}

// Is permite errors.Is(err, wazapay.ErrConflict) e afins.
func (e *APIError) Is(target error) bool { return e.kind != nil && target == e.kind }

// toError traduz uma resposta de erro na excepção correspondente. A forma do
// corpo está fixada no OpenAPI: { success: false, error, message }.
func toError(status int, body map[string]any) *APIError {
	code, _ := body["error"].(string)
	if code == "" {
		code = "UNKNOWN_ERROR"
	}
	msg, _ := body["message"].(string)
	if msg == "" {
		msg = code
	}
	reqID, _ := body["request_id"].(string)

	e := &APIError{StatusCode: status, Code: code, Message: msg, RequestID: reqID, Body: body}
	switch status {
	case 401:
		e.kind = ErrAuthentication
	case 403:
		e.kind = ErrPermission
	case 404:
		e.kind = ErrNotFound
	case 409:
		e.kind = ErrConflict
	case 400, 422:
		e.kind = ErrValidation
	case 429:
		e.kind = ErrRateLimit
	}
	return e
}
