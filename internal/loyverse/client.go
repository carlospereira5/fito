package loyverse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/charmbracelet/log"
)

const defaultBaseURL = "https://api.loyverse.com/v1.0"

// Client maneja la comunicación con la API de Loyverse.
// Mantiene el estado de autenticación y configuración HTTP.
type Client struct {
	httpClient *http.Client
	baseURL    string
	token      string
	logger     *log.Logger // Logger estructurado para trazas detalladas
}

// NewClient crea una nueva instancia del cliente de Loyverse.
// Requiere un token válido y un logger configurado.
func NewClient(token string, logger *log.Logger) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    defaultBaseURL,
		token:      token,
		logger:     logger.WithPrefix("Loyverse 🛍️"), // Prefijo específico para este cliente
	}
}

// buildRequest construye la solicitud HTTP con headers y parámetros.
func (c *Client) buildRequest(ctx context.Context, method, path string, body io.Reader, params url.Values) (*http.Request, error) {
	fullURL := c.baseURL + path
	if len(params) > 0 {
		fullURL += "?" + params.Encode()
	}

	c.logger.Debug("Construyendo solicitud", "method", method, "url", fullURL)

	req, err := http.NewRequestWithContext(ctx, method, fullURL, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// do ejecuta la solicitud HTTP y decodifica la respuesta.
// Maneja logs detallados de éxito y error.
func (c *Client) do(req *http.Request, dest any) error {
	start := time.Now()
	
	// Si estamos en modo debug extremo, podríamos querer leer el body del request.
	// Pero eso requiere leerlo y restaurarlo. Lo omitiremos por simplicidad a menos que sea crítico.

	resp, err := c.httpClient.Do(req)
	duration := time.Since(start)

	if err != nil {
		c.logger.Error("Error de red al conectar con Loyverse", "err", err, "duration", duration)
		return err
	}
	defer resp.Body.Close()

	// Leemos el cuerpo para logging y decodificación
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.logger.Error("Error leyendo cuerpo de respuesta", "err", err)
		return err
	}

	if resp.StatusCode >= 400 {
		c.logger.Error("Error de API Loyverse", 
			"status", resp.StatusCode, 
			"body", string(bodyBytes),
			"url", req.URL.String(),
		)
		return fmt.Errorf("loyverse error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	c.logger.Debug("Respuesta exitosa", 
		"status", resp.StatusCode, 
		"duration", duration, 
		"url", req.URL.String(),
		// "body_preview", string(bodyBytes[:min(len(bodyBytes), 200)]), // Opcional: preview del body
	)

	if dest == nil {
		return nil
	}

	return json.NewDecoder(bytes.NewReader(bodyBytes)).Decode(dest)
}

func (c *Client) formatDate(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
