package accounting

import (
	"fmt"
	"time"
)

// santiagoLoc es la zona horaria del negocio. Los receipts de Loyverse se almacenan
// en UTC, pero los límites de fecha que manda el LLM son en hora local Santiago.
// Sin la conversión, ventas nocturnas (>21:00 Santiago = >00:00 UTC del día siguiente)
// quedan fuera del rango y los totales no coinciden con Loyverse web.
var santiagoLoc *time.Location

func init() {
	var err error
	santiagoLoc, err = time.LoadLocation("America/Santiago")
	if err != nil {
		santiagoLoc = time.FixedZone("CLT", -4*60*60)
	}
}

// toUTCBounds convierte dos fechas YYYY-MM-DD (en zona Santiago) a strings RFC3339 UTC
// listos para un BETWEEN en SQLite. until se extiende hasta el último segundo del día.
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

func centsToString(cents int64) string {
	return fmt.Sprintf("%d", cents/100)
}
