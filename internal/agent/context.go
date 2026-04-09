// Package agent — context.go construye el system prompt del LLM.
//
// El prompt se compone de 3 capas:
//  1. Core: persona, fecha, reglas de formato (responsabilidad del agente)
//  2. Memory: perfil, memorias, aliases del usuario (responsabilidad del agente)
//  3. Port sections: cada DataPort inyecta su contexto (responsabilidad del módulo)
package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Persona int

const (
	PersonaBusiness Persona = iota
	PersonaAdmin
)

var SantiagoLoc *time.Location

func init() {
	var err error
	SantiagoLoc, err = time.LoadLocation("America/Santiago")
	if err != nil {
		SantiagoLoc = time.FixedZone("CLT", -4*60*60)
	}
}

// buildCorePrompt genera la sección base del system prompt: persona, fecha, formato.
// Esta sección es independiente de los módulos — es la identidad del agente.
func buildCorePrompt(persona Persona) string {
	var b strings.Builder
	b.Grow(2000)

	now := time.Now().In(SantiagoLoc)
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

// buildMemorySection genera la sección de memoria del usuario para el prompt.
// Incluye perfil, memorias guardadas y aliases aprendidos.
func buildMemorySection(ctx context.Context, mem MemoryReader, userID string) string {
	var b strings.Builder

	// Perfil del usuario.
	profile, err := mem.GetUserProfile(ctx, userID)
	if err == nil && profile.Name != "" {
		fmt.Fprintf(&b, "## QUIÉN TE HABLA\nNombre: %s\n", profile.Name)
		if profile.Role != "" {
			fmt.Fprintf(&b, "Rol: %s\n", profile.Role)
		}
		if profile.Notes != "" {
			fmt.Fprintf(&b, "Notas: %s\n", profile.Notes)
		}
		b.WriteString("\n")
	}

	// Memorias guardadas.
	mems, _ := mem.GetUserMemories(ctx, userID)
	if len(mems) > 0 {
		b.WriteString("## LO QUE SÉ DE ESTA PERSONA\n")
		for _, m := range mems {
			fmt.Fprintf(&b, "- %s\n", m.Content)
		}
		b.WriteString("\n")
	}

	// Aliases aprendidos.
	aliases, _ := mem.GetAliases(ctx, userID, 20)
	if len(aliases) > 0 {
		b.WriteString("## TUS ATAJOS APRENDIDOS\n")
		for _, a := range aliases {
			fmt.Fprintf(&b, "- \"%s\" → %s\n", a.Alias, a.Canonical)
		}
		b.WriteString("\n")
	}

	return b.String()
}

func mondayOf(t time.Time) time.Time {
	wd := t.Weekday()
	if wd == time.Sunday {
		wd = 7
	}
	monday := t.AddDate(0, 0, -int(wd-time.Monday))
	return time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, SantiagoLoc)
}
