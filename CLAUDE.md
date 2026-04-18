# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Build
go build ./...

# Run
go run ./cmd/main.go

# Tests
go test ./...
go test ./internal/agent/llm/... -v -run TestSessionManager

# Single test
go test ./internal/... -v -run TestNombreDelTest

# Lint
golangci-lint run ./...

# Vet
go vet ./...
```

## Module name

The Go module is `fito`. Some files in `internal/agent/` still import from `aria/internal/...` — these are stale imports from a module rename in progress. The canonical import prefix is `fito/internal/...`.

## Architecture

**Fito** es un asistente de IA para gestión de negocio (inventario, ventas, deudas, tareas) conectado a Loyverse POS como fuente de datos. El flujo principal: mensajes WhatsApp → Aria agent → LLM (function calling) → módulos → respuesta.

### Capas

```
cmd/main.go
  └── db.NewDB (SQLite, WAL)
  └── sync.Service        → Loyverse API → SQLite (background tickers)
  └── agent.New(llm, db, modules)
        └── ToolRegistry  → handlers de módulos
        └── Executor      → tool calls en paralelo (errgroup)
        └── SessionManager → sesiones LLM por usuario (TTL 30min)
```

### Agent (internal/agent/)

`Aria` es el orquestador central. **No contiene lógica de negocio** — delega en módulos.

- `aria.go` — struct, constructor `New()`, functional options
- `aria_chat.go` — `Chat()`, loop de function calling (max 5 iter), `buildPrompt()`
- `aria_provision.go` — lifecycle de módulos: `Schema()` → `Init()` → registro de tools
- `executor.go` — ejecución paralela con panic recovery
- `registry.go` — thread-safe map de tool name → handler
- `messenger.go` — interfaz `Messenger` (desacopla del canal de entrega)
- `port.go` — contratos de módulos (ver abajo)
- `context.go` — helpers para `userID` en `context.Context`

### Sistema de módulos (port.go)

Hay dos generaciones de interfaz:

**Gen1 — `DataPort`** (existente, no romper):
```
Schema() → Init(PortDeps) → Tools() → Handle(ctx, tool, args) → PromptSection()
```

**Gen2 — segregada** (nueva):
- `Module` — base: `Name()`, `Schema()`, `Init(PortDeps)`
- `DataReader` — `Module` + `ReadTools()` + `Read()` + `PromptSection()`
- `DataWriter` — `Module` + `WriteTools()` + `Write()`

El agente acepta ambas generaciones vía type assertions en `provisionModules()`.

**`PortDeps`** — recursos inyectados a cada módulo en Init: `DB PortDB`, `Logger`, `LLM`, `Loyverse LoyverseAPI`, `Messenger`.

**`PortDB`** — interfaz sobre `*sql.DB` (`QueryContext`, `QueryRowContext`, `ExecContext`). Los módulos usan solo PortDB, nunca `*sql.DB` directamente.

### LLM (internal/agent/llm/)

- `LLM` — interfaz: `NewSession`, `Transcribe`, `AnalyzeImage`
- `Session` — interfaz: `Send`, `SendToolResults`, `Stream`, `StreamToolResults`, `InjectAssistantMessage`
- `SessionManager` — sesiones per-user con TTL, thread-safe
- `retrySession` — decorator con retry exponencial para 429/5xx
- Implementaciones: `openai.go` (OpenAI-compatible: Groq, OpenRouter), `google_synthesizer.go` (Gemini TTS)

### Sync (internal/sync/)

`Service` lanza 4 tickers independientes contra Loyverse API → SQLite:
- categories: 30min (full sync — la API no filtra por fecha)
- items + stock: 5min (full sync — la API no filtra por fecha)
- receipts: 30s (ventana 30 días — límite de la API de Loyverse)
- shifts: 5min (ventana 30 días — límite de la API de Loyverse)

El sync es **idempotente**: todas las operaciones usan `INSERT OR REPLACE` / `ON CONFLICT DO UPDATE`. Re-descargar datos ya vistos es seguro y correcto.

### DB (internal/db/)

- `SQLite` — struct con `*sql.DB` y Logger. Pragmas: WAL, foreign_keys=1, busy_timeout=5000, MaxOpenConns=1.
- `migrate.go` — `MigrateContext()` ejecuta todas las sentencias DDL en orden.
- `sync.go` — métodos Upsert para cada entidad Loyverse.
- `loyverse_repository.go` — queries de lectura del catálogo para el agente.

### Loyverse (internal/loyverse/)

Cliente HTTP puro contra `https://api.loyverse.com/v1.0`. Paginación con cursor. Todos los endpoints retornan slices + cursor.

## Decisiones de diseño

### Dinero y precisión numérica

**Regla absoluta**: la DB almacena TODOS los montos monetarios como `INTEGER` (centavos × 100). `FLOAT` está prohibido para dinero.

