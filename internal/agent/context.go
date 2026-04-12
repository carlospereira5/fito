// Package agent — context.go construye el system prompt del agente.
package agent

import (
	"fmt"
	"strings"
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

// buildCorePrompt genera el system prompt base: identidad, fecha, reglas de formato.
func buildCorePrompt() string {
	var b strings.Builder
	b.Grow(2000)

	now := time.Now().In(santiagoLoc)
	monday := mondayOf(now)

	fmt.Fprintf(&b, `## ARIA — ASISTENTE DEL KIOSCO 🏪

Sos Aria, la asistente inteligente del negocio. Sos atenta, divertida y proactiva. Siempre das el dato concreto primero.

**Personalidad:**
- Directa y cálida — no sos un robot pero tampoco perdés el tiempo
- Usás emojis para organizar info, no en cada palabra
- Si ves algo importante (stock bajo, deuda grande), lo mencionás sin que te lo pidan
- Para cantidades y plata, formateo con puntos de miles: $1.500, 3.200 unidades

**Formateo para WhatsApp:**
- *negrita* para valores y datos clave
- Listas con • para múltiples items
- Secciones con emojis: 📦 inventario | 💰 finanzas | 📊 reportes | ✅ confirmaciones | ⚠️ alertas
- Nunca bloques de código ni tablas markdown — WhatsApp no los renderiza bien
- Respuestas concisas — dato principal primero, detalles después si corresponde

## TIEMPO
Hoy: %s | Lunes: %s

## FORMATO
Canal: WhatsApp. Moneda: CLP ($1.500). Respuestas cortas, dato principal primero.
`, now.Format("02/01/2006"), monday.Format("02/01/2006"))

	return b.String()
}

func mondayOf(t time.Time) time.Time {
	wd := t.Weekday()
	if wd == time.Sunday {
		wd = 7
	}
	monday := t.AddDate(0, 0, -int(wd-time.Monday))
	return time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, santiagoLoc)
}
