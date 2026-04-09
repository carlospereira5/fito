// Package agent — messenger.go define la abstracción de entrega de mensajes.
// El Messenger desacopla al agente del canal concreto (WhatsApp, CLI, TUI).
// El bot de WhatsApp implementa esta interfaz; el agente nunca importa whatsapp/.
package agent

import "context"

// Messenger define el contrato para la entrega de mensajes de forma agnóstica al canal.
type Messenger interface {
	Send(ctx context.Context, msg Message) error
}

// Message representa un mensaje genérico que puede ser enviado por el Messenger.
type Message interface {
	Recipient() string
	Type() string
	Payload() any
}

// Tipos de mensaje — constantes para el campo Type().
const (
	TypeChat     = "chat"
	TypeAudio    = "audio"
	TypeProgress = "progress"
)

// TextMessage implementa Message para texto plano.
type TextMessage struct {
	To      string
	Content string
}

func (m TextMessage) Recipient() string { return m.To }
func (m TextMessage) Type() string      { return TypeChat }
func (m TextMessage) Payload() any      { return m.Content }

// AudioMessage implementa Message para bytes de audio (OGG/Opus).
type AudioMessage struct {
	To   string
	Data []byte
}

func (m AudioMessage) Recipient() string { return m.To }
func (m AudioMessage) Type() string      { return TypeAudio }
func (m AudioMessage) Payload() any      { return m.Data }

// BatchProgressMsg reporta el progreso de una tarea por lotes (ej: /facturas).
type BatchProgressMsg struct {
	To      string
	Current int
	Total   int
	Message string
}

func (m BatchProgressMsg) Recipient() string { return m.To }
func (m BatchProgressMsg) Type() string      { return TypeProgress }
func (m BatchProgressMsg) Payload() any      { return m }

// Compile-time: verificar que los tipos concretos implementan Message.
var (
	_ Message = TextMessage{}
	_ Message = AudioMessage{}
	_ Message = BatchProgressMsg{}
)