**En la capa de aplicación**: todo el código trabaja con `github.com/shopspring/decimal` (`decimal.Decimal`). La conversión a entero ocurre SOLO en el momento de escribir a la DB, y la conversión inversa ocurre SOLO al leer de la DB.

```go
// Correcto: decimal en toda la lógica de aplicación
cost := item.Cost                          // decimal.Decimal
costInt := toCents(cost)                   // int64 — solo al insertar en DB

// Correcto: fromCents al leer
cost := fromCents(row.CostInt)             // decimal.Decimal

// PROHIBIDO: float64 para dinero
var cost float64
costInt := int64(cost * 100)               // pérdida de precisión, no hacer jamás
```

Los helpers `toCents(d decimal.Decimal) int64` y `fromCents(i int64) decimal.Decimal` viven en `internal/db/sync.go`.

**Stock**: los niveles de inventario usan `REAL` en SQLite (pueden ser fraccionarios, ej: 0.5 kg). En la aplicación se representan como `decimal.Decimal` igualmente.

### Logging

Logger: `github.com/charmbracelet/log` (structured, leveled). Nunca `fmt.Sprintf` en el mensaje — los datos dinámicos van como key-value pairs.

**Cuándo usar cada nivel:**

| Nivel | Cuándo | Ejemplo |
|-------|--------|---------|
| `Debug` | Solo para desarrollo — detalles internos que nunca deberían aparecer en prod | cursor de paginación, query SQL en construcción |
| `Info` | Evento de negocio notable y esperado | "Recibos sincronizados", "DB migrada", "Servicio iniciado" |
| `Warn` | Anomalía recuperable — el programa sigue funcionando pero algo merece atención | respuesta vacía de la API, item sin variantes |
| `Error` | Operación fallida que requiere atención — escribir en log Y retornar el error | falla de escritura en DB, falla de red con la API |

**Reglas de estructura:**

```go
// Correcto: mensaje estático + pares key-value
s.logger.Info("Recibos sincronizados", "cantidad", len(receipts))
s.logger.Error("Error guardando en SQLite", "operacion", "upsert_receipts", "err", err)

// Incorrecto: datos dinámicos en el mensaje
s.logger.Info(fmt.Sprintf("Sincronizados %d recibos", len(receipts)))
```

**En loops de procesamiento**: nunca loguear a nivel Info por cada registro. Un solo log al terminar el loop con el conteo total. Usar Debug si se necesita trazar registro a registro.

**Qué siempre incluir en errores**: el nombre de la operación + el ID del registro que falló + el error original (`"err", err`). Esto permite reproducir el problema sin leer el código.

### Código de terceros vs código propio

- `internal/domain/` — escrito por el autor, fuente de verdad del dominio
- `internal/db/` — escrito por el autor (repos y migración)
- `internal/application/` — escrito por el autor
- `internal/loyverse/` — portado de aria_simple (cliente HTTP, mantener tal cual)
- `internal/agent/` — portado de aria_simple (framework del agente)
- `internal/sync/` — portado de aria_simple, **en proceso de limpieza** para remover lógica de aria_simple

### Schema de la DB

El schema vive íntegramente en `internal/db/migrate.go`. Las migraciones son idempotentes (`CREATE TABLE IF NOT EXISTS`). No hay sistema de versiones de migrations — cada sentencia debe poder ejecutarse múltiples veces sin error.

**Convención de nombres en columnas**: los campos monetarios llevan sufijo `_int` (`cost_int`, `total_money_int`). Los timestamps se almacenan como `TEXT` en formato RFC3339 UTC.

## Convenciones de código

**Interfaces en el consumidor**: las interfaces se definen donde se usan, no donde se implementan (`LoyverseAPI` en `agent/port.go`, no en `loyverse/`).

**Context primero**: `ctx context.Context` siempre como primer parámetro. No se guarda en structs.

**Manejo de errores**: siempre wrappear con `fmt.Errorf("operacion: %w", err)` para tener contexto. No loguear Y retornar el mismo error — elegir uno.

**Memoria (agent/memstore/)**: backed por SQLite actualmente. La interfaz `agent.Memory` está diseñada para ser reemplazada por Engram MCP.

## Roadmap

### Fito v1.0

**Gestión propia (escritura):**
- CRUD completo de deudas (crear, leer, actualizar, eliminar)
- CRUD completo de tareas (crear, leer, actualizar, eliminar)
- CRUD completo de usuarios (crear, leer, actualizar, eliminar)
- Registro de pagos de deudas

**Loyverse (solo lectura — todas las queries contra el mirror SQLite):**
- Listar pagos individuales dentro de un shift
- Ver resumen de un shift específico
- Ver resumen de shifts en un rango de fechas o en un día particular
- Ver resumen de ventas en un día particular o en un rango de fechas
- Consultar unidades vendidas de un producto en un día o en un rango de fechas

**Filtros requeridos en consultas de ventas y artículos:**
- Todas las queries de resumen de ventas y de artículos vendidos DEBEN soportar filtro por categoría
