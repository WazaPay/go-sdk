// Package wazapay é o SDK oficial da WazaPay para Go.
//
// Fala a API pública da WazaPay (HTTP com JSON). Só biblioteca-padrão: num SDK
// de pagamentos, cada dependência é mais uma porta para código que ninguém
// desta casa leu, num processo que tem a chave secreta em memória.
//
// Começar:
//
//	cli, err := wazapay.New("sk_test_...")
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	chk, err := cli.Checkouts.Create(ctx, wazapay.CreateCheckoutParams{
//		Title:  "Encomenda #1001",
//		Amount: wazapay.MustMoneyFromString("150.00", "MZN"),
//	})
//	if err != nil {
//		log.Fatal(err)
//	}
//	// Mande o cliente para chk.HostedURL (ou cli.Checkouts.HostedURL(chk.ID)).
//
// O modo (teste ou real) vem da própria chave: sk_test_ fala com o sandbox,
// sk_live_ com o real — no mesmo servidor. Não há um endereço de sandbox à
// parte para alguém se esquecer de trocar.
//
// Dinheiro tem QUATRO casas decimais, não duas (150,00 MZN = 1 500 000 unidades
// menores). Por isso [Money] não se constrói com um número: use
// [MoneyFromString] ("150.00") ou [MoneyFromMinorUnits] (1500000).
//
// A confirmação de um pagamento chega por webhook assinado — verifique-o com
// [VerifyWebhook], sempre sobre o corpo CRU do pedido.
package wazapay
