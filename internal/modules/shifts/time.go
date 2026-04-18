package shifts

import (
	"fmt"
	"time"
)

var santiagoLoc *time.Location

func init() {
	var err error
	santiagoLoc, err = time.LoadLocation("America/Santiago")
	if err != nil {
		santiagoLoc = time.FixedZone("CLT", -4*60*60)
	}
}

func toUTCBounds(sinceDate, untilDate string) (since, until string, err error) {
	s, err := time.ParseInLocation("2006-01-02", sinceDate, santiagoLoc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'since' inválida %q: %w", sinceDate, err)
	}
	u, err := time.ParseInLocation("2006-01-02", untilDate, santiagoLoc)
	if err != nil {
		return "", "", fmt.Errorf("fecha 'until' inválida %q: %w", untilDate, err)
	}
	u = u.Add(24*time.Hour - time.Second)
	return s.UTC().Format(time.RFC3339), u.UTC().Format(time.RFC3339), nil
}

func parseTS(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func centsToString(cents int64) string {
	return fmt.Sprintf("%d", cents/100)
}

// paymentTypeEntry es el shape del JSON almacenado en shifts.payments_json.
// MoneyAmount está en centavos (toCents aplicado al hacer upsert).
type paymentTypeEntry struct {
	PaymentTypeID string `json:"payment_type_id"`
	MoneyAmount   int64  `json:"money_amount"`
}
