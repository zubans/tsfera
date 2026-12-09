package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

// Шлюз консольных агентов (CLI AI Gateway, проект agy) отдаёт OpenAI-совместимый API, но отклоняет
// tools, temperature, max_tokens и роль tool. Поэтому запрос — только model, messages и stream,
// инструменты — тем же текстовым протоколом, что и у консольных агентов.

func gatewayBaseURL(p *Provider) string {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		base = "http://host.docker.internal:7070"
	}
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base
}

func (g *Gateway) gatewayRequest(ctx context.Context, p *Provider, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, gatewayBaseURL(p)+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key := strings.TrimSpace(p.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	// Ответ агента может идти минутами: ограничивает контекст с таймаутом провайдера, а не клиент.
	resp, err := g.longClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: шлюз недоступен (%s): %w", p.Name, gatewayBaseURL(p), err)
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := strings.TrimSpace(redact(string(b), p.APIKey))
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = apiErr.Error.Message
		}
		return nil, fmt.Errorf("%s: шлюз ответил HTTP %d: %s", p.Name, resp.StatusCode, truncate(msg, 500))
	}
	return resp, nil
}

// callGatewayChat выполняет ход через шлюз; при onDelta без инструментов — потоково.
func (g *Gateway) callGatewayChat(ctx context.Context, p *Provider, m *Model, req CompletionRequest, onDelta func(string) error) (*CompletionResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout(p))
	defer cancel()
	withTools := len(req.Tools) > 0
	system, dialog := splitSystem(req.Messages, req.Tools)
	stream := onDelta != nil && !withTools
	payload := map[string]any{
		"model":    m.ModelID,
		"messages": gatewayMessages(system, dialog),
		"stream":   stream,
	}
	resp, err := g.gatewayRequest(ctx, p, http.MethodPost, "/chat/completions", payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if !stream {
		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&parsed); err != nil {
			return nil, fmt.Errorf("%s: некорректный ответ шлюза: %w", p.Name, err)
		}
		if len(parsed.Choices) == 0 {
			return nil, fmt.Errorf("%s: шлюз вернул пустой ответ", p.Name)
		}
		out, err := finishTextTools(parsed.Choices[0].Message.Content, withTools)
		if err != nil {
			return nil, err
		}
		out.PromptTokens = parsed.Usage.PromptTokens
		out.CompletionTokens = parsed.Usage.CompletionTokens
		return out, nil
	}

	var full strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Error != nil {
			return nil, fmt.Errorf("%s: %s", p.Name, truncate(chunk.Error.Message, 500))
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			d := chunk.Choices[0].Delta.Content
			full.WriteString(d)
			if err := onDelta(d); err != nil {
				return nil, err
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return &CompletionResponse{Content: strings.TrimSpace(full.String())}, nil
}

// ImportedModel — модель провайдера, полученная при импорте из агента или шлюза.
type ImportedModel struct {
	ID            string
	Name          string
	Capability    ModelCapability
	ContextWindow int
}

// listGatewayModelDescriptors возвращает модели, разрешённые ключу шлюза, с определённой возможностью.
func (g *Gateway) listGatewayModelDescriptors(ctx context.Context, p *Provider) ([]ImportedModel, error) {
	resp, err := g.gatewayRequest(ctx, p, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var parsed struct {
		Data []struct {
			ID            string   `json:"id"`
			Name          string   `json:"name"`
			Type          string   `json:"type"`
			Capability    string   `json:"capability"`
			Mode          string   `json:"mode"`
			Capabilities  []string `json:"capabilities"`
			Context       int      `json:"context"`
			ContextWindow int      `json:"context_window"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%s: некорректный список моделей шлюза: %w", p.Name, err)
	}
	var out []ImportedModel
	for _, d := range parsed.Data {
		if d.ID == "" {
			continue
		}
		ctxWin := d.Context
		if ctxWin <= 0 {
			ctxWin = d.ContextWindow
		}
		out = append(out, ImportedModel{
			ID:            d.ID,
			Name:          strings.TrimSpace(d.Name),
			Capability:    detectGatewayModelCapability(d.ID, d.Name, d.Type, d.Capability, d.Mode, d.Capabilities),
			ContextWindow: ctxWin,
		})
	}
	if len(out) == 0 {
		return nil, platform.NewValidation(p.Name+": шлюз не вернул ни одной модели — проверьте ключ и список разрешённых моделей", nil)
	}
	return out, nil
}

// detectGatewayModelCapability определяет назначение модели шлюза по метаданным /v1/models,
// а при их отсутствии — по характерным признакам embedding-моделей в имени.
func detectGatewayModelCapability(id, name, modelType, capability, mode string, capabilities []string) ModelCapability {
	for _, raw := range []string{modelType, capability, mode} {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "embedding" || v == "embeddings" {
			return CapEmbedding
		}
	}
	if len(capabilities) > 0 {
		for _, c := range capabilities {
			v := strings.ToLower(strings.TrimSpace(c))
			if v == "embedding" || v == "embeddings" {
				return CapEmbedding
			}
		}
		return CapChat
	}
	if looksLikeEmbeddingModel(id, name) {
		return CapEmbedding
	}
	return CapChat
}

// looksLikeEmbeddingModel распознаёт embedding-модели по имени, если шлюз отдаёт только OpenAI-минимум {id}.
func looksLikeEmbeddingModel(id, name string) bool {
	combined := strings.ToLower(strings.TrimSpace(id) + " " + strings.TrimSpace(name))
	if strings.Contains(combined, "rerank") {
		return false
	}
	if strings.Contains(combined, "embed") {
		return true
	}
	tokens := strings.FieldsFunc(combined, func(r rune) bool {
		return r == '/' || r == ':' || r == ' ' || r == '_' || r == '-'
	})
	for _, tok := range tokens {
		switch tok {
		case "bge", "e5", "gte", "minilm":
			return true
		}
	}
	return false
}

// ListProviderModelDescriptors — модели провайдера для импорта с определёнными возможностями.
func (g *Gateway) ListProviderModelDescriptors(ctx context.Context, p *Provider) ([]ImportedModel, error) {
	switch {
	case p.Kind.IsCLI():
		names, err := g.listCLIModels(ctx, p)
		if err != nil {
			return nil, err
		}
		out := make([]ImportedModel, 0, len(names))
		for _, n := range names {
			out = append(out, ImportedModel{ID: n, Capability: CapChat})
		}
		return out, nil
	case p.Kind == ProviderCLIGateway:
		return g.listGatewayModelDescriptors(ctx, p)
	}
	return nil, platform.NewValidation("Загрузка списка моделей поддерживается для консольных агентов и шлюза", nil)
}

// ListProviderModels — идентификаторы моделей провайдера для импорта: консольный агент или шлюз.
func (g *Gateway) ListProviderModels(ctx context.Context, p *Provider) ([]string, error) {
	items, err := g.ListProviderModelDescriptors(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.ID)
	}
	return out, nil
}

// embedGateway запрашивает вектор эмбеддинга через OpenAI-совместимый /v1/embeddings шлюза.
func (g *Gateway) embedGateway(ctx context.Context, p *Provider, m *Model, text string) ([]float64, error) {
	timeout := providerTimeout(p)
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	payload := map[string]any{
		"model": m.ModelID,
		"input": text,
	}
	resp, err := g.gatewayRequest(ctx, p, http.MethodPost, "/embeddings", payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%s: некорректный ответ эмбеддингов шлюза: %w", p.Name, err)
	}
	if len(parsed.Data) == 0 {
		return nil, nil
	}
	return parsed.Data[0].Embedding, nil
}

// resolveVisionModel подбирает активную модель шлюза agy (cli_gateway) для анализа схем и изображений.
func (g *Gateway) resolveVisionModel(ctx context.Context, auth *platform.AuthContext) (*Model, *Provider, error) {
	var m *Model
	if id, err := g.repo.GetTaskModelID(ctx, TaskVision); err != nil {
		return nil, nil, err
	} else if id != nil {
		cand, err := g.repo.GetModel(ctx, *id)
		if err != nil {
			return nil, nil, err
		}
		if cand != nil && cand.Active && cand.Capability == CapChat {
			m = cand
		}
	}

	if m == nil {
		models, err := g.repo.ListModels(ctx, nil)
		if err != nil {
			return nil, nil, err
		}
		for i := range models {
			cand := &models[i]
			if !cand.Active || cand.Capability != CapChat || cand.ProviderKind != ProviderCLIGateway {
				continue
			}
			if m == nil || (cand.IsDefault && !m.IsDefault) {
				cp := *cand
				m = &cp
			}
		}
	}
	if m == nil {
		return nil, nil, platform.NewNotConfigured("Не настроена модель шлюза agy (cli_gateway) для анализа схем и изображений")
	}

	if g.access != nil && auth != nil {
		allowed, err := g.access.CanAccessModel(ctx, auth, m.ID, m.OpenToAll)
		if err != nil {
			return nil, nil, err
		}
		if !allowed {
			return nil, nil, platform.NewForbidden("Нет доступа к модели анализа схем")
		}
	}

	p, err := g.repo.GetProvider(ctx, m.ProviderID)
	if err != nil {
		return nil, nil, err
	}
	if p == nil || !p.Active {
		return nil, nil, platform.NewNotConfigured("Провайдер модели анализа схем неактивен или удалён")
	}
	if p.Kind != ProviderCLIGateway {
		return nil, nil, platform.NewValidation("Анализ схем и изображений поддерживается только через шлюз консольных агентов (cli_gateway)", nil)
	}
	return m, p, nil
}

// AnalyzeImage отправляет одно или несколько изображений с промптом в Vision-модель через шлюз agy (cli_gateway).
func (g *Gateway) AnalyzeImage(
	ctx context.Context,
	auth *platform.AuthContext,
	systemPrompt string,
	userPrompt string,
	images []ImageInput,
	operation string,
) (string, error) {
	if len(images) == 0 {
		return "", platform.NewValidation("Не переданы изображения для анализа", nil)
	}
	started := time.Now()
	m, p, err := g.resolveVisionModel(ctx, auth)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(operation) == "" {
		operation = "vision"
	}

	userParts := make([]map[string]any, 0, len(images)+1)
	if strings.TrimSpace(userPrompt) != "" {
		userParts = append(userParts, map[string]any{
			"type": "text",
			"text": userPrompt,
		})
	}
	for _, img := range images {
		if len(img.Data) == 0 {
			continue
		}
		mime := strings.TrimSpace(img.MimeType)
		if mime == "" {
			mime = "image/png"
		}
		dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(img.Data)
		userParts = append(userParts, map[string]any{
			"type": "image_url",
			"image_url": map[string]any{
				"url": dataURL,
			},
		})
	}

	msgs := make([]map[string]any, 0, 2)
	if strings.TrimSpace(systemPrompt) != "" {
		msgs = append(msgs, map[string]any{
			"role":    "system",
			"content": systemPrompt,
		})
	}
	msgs = append(msgs, map[string]any{
		"role":    "user",
		"content": userParts,
	})

	callCtx, cancel := context.WithTimeout(ctx, providerTimeout(p))
	defer cancel()

	payload := map[string]any{
		"model":    m.ModelID,
		"messages": msgs,
		"stream":   false,
	}
	httpResp, err := g.gatewayRequest(callCtx, p, http.MethodPost, "/chat/completions", payload)
	if err != nil {
		g.recordUsage(ctx, auth, m, operation, started, nil, err)
		return "", err
	}
	defer httpResp.Body.Close()

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(httpResp.Body, 16<<20)).Decode(&parsed); err != nil {
		callErr := fmt.Errorf("%s: некорректный ответ шлюза при анализе изображения: %w", p.Name, err)
		g.recordUsage(ctx, auth, m, operation, started, nil, callErr)
		return "", callErr
	}
	if len(parsed.Choices) == 0 {
		callErr := fmt.Errorf("%s: шлюз вернул пустой ответ при анализе изображения", p.Name)
		g.recordUsage(ctx, auth, m, operation, started, nil, callErr)
		return "", callErr
	}
	out := &CompletionResponse{
		Content:          strings.TrimSpace(parsed.Choices[0].Message.Content),
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
	}
	g.recordUsage(ctx, auth, m, operation, started, out, nil)
	return out.Content, nil
}
