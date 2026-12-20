package wazapay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// DefaultBaseURL é o servidor da API (o mesmo para as chaves de teste e as
// reais; é a chave que escolhe o modo).
const DefaultBaseURL = "https://api-wazapay.savanapoint.com"

// Client é o cliente da API do WazaPay.
//
//	cli, err := wazapay.New("sk_test_...")
//
// Sem dependências de runtime além da biblioteca-padrão. É seguro usá-lo de
// várias goroutines.
type Client struct {
	apiKey      string
	baseURL     string
	httpClient  *http.Client
	maxRetries  int
	backoffBase time.Duration

	// Recursos.
	PaymentIntents *PaymentIntents
	Checkouts      *Checkouts
}

// Option configura o cliente em New.
type Option func(*clientConfig)

type clientConfig struct {
	baseURL     string
	httpClient  *http.Client
	timeout     time.Duration
	maxRetries  int
	backoffBase time.Duration
}

// WithBaseURL muda o endereço da API (por exemplo para testes).
func WithBaseURL(u string) Option { return func(c *clientConfig) { c.baseURL = u } }

// WithHTTPClient passa um *http.Client próprio (proxy, transporte, etc.). Se o
// passar, WithTimeout é ignorado — ponha o timeout no seu client.
func WithHTTPClient(h *http.Client) Option { return func(c *clientConfig) { c.httpClient = h } }

// WithTimeout define o tempo máximo por tentativa. Por omissão 30s.
func WithTimeout(d time.Duration) Option { return func(c *clientConfig) { c.timeout = d } }

// WithMaxRetries define as retentativas além da primeira tentativa (só onde é
// seguro repetir: sem resposta, 429, ou 5xx). Por omissão 2.
func WithMaxRetries(n int) Option { return func(c *clientConfig) { c.maxRetries = n } }

// WithBackoffBase define a base da espera entre retentativas. Por omissão
// 250ms (depois 500ms, 1s, ...).
func WithBackoffBase(d time.Duration) Option { return func(c *clientConfig) { c.backoffBase = d } }

// New cria um cliente. apiKey é a chave sk_ (servidor) ou pk_ (publicável).
func New(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("wazapay: a chave de API é obrigatória")
	}
	cfg := &clientConfig{
		baseURL:     DefaultBaseURL,
		timeout:     30 * time.Second,
		maxRetries:  2,
		backoffBase: 250 * time.Millisecond,
	}
	for _, o := range opts {
		o(cfg)
	}
	httpClient := cfg.httpClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: cfg.timeout}
	}
	maxRetries := cfg.maxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	c := &Client{
		apiKey:      apiKey,
		baseURL:     strings.TrimRight(cfg.baseURL, "/"),
		httpClient:  httpClient,
		maxRetries:  maxRetries,
		backoffBase: cfg.backoffBase,
	}
	c.PaymentIntents = &PaymentIntents{client: c}
	c.Checkouts = &Checkouts{client: c}
	return c, nil
}

// BaseURL devolve o endereço da API em uso.
func (c *Client) BaseURL() string { return c.baseURL }

// IsTestMode diz se a chave é de sandbox.
func (c *Client) IsTestMode() bool { return strings.Contains(c.apiKey, "_test_") }

// NewIdempotencyKey gera uma chave idempotente (ver o pacote).
func (c *Client) NewIdempotencyKey() string { return NewIdempotencyKey() }

// Do faz um pedido à API e descodifica a resposta em out (que pode ser nil).
//
// É o acesso genérico a qualquer rota — os recursos tipados (Checkouts,
// PaymentIntents) são atalhos por cima dele. Repete onde é seguro: sem
// resposta, 429, ou 5xx. A chave idempotente, se estiver no corpo, é fixada
// antes do ciclo de retentativas.
//
//	var out map[string]any
//	err := cli.Do(ctx, "GET", "/ledger/v1/deposits/"+id, nil, nil, &out)
func (c *Client) Do(ctx context.Context, method, path string, body any, query url.Values, out any) error {
	reqURL := c.baseURL + path
	if len(query) > 0 {
		reqURL += "?" + query.Encode()
	}

	var encoded []byte
	var idempotencyKey string
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("wazapay: não foi possível serializar o corpo: %w", err)
		}
		var probe map[string]json.RawMessage
		if json.Unmarshal(encoded, &probe) == nil {
			if raw, ok := probe["idempotencyKey"]; ok {
				_ = json.Unmarshal(raw, &idempotencyKey)
			}
		}
	}

	backoff := c.backoffBase
	for attempt := 0; ; attempt++ {
		err := c.send(ctx, method, reqURL, encoded, idempotencyKey, out)
		if err == nil {
			return nil
		}
		if !retryable(err) || attempt >= c.maxRetries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
}

func (c *Client) send(ctx context.Context, method, reqURL string, encoded []byte, idempotencyKey string, out any) error {
	var bodyReader io.Reader
	if encoded != nil {
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return &ConnectionError{Message: fmt.Sprintf("Não foi possível preparar o pedido: %v.", err)}
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("wazapay-go/%s go/%s", Version, strings.TrimPrefix(runtime.Version(), "go")))
	if encoded != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &ConnectionError{Message: fmt.Sprintf("Não foi possível contactar o WazaPay: %v. O pedido PODE ter sido processado — repita com a mesma chave idempotente.", err)}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return &ConnectionError{Message: fmt.Sprintf("Não foi possível ler a resposta: %v. O pedido PODE ter sido processado — repita com a mesma chave idempotente.", err)}
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded == nil {
		return &APIError{StatusCode: resp.StatusCode, Code: "INVALID_RESPONSE", Message: "Resposta ilegível do servidor."}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return toError(resp.StatusCode, decoded)
	}

	if out != nil {
		payload := raw
		if d, ok := decoded["data"]; ok {
			switch d.(type) {
			case map[string]any, []any:
				if dm, err := json.Marshal(d); err == nil {
					payload = dm
				}
			}
		}
		if err := json.Unmarshal(payload, out); err != nil {
			return fmt.Errorf("wazapay: não foi possível ler a resposta: %w", err)
		}
	}
	return nil
}

func retryable(err error) bool {
	var ce *ConnectionError
	if errors.As(err, &ce) {
		return true
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.StatusCode >= 500 || ae.StatusCode == 429
	}
	return false
}
