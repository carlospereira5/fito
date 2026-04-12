// Package whatsapp — handler.go maneja los eventos entrantes de whatsmeow.
package whatsapp

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// handleEvent es el callback registrado en whatsmeow.
func (b *Bot) handleEvent(evt interface{}) {
	msg, ok := evt.(*events.Message)
	if !ok {
		return
	}

	b.logger.Debug("Mensaje entrante", "sender", msg.Info.Sender, "chat", msg.Info.Chat)

	// Ignorar mensajes del pasado (offline queue al reconectar).
	if time.Since(msg.Info.Timestamp) > 30*time.Second {
		return
	}

	// Filtrado por modo (DM vs Grupo).
	if b.groupJID.IsEmpty() {
		if msg.Info.IsGroup {
			return
		}
	} else {
		if msg.Info.IsGroup && msg.Info.Chat != b.groupJID {
			return
		}
	}

	if msg.Info.IsFromMe {
		return
	}

	if !b.isAllowed(msg.Info.Sender) {
		b.logger.Warn("Usuario no autorizado", "sender", msg.Info.Sender)
		return
	}

	go b.dispatchMessage(msg)
}

// dispatchMessage procesa un mensaje en background.
func (b *Bot) dispatchMessage(msg *events.Message) {
	ctx := context.Background()

	defer func() {
		if r := recover(); r != nil {
			b.logger.Error("Panic en handler", "sender", msg.Info.Sender, "panic", r)
			b.sendReply(ctx, msg.Info.Chat, "Ocurrió un error inesperado. Intentá de nuevo.")
		}
	}()

	_ = b.client.SendChatPresence(ctx, msg.Info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	defer b.client.SendChatPresence(ctx, msg.Info.Chat, types.ChatPresencePaused, types.ChatPresenceMediaText) //nolint:errcheck

	senderID := msg.Info.Sender.String()

	var text string

	// Audio → transcripción → responder como texto.
	if audioMsg := msg.Message.GetAudioMessage(); audioMsg != nil {
		data, err := b.client.Download(ctx, audioMsg)
		if err != nil {
			b.logger.Error("Error descargando audio", "err", err)
			b.sendReply(ctx, msg.Info.Chat, "No pude descargar tu nota de voz 🎙️❌")
			return
		}
		text, err = b.agent.TranscribeAudio(ctx, data)
		if err != nil {
			b.logger.Error("Error transcribiendo audio", "err", err)
			b.sendReply(ctx, msg.Info.Chat, "No pude transcribir tu nota de voz 🎙️❌")
			return
		}
		b.logger.Debug("Audio transcrito", "text_len", len(text))
	} else {
		text = getMessageText(msg)
	}

	if text == "" {
		return
	}

	b.processMessage(ctx, msg.Info.Chat, senderID, text)
}

const welcomeMessage = `¡Hola! Soy *Aria* 👋

Soy la asistente del negocio. Puedo ayudarte con:

*💰 Deudas*
• "Registrar deuda de $50.000 a Juan"
• "Juan pagó $20.000"
• "Ver deudas pendientes"

*✅ Tareas*
• "Agregar tarea: llamar al proveedor"
• "Ver tareas pendientes"

*📦 Inventario*
• "¿Cuánto stock tiene Coca-Cola?"
• "¿Cuál es el precio de las papas?"

*📊 Ventas*
• "¿Cuánto vendimos hoy?"`

// processMessage gestiona el ciclo de una conversación de texto.
func (b *Bot) processMessage(ctx context.Context, chat types.JID, senderID string, text string) {
	b.seenMu.Lock()
	firstTime := !b.seenUsers[senderID]
	if firstTime {
		b.seenUsers[senderID] = true
	}
	b.seenMu.Unlock()

	if firstTime {
		b.sendReply(ctx, chat, welcomeMessage)
	}

	response, err := b.agent.Chat(ctx, senderID, text)
	if err != nil {
		b.logger.Error("Error en Chat", "sender", senderID, "err", err)
		b.sendReply(ctx, chat, "Error procesando tu consulta. Intentá de nuevo.")
		return
	}

	b.sendReply(ctx, chat, response)
}

func getMessageText(msg *events.Message) string {
	if c := msg.Message.GetConversation(); c != "" {
		return c
	}
	if ext := msg.Message.GetExtendedTextMessage(); ext != nil {
		return ext.GetText()
	}
	return ""
}
