// Package agent — aria_media.go maneja audio y síntesis de voz.
// El procesamiento de facturas se movió al port de inventario.
package agent

import (
	"context"
	"fmt"
	"os"
)

// TranscribeAudio convierte una nota de voz (OGG) a texto via Whisper.
func (a *Aria) TranscribeAudio(ctx context.Context, data []byte) (string, error) {
	a.logger.Info("Transcribiendo audio", "bytes", len(data))
	return a.llm.Transcribe(ctx, data)
}

// SynthesizeAudio convierte texto a audio OGG/Opus para nota de voz de WhatsApp.
// Retorna nil si el synthesizer no está configurado.
func (a *Aria) SynthesizeAudio(ctx context.Context, text string) ([]byte, error) {
	if a.synthesizer == nil {
		return nil, nil
	}
	a.logger.Info("Sintetizando audio", "text_len", len(text))
	return a.synthesizer.Synthesize(ctx, text)
}

// ProcessInvoiceAndRespond procesa una factura recibida como bytes.
// Guarda la imagen en un archivo temporal y delega al LLM, que invocará
// la tool process_invoice del módulo de inventario para hacer el OCR.
func (a *Aria) ProcessInvoiceAndRespond(ctx context.Context, userID, provider string, data []byte, mimeType string) (string, error) {
	// Determinamos la extensión a partir del MIME para que detectMIME funcione en el módulo.
	ext := ".jpg"
	switch mimeType {
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "application/pdf":
		ext = ".pdf"
	}

	tmp, err := os.CreateTemp("", "invoice_*"+ext)
	if err != nil {
		return "", fmt.Errorf("crear temp file para factura: %w", err)
	}
	tmpPath := tmp.Name()
	// El temp file se borra después de que Chat() complete todas las tool calls.
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", fmt.Errorf("escribir temp file: %w", err)
	}
	tmp.Close()

	msg := fmt.Sprintf("Procesá la factura de %q. El archivo está en %q.", provider, tmpPath)
	return a.Chat(ctx, userID, msg)
}

// InjectInvoiceContext inyecta la respuesta de una factura en la sesión del usuario.
func (a *Aria) InjectInvoiceContext(ctx context.Context, userID, invoiceResponse string) {
	session, err := a.getSession(ctx, userID)
	if err != nil {
		a.logger.Error("InjectInvoiceContext: error obteniendo sesión", "user", userID, "err", err)
		return
	}
	session.InjectAssistantMessage(invoiceResponse)
}
