# wazapay-go

SDK oficial da WazaPay para Go. Fala a API pública (HTTP com JSON). **Só
biblioteca-padrão** — num SDK de pagamentos, cada dependência é mais uma porta
para código que ninguém desta casa leu, num processo que tem a chave secreta em
memória.

Go 1.21 ou mais recente.

## Instalar

```sh
go get github.com/WazaPay/go-sdk
```

```go
import wazapay "github.com/WazaPay/go-sdk"
```

## Cobrar

```go
cli, err := wazapay.New("sk_test_...")
if err != nil {
	log.Fatal(err)
}

chk, err := cli.Checkouts.Create(ctx, wazapay.CreateCheckoutParams{
	Title:       "Encomenda #1001",
	Amount:      wazapay.MustMoneyFromString("150.00", "MZN"),
	RedirectURL: "https://a-sua-loja.co.mz/obrigado",
	Metadata:    map[string]any{"orderId": "1001"},
})
if err != nil {
	log.Fatal(err)
}

// Mande o cliente para aqui — é onde ele paga.
http.Redirect(w, r, chk.HostedURL, http.StatusSeeOther)
```

O desfecho chega por webhook. Não o deduza do redirect — o redirect não prova
pagamento nenhum.

## A regra que não dobra

Entregue a encomenda só depois de **uma** destas duas:

1. um **webhook assinado**, verificado com `wazapay.VerifyWebhook()`; ou
2. uma **consulta servidor-a-servidor** — `cli.Checkouts.Status(ctx, id, "")`.

## Três coisas que se pagam caro por não saber

### 1. Dinheiro tem quatro casas decimais, não duas

A escala do ledger é de 4 casas: **150,00 MZN = 1 500 000** unidades menores (e
não 15 000). Por isso `Money` não se constrói a partir de um número — a unidade
tem de ser dita:

```go
wazapay.MoneyFromString("150.00", "MZN")   // do que um humano escreve
wazapay.MoneyFromMinorUnits(1500000, "MZN") // do que a API devolve
```

`MoneyFromString` recebe texto e não `float64` de propósito: `19.99` em binário
não é 19,99, e multiplicar por 10000 inventaria um cêntimo. Um cêntimo por
transacção parece nada até se somarem um milhão delas.

### 2. `pending` não é `failed`

`PAYMENT_ALREADY_IN_PROGRESS` (um `ErrConflict`) **não** é uma avaria — quer
dizer que o pedido está no telemóvel do cliente à espera de confirmação.
Tratá-lo como erro transitório e repetir é como se cobra duas vezes a mesma
pessoa.

### 3. Os webhooks verificam-se sobre o corpo CRU

```go
func handler(w http.ResponseWriter, r *http.Request) {
	corpo, _ := io.ReadAll(r.Body) // os bytes que chegaram, não o JSON re-serializado

	ev, err := wazapay.VerifyWebhook(
		corpo,
		r.Header.Get(wazapay.SignatureHeader),
		os.Getenv("WAZAPAY_WEBHOOK_SECRET"), // o signingSecret da subscrição (whsec_...)
		wazapay.DefaultWebhookTolerance,
	)
	if err != nil {
		http.Error(w, "assinatura inválida", http.StatusBadRequest)
		return
	}

	// Deduplique pelo ev.ID: reenviamos até receber 2xx.
	switch ev.EventType {
	case "payment.succeeded":
		// ... entregar a encomenda
	}
	w.WriteHeader(http.StatusOK)
}
```

Voltar a serializar o JSON descodificado produz outros bytes (ordem das chaves,
espaços) e a verificação falha sem razão aparente. Leia o corpo cru.

## Idempotência

O SDK põe uma chave idempotente em toda a escrita que não traga a sua — é o que
torna as retentativas seguras. Para poder repetir um pedido você mesmo depois de
um processo morrer a meio, fixe a sua:

```go
cli.PaymentIntents.Create(ctx, wazapay.CreatePaymentIntentParams{
	Amount:         wazapay.MustMoneyFromString("150.00", "MZN"),
	IdempotencyKey: "a-sua-chave-estável",
})
```

## Modo de teste

É a **chave** que escolhe o modo, no mesmo servidor: `sk_test_` fala com o
sandbox, `sk_live_` com o real. `cli.IsTestMode()` diz qual está em uso.

## Erros

Tudo o que a API recusa vem como `*wazapay.APIError` (com `Code` estável e
`Message` para humanos). Agrupe por categoria com `errors.Is`:

```go
_, err := cli.PaymentIntents.Refund(ctx, id, wazapay.RefundParams{})
switch {
case errors.Is(err, wazapay.ErrConflict):   // 409
case errors.Is(err, wazapay.ErrValidation): // 400/422
case errors.Is(err, wazapay.ErrConnection): // sem resposta — repita com a mesma chave
}

var apiErr *wazapay.APIError
if errors.As(err, &apiErr) && apiErr.Code == "REFUND_EXCEEDS_PAID_AMOUNT" {
	// ...
}
```

## Opções do cliente

```go
cli, _ := wazapay.New("sk_test_...",
	wazapay.WithTimeout(10*time.Second),
	wazapay.WithMaxRetries(3),         // repete sem resposta, 429 e 5xx
	wazapay.WithHTTPClient(meuClient), // proxy/transporte próprio
)
```

## Recursos

Tipados: `cli.Checkouts` (`Create`, `Retrieve`, `Status`, `PayWithMobileMoney`,
`HostedURL`) e `cli.PaymentIntents` (`Create`, `Retrieve`, `Update`, `Cancel`,
`Refund`, `ListRefunds`).

Para qualquer outra rota (links, códigos, QR, depósitos, subscrições), use o
acesso genérico:

```go
var out map[string]any
err := cli.Do(ctx, "GET", "/ledger/v1/deposits/"+id, nil, nil, &out)
```

## Testes

```sh
go test ./...
```
