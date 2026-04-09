// Package agent — aria_provision.go gestiona el lifecycle de módulos en startup.
//
// Responsabilidades:
//   - provisionModules: migraciones + init + autodiscovery (Gen1 y Gen2)
//   - buildDeps: construye PortDeps para cada módulo
//   - registerReadTools / registerWriteTools: registro de tools para Gen2
//   - Start: arranca módulos con background loops
package agent

import (
	"context"
	"errors"
)

// provisionModules ejecuta el lifecycle de cada módulo registrado.
//
// Acepta dos generaciones de módulo vía type assertions:
//   - Gen1 (DataPort): usa Tools() + Handle() + PromptSection().
//   - Gen2 (DataReader/DataWriter): registra read/write tools por separado.
//
// Un módulo puede satisfacer ambas generaciones — se usa Gen2 si disponible,
// Gen1 como fallback para compatibilidad.
func (a *Aria) provisionModules() {
	deps := a.buildDeps()

	for _, m := range a.modules {
		modLogger := a.logger.WithPrefix(m.Name())

		// 1. Migraciones — el agente es dueño de la DB.
		for _, stmt := range m.Schema() {
			if _, err := a.db.Exec(stmt); err != nil {
				modLogger.Warn("schema migration skipped", "module", m.Name(), "err", err)
			}
		}

		// 2. Init — provisionar recursos.
		depsWithLogger := deps
		depsWithLogger.Logger = modLogger
		if err := m.Init(depsWithLogger); err != nil {
			modLogger.Error("Init fallido", "err", err)
			continue
		}

		// 3. Autodiscovery de capabilities vía type assertions.
		var toolCount int

		isReader := false
		if r, ok := m.(DataReader); ok {
			a.registerReadTools(r)
			toolCount += len(r.ReadTools())
			isReader = true
		}

		isWriter := false
		if w, ok := m.(DataWriter); ok {
			a.registerWriteTools(w)
			toolCount += len(w.WriteTools())
			isWriter = true
		}

		// Gen1: DataPort (interfaz monolítica, legacy). Solo si no implementó Gen2.
		// Esto evita registrar las mismas tools dos veces en un módulo híbrido.
		if !isReader && !isWriter {
			if p, ok := m.(DataPort); ok {
				mod := p // capture para closures
				for _, tool := range p.Tools() {
					toolName := tool.Name
					a.registry.Register(tool, func(ctx context.Context, args map[string]any) (map[string]any, error) {
						return mod.Handle(ctx, toolName, args)
					})
				}
				toolCount += len(p.Tools())
			}
		}

		modLogger.Info("Módulo registrado", "tools", toolCount)
	}
}

// buildDeps construye el PortDeps base que se provisiona a cada módulo.
// Logger es sobrescrito por provisionModules con el prefijo del módulo.
// OpsLog fue eliminado de PortDeps — el interceptor _undo vive en el agente, no en los módulos.
func (a *Aria) buildDeps() PortDeps {
	return PortDeps{
		DB:        a.db,
		Logger:    a.logger,
		LLM:       a.llm,
		Loyverse:  a.loyverse,
		Messenger: a.messenger,
	}
}

// registerReadTools registra las tools de lectura de un DataReader en el registry.
func (a *Aria) registerReadTools(r DataReader) {
	for _, tool := range r.ReadTools() {
		toolName := tool.Name
		reader := r
		a.registry.Register(tool, func(ctx context.Context, args map[string]any) (map[string]any, error) {
			return reader.Read(ctx, toolName, args)
		})
	}
}

// registerWriteTools registra las tools de escritura de un DataWriter en el registry.
// Usa RegisterWrite para marcarlas como elegibles para el interceptor _undo.
func (a *Aria) registerWriteTools(w DataWriter) {
	for _, tool := range w.WriteTools() {
		toolName := tool.Name
		writer := w
		a.registry.RegisterWrite(tool, func(ctx context.Context, args map[string]any) (map[string]any, error) {
			return writer.Write(ctx, toolName, args)
		})
	}
}

// Start arranca los módulos que implementan backgroundModule.
// Llamar después de New() para activar loops de background (alertas, sync, etc.).
func (a *Aria) Start(ctx context.Context) {
	for _, m := range a.modules {
		bg, ok := m.(backgroundModule)
		if !ok {
			continue
		}
		name := m.Name()
		go func(bg backgroundModule) {
			if err := bg.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
				a.logger.Error("background module stopped", "module", name, "err", err)
			}
		}(bg)
	}
}

// WithLoyverse inyecta el cliente de Loyverse para operaciones administrativas.
func WithLoyverse(c LoyverseAPI) Option {
	return func(a *Aria) { a.loyverse = c }
}

// SetMessenger permite inyectar o reemplazar el Messenger en runtime.
// Propaga el messenger actualizado a los módulos que lo soporten.
func (a *Aria) SetMessenger(m Messenger) {
	a.messenger = m
	// Propagar a módulos que expongan SetMessenger.
	for _, mod := range a.modules {
		if ms, ok := mod.(interface{ SetMessenger(Messenger) }); ok {
			ms.SetMessenger(m)
		}
	}
}

// Nota: *sql.DB satisface PortDB directamente vía los métodos
// QueryContext, QueryRowContext y ExecContext que ya expone database/sql.
