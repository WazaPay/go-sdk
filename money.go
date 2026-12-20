package wazapay

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MoneyScale é o número de casas decimais da escala do ledger.
const MoneyScale = 4

// Money é um valor monetário em unidades menores (escala de 4 casas).
//
// 150,00 MZN = 1 500 000 unidades menores (e não 15 000). Um engano aqui é um
// engano de cem vezes e silencioso — a API aceita o número, o cliente é
// cobrado, e ninguém percebe até alguém reclamar. Por isso não há forma de
// construir um Money a partir de um número com casas decimais: a unidade tem de
// ser dita, não adivinhada. Use MoneyFromString("150.00") ou
// MoneyFromMinorUnits(1500000).
//
// O valor zero (Money{}) não é válido para enviar — construa sempre por um dos
// construtores.
type Money struct {
	minorUnits int64
	currency   string
}

var moneyRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// MoneyFromMinorUnits cria um Money a partir de unidades menores — o que a API
// devolve e aceita. currency vazia assume "MZN".
func MoneyFromMinorUnits(minorUnits int64, currency string) (Money, error) {
	cur, err := normalizeCurrency(currency)
	if err != nil {
		return Money{}, err
	}
	return Money{minorUnits: minorUnits, currency: cur}, nil
}

// MoneyFromString cria um Money a partir do valor tal como um humano o escreve
// ("150", "150.5", "150.00", "1234.5678"). Recebe texto e não float de
// propósito: 19.99 em binário não é 19,99, e multiplicar por 10000 inventaria
// um cêntimo. currency vazia assume "MZN".
func MoneyFromString(amount, currency string) (Money, error) {
	cur, err := normalizeCurrency(currency)
	if err != nil {
		return Money{}, err
	}
	s := strings.TrimSpace(amount)
	if !moneyRe.MatchString(s) {
		return Money{}, fmt.Errorf("wazapay: valor monetário inválido: %q (use um decimal como \"150.00\")", amount)
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	intPart, fracPart := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
	}
	if len(fracPart) > MoneyScale {
		return Money{}, fmt.Errorf("wazapay: o valor %q tem mais de %d casas decimais; arredondar aqui seria inventar dinheiro", amount, MoneyScale)
	}
	// Só texto, do princípio ao fim: nenhum dígito passa por vírgula flutuante.
	digits := intPart + fracPart + strings.Repeat("0", MoneyScale-len(fracPart))
	minor, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return Money{}, fmt.Errorf("wazapay: valor monetário fora do intervalo de um int64: %q", amount)
	}
	if neg {
		minor = -minor
	}
	return Money{minorUnits: minor, currency: cur}, nil
}

// MustMoneyFromString é como MoneyFromString mas entra em pânico se o valor for
// inválido. Útil para literais e exemplos ("150.00" nunca falha).
func MustMoneyFromString(amount, currency string) Money {
	m, err := MoneyFromString(amount, currency)
	if err != nil {
		panic(err)
	}
	return m
}

// MinorUnits devolve o valor em unidades menores.
func (m Money) MinorUnits() int64 { return m.minorUnits }

// Currency devolve o código ISO de 3 letras.
func (m Money) Currency() string { return m.currency }

// DecimalString devolve o valor como um humano o lê ("150.0000"). Para ecrãs e
// recibos, nunca para cálculos.
func (m Money) DecimalString() string {
	neg := m.minorUnits < 0
	abs := m.minorUnits
	if neg {
		abs = -abs
	}
	s := strconv.FormatInt(abs, 10)
	for len(s) < MoneyScale+1 {
		s = "0" + s
	}
	intPart := s[:len(s)-MoneyScale]
	frac := s[len(s)-MoneyScale:]
	sign := ""
	if neg {
		sign = "-"
	}
	return sign + intPart + "." + frac
}

// String devolve "150.0000 MZN".
func (m Money) String() string {
	return m.DecimalString() + " " + m.currency
}

// Equals compara valor E moeda.
func (m Money) Equals(o Money) bool {
	return m.minorUnits == o.minorUnits && m.currency == o.currency
}

// Add soma. Recusa moedas diferentes em vez de as misturar.
func (m Money) Add(o Money) (Money, error) {
	if m.currency != o.currency {
		return Money{}, fmt.Errorf("wazapay: não se somam %s com %s: converta primeiro, à taxa que decidir", m.currency, o.currency)
	}
	return Money{minorUnits: m.minorUnits + o.minorUnits, currency: m.currency}, nil
}

// Sub subtrai. Recusa moedas diferentes.
func (m Money) Sub(o Money) (Money, error) {
	if m.currency != o.currency {
		return Money{}, fmt.Errorf("wazapay: não se subtraem %s de %s: converta primeiro", o.currency, m.currency)
	}
	return Money{minorUnits: m.minorUnits - o.minorUnits, currency: m.currency}, nil
}

// MarshalJSON produz a forma que a API espera: {amountMinorUnits, currency}.
func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		AmountMinorUnits int64  `json:"amountMinorUnits"`
		Currency         string `json:"currency"`
	}{m.minorUnits, m.currency})
}

// UnmarshalJSON lê {amountMinorUnits, currency}. A API declara int64; quando um
// valor não cabe num número, um servidor bem comportado manda-o como string —
// e aqui aceita-se sem o estragar.
func (m *Money) UnmarshalJSON(b []byte) error {
	var w struct {
		AmountMinorUnits json.RawMessage `json:"amountMinorUnits"`
		Currency         string          `json:"currency"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	raw := strings.Trim(strings.TrimSpace(string(w.AmountMinorUnits)), `"`)
	if raw == "" || raw == "null" {
		return fmt.Errorf("wazapay: unidades menores em falta no valor monetário")
	}
	minor, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("wazapay: unidades menores ilegíveis: %q", raw)
	}
	m.minorUnits = minor
	// A moeda vem do servidor; se vier estranha, guarda-se como veio em vez de
	// recusar a resposta inteira.
	if cur, err := normalizeCurrency(w.Currency); err == nil {
		m.currency = cur
	} else {
		m.currency = strings.ToUpper(strings.TrimSpace(w.Currency))
	}
	return nil
}

func normalizeCurrency(c string) (string, error) {
	u := strings.ToUpper(strings.TrimSpace(c))
	if u == "" {
		u = "MZN"
	}
	if len(u) != 3 || !isAlpha(u) {
		return "", fmt.Errorf("wazapay: moeda inválida: %q (use o código ISO de 3 letras)", c)
	}
	return u, nil
}

func isAlpha(s string) bool {
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
