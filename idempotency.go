package wazapay

import (
	"crypto/rand"
	"encoding/hex"
)

// NewIdempotencyKey gera uma chave idempotente: 16 bytes aleatórios em
// hexadecimal (32 caracteres, o mesmo que os SDKs Node e PHP).
//
// O SDK põe uma em toda a escrita que não traga a sua — é o que torna as
// retentativas seguras, e a diferença entre um retry inofensivo e um cliente
// debitado duas vezes.
func NewIdempotencyKey() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand não falha num sistema são; se falhar, não há como
		// continuar em segurança numa biblioteca de pagamentos.
		panic("wazapay: sem fonte de aleatoriedade: " + err.Error())
	}
	return hex.EncodeToString(b)
}
