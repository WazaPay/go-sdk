package wazapay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cabeçalhos das assinaturas de webhook.
const (
	// SignatureHeader é a assinatura simples (hex do HMAC do corpo cru).
	SignatureHeader = "X-WazaPay-Signature"
	// TimedSignatureHeader é a assinatura com carimbo de tempo
	// (t=<unix>,v1=<hex>, HMAC de "<t>.<corpo>"). Prefira esta.
	TimedSignatureHeader = "WazaPay-Signature"
	// EventHeader traz o tipo do evento.
	EventHeader = "X-WazaPay-Event"
)

// DefaultWebhookTolerance é a tolerância por omissão para a idade do evento.
const DefaultWebhookTolerance = 5 * time.Minute

// WebhookEvent é um evento verificado.
type WebhookEvent struct {
	ID         string         `json:"id"`
	EventType  string         `json:"eventType"`
	CreatedAt  string         `json:"createdAt"`
	OccurredAt string         `json:"occurredAt,omitempty"`
	APIVersion string         `json:"apiVersion,omitempty"`
	Data       map[string]any `json:"data"`
	// Raw é o corpo descodificado por inteiro.
	Raw map[string]any `json:"-"`
}

// VerifyWebhook verifica e descodifica um webhook.
//
//	ev, err := wazapay.VerifyWebhook(corpoCru, r.Header.Get(wazapay.SignatureHeader), segredo, wazapay.DefaultWebhookTolerance)
//
// payload é o corpo CRU do pedido — os bytes que chegaram. Voltar a serializar
// o JSON descodificado produz outros bytes (ordem das chaves, espaços) e a
// verificação falha sem razão aparente. signature é o valor do cabeçalho
// X-WazaPay-Signature ou WazaPay-Signature. secret é o signingSecret da
// subscrição (whsec_...). tolerance a zero desliga a verificação de idade.
//
// O SDK NÃO deduplica nem ordena por si: reenviamos até receber 2xx, por isso
// guarde o ID do evento e ignore o que já viu.
func VerifyWebhook(payload []byte, signature, secret string, tolerance time.Duration) (*WebhookEvent, error) {
	header := strings.TrimSpace(signature)
	if header == "" {
		return nil, &SignatureError{Message: "Webhook sem cabeçalho de assinatura."}
	}
	if secret == "" {
		return nil, &SignatureError{Message: "O signingSecret da subscrição é obrigatório."}
	}

	var valid bool
	if strings.HasPrefix(header, "t=") {
		valid = timedSignatureOK(payload, header, secret, tolerance)
	} else {
		expected := hmacHex(secret, payload)
		received := strings.TrimSpace(stripSHA256Prefix(header))
		valid = hmac.Equal([]byte(expected), []byte(received))
	}
	if !valid {
		return nil, &SignatureError{Message: "Assinatura inválida. Verifique que está a usar o corpo CRU do pedido e o signingSecret desta subscrição."}
	}

	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, &SignatureError{Message: "Webhook com corpo inesperado."}
	}
	id, _ := raw["id"].(string)
	et, _ := raw["eventType"].(string)
	if id == "" || et == "" {
		return nil, &SignatureError{Message: "Webhook com corpo inesperado."}
	}

	var ev WebhookEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, &SignatureError{Message: "Webhook com corpo inesperado."}
	}
	ev.Raw = raw

	if tolerance > 0 {
		if err := requireRecent(ev.CreatedAt, tolerance); err != nil {
			return nil, err
		}
	}
	return &ev, nil
}

// TryVerifyWebhook é como VerifyWebhook mas devolve nil quando a assinatura não
// confere (para quem prefere um if). Não deixa passar nada que VerifyWebhook
// recusasse.
func TryVerifyWebhook(payload []byte, signature, secret string, tolerance time.Duration) *WebhookEvent {
	ev, err := VerifyWebhook(payload, signature, secret, tolerance)
	if err != nil {
		return nil
	}
	return ev
}

// timedSignatureOK verifica "t=<unix>,v1=<hex>[,v1=<hex>]": algum v1 confere e o
// t está dentro da tolerância.
func timedSignatureOK(payload []byte, header, secret string, tolerance time.Duration) bool {
	var t string
	var v1 []string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			t = kv[1]
		case "v1":
			v1 = append(v1, kv[1])
		}
	}
	if t == "" || !allDigits(t) || len(v1) == 0 {
		return false
	}
	if tolerance > 0 {
		ts, err := strconv.ParseInt(t, 10, 64)
		if err != nil {
			return false
		}
		diff := time.Now().Unix() - ts
		if diff < 0 {
			diff = -diff
		}
		if diff > int64(tolerance/time.Second) {
			return false
		}
	}
	expected := hmacHex(secret, []byte(t+"."), payload)
	for _, sig := range v1 {
		if hmac.Equal([]byte(expected), []byte(strings.TrimSpace(sig))) {
			return true
		}
	}
	return false
}

func requireRecent(createdAt string, tolerance time.Duration) error {
	if createdAt == "" {
		return &SignatureError{Message: "Webhook sem createdAt — não é possível verificar a idade."}
	}
	ts, err := parseTime(createdAt)
	if err != nil {
		return &SignatureError{Message: fmt.Sprintf("createdAt ilegível: %s", createdAt)}
	}
	// Também se recusa o futuro: um evento com data à frente é sinal de relógio
	// errado ou de manipulação.
	age := time.Since(ts)
	if age > tolerance || age < -tolerance {
		return &SignatureError{Message: fmt.Sprintf("Webhook fora da janela de tolerância (%ds). Pode ser uma repetição de um evento antigo, ou os relógios estão desalinhados.", int(age.Seconds()))}
	}
	return nil
}

func parseTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("formato de data desconhecido")
}

func hmacHex(secret string, parts ...[]byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	for _, p := range parts {
		mac.Write(p)
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func stripSHA256Prefix(s string) string {
	if len(s) >= 7 && strings.EqualFold(s[:7], "sha256=") {
		return s[7:]
	}
	return s
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
