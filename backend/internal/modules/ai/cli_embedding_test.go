package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestDetectGatewayModelCapability(t *testing.T) {
	cases := []struct {
		name         string
		id           string
		displayName  string
		modelType    string
		capability   string
		mode         string
		capabilities []string
		want         ModelCapability
	}{
		{
			name:         "explicit capabilities embedding",
			id:           "local/custom-vec",
			capabilities: []string{"embedding"},
			want:         CapEmbedding,
		},
		{
			name:      "explicit type embedding",
			id:        "local/vec-1",
			modelType: "embeddings",
			want:      CapEmbedding,
		},
		{
			name:       "explicit capability embedding",
			id:         "local/vec-2",
			capability: "embedding",
			want:       CapEmbedding,
		},
		{
			name: "explicit mode embedding",
			id:   "local/vec-3",
			mode: "embedding",
			want: CapEmbedding,
		},
		{
			name:         "explicit text capability overrides name heuristic",
			id:           "custom/embed-assistant",
			capabilities: []string{"text"},
			want:         CapChat,
		},
		{
			name: "qwen3-embedding by id",
			id:   "local/qwen3-embedding:4b",
			want: CapEmbedding,
		},
		{
			name: "bge-m3 by id",
			id:   "ollama/bge-m3",
			want: CapEmbedding,
		},
		{
			name: "bge-reranker is not embedding",
			id:   "BAAI/bge-reranker-v2-m3",
			want: CapChat,
		},
		{
			name: "gte-reranker is not embedding",
			id:   "Alibaba-NLP/gte-reranker-base",
			want: CapChat,
		},
		{
			name: "multilingual-e5 by id",
			id:   "intfloat/multilingual-e5-large",
			want: CapEmbedding,
		},
		{
			name: "nomic-embed-text by id",
			id:   "nomic-embed-text",
			want: CapEmbedding,
		},
		{
			name: "regular chat model",
			id:   "agy/gemini-3.8-flash-medium",
			want: CapChat,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectGatewayModelCapability(tc.id, tc.displayName, tc.modelType, tc.capability, tc.mode, tc.capabilities)
			if got != tc.want {
				t.Fatalf("detectGatewayModelCapability(%q) = %q, want %q", tc.id, got, tc.want)
			}
		})
	}
}

func TestCLIGatewayImportAndEmbed(t *testing.T) {
	var capturedEmbed struct {
		Model string `json:"model"`
		Input string `json:"input"`
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gw-embed-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			_, _ = io.WriteString(w, `{
				"object": "list",
				"data": [
					{"id": "agy/gemini-flash", "name": "Gemini Flash", "capabilities": ["text"], "context": 1000000},
					{"id": "local/qwen3-embedding:4b", "name": "Qwen3 Embedding 4B", "capabilities": ["embedding"], "context": 4096},
					{"id": "local/bge-m3"}
				]
			}`)
		case "/v1/embeddings":
			if err := json.NewDecoder(r.Body).Decode(&capturedEmbed); err != nil {
				t.Fatalf("decode embed payload: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"object":"list","data":[{"object":"embedding","index":0,"embedding":[0.25,0.5,0.75]}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	repo := newMemAIRepo()
	p := &Provider{
		Name:    "Шлюз",
		Kind:    ProviderCLIGateway,
		BaseURL: srv.URL,
		APIKey:  "gw-embed-key",
		Active:  true,
	}
	_ = repo.SaveProvider(context.Background(), p)

	// Имитируем ранее импортированную embedding-модель, ошибочно сохранённую как chat (с IsDefault и назначением на vision).
	legacy := &Model{
		ProviderID:    p.ID,
		ProviderKind:  ProviderCLIGateway,
		Name:          "Шлюз · local/bge-m3",
		ModelID:       "local/bge-m3",
		Capability:    CapChat,
		ContextWindow: 200000,
		IsDefault:     true,
		OpenToAll:     true,
		Active:        true,
	}
	_ = repo.SaveModel(context.Background(), legacy)
	_ = repo.SaveTaskAssignment(context.Background(), TaskVision, &legacy.ID)

	gw := NewGateway(repo, nil, nil)
	h := NewHandler(repo, gw, nil, nil, nil)

	r := chi.NewRouter()
	r.Post("/providers/{id}/import-models", h.importProviderModels)
	r.Put("/tasks/{task}", h.saveTaskAssignment)

	// Импорт моделей со шлюза: новые добавляются с правильной capability, старая bge-m3 обновляется до embedding.
	req := httptest.NewRequest(http.MethodPost, "/providers/"+strconv.FormatInt(p.ID, 10)+"/import-models", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var importResp struct {
		Available []string `json:"available"`
		Added     []string `json:"added"`
		Updated   []string `json:"updated"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &importResp); err != nil {
		t.Fatalf("decode import response: %v", err)
	}
	if !slices.Equal(importResp.Added, []string{"agy/gemini-flash", "local/qwen3-embedding:4b"}) {
		t.Fatalf("unexpected added: %v", importResp.Added)
	}
	if !slices.Equal(importResp.Updated, []string{"local/bge-m3"}) {
		t.Fatalf("unexpected updated: %v", importResp.Updated)
	}

	embedModels, err := repo.ListModels(context.Background(), ptrCap(CapEmbedding))
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(embedModels) != 2 {
		t.Fatalf("expected 2 embedding models, got %d: %+v", len(embedModels), embedModels)
	}

	var qwenID int64
	for _, m := range embedModels {
		if m.ModelID == "local/qwen3-embedding:4b" {
			qwenID = m.ID
			if m.Name != "Шлюз · Qwen3 Embedding 4B" || m.ContextWindow != 4096 {
				t.Fatalf("unexpected imported metadata: %+v", m)
			}
		}
		if m.ModelID == "local/bge-m3" {
			if m.IsDefault || m.ContextWindow != 8192 {
				t.Fatalf("expected updated bge-m3 to reset IsDefault and context=8192, got %+v", m)
			}
		}
	}
	if qwenID == 0 {
		t.Fatalf("qwen3-embedding model not found in %+v", embedModels)
	}

	// resolveVisionModel не должен брать модель, переведённую в embedding, а должен откатиться на чат-модель шлюза.
	visionModel, _, err := gw.resolveVisionModel(context.Background(), nil)
	if err != nil || visionModel == nil || visionModel.ModelID != "agy/gemini-flash" {
		t.Fatalf("expected vision fallback to agy/gemini-flash, got model=%+v err=%v", visionModel, err)
	}

	// Назначаем модель шлюза на задачу embedding.
	body, _ := json.Marshal(map[string]any{"model_id": qwenID})
	reqTask := httptest.NewRequest(http.MethodPut, "/tasks/embedding", bytes.NewReader(body))
	recTask := httptest.NewRecorder()
	r.ServeHTTP(recTask, reqTask)
	if recTask.Code != http.StatusOK {
		t.Fatalf("saveTaskAssignment embedding status=%d body=%s", recTask.Code, recTask.Body.String())
	}

	// Проверяем, что Gateway.Embed вызывает /v1/embeddings на шлюзе.
	vec, err := gw.Embed(context.Background(), "ошибка E01 котёл")
	if err != nil {
		t.Fatalf("Embed failed: %v", err)
	}
	if !slices.Equal(vec, []float64{0.25, 0.5, 0.75}) {
		t.Fatalf("unexpected vector: %v", vec)
	}
	if capturedEmbed.Model != "local/qwen3-embedding:4b" || capturedEmbed.Input != "ошибка E01 котёл" {
		t.Fatalf("unexpected embed payload: %+v", capturedEmbed)
	}

	// Проверяем, что STT для cli_gateway по-прежнему запрещён.
	sttModel := &Model{
		ProviderID:   p.ID,
		ProviderKind: ProviderCLIGateway,
		Name:         "Шлюз · whisper",
		ModelID:      "whisper",
		Capability:   CapSTT,
		OpenToAll:    true,
		Active:       true,
	}
	_ = repo.SaveModel(context.Background(), sttModel)
	sttBody, _ := json.Marshal(map[string]any{"model_id": sttModel.ID})
	reqSTT := httptest.NewRequest(http.MethodPut, "/tasks/stt", bytes.NewReader(sttBody))
	recSTT := httptest.NewRecorder()
	r.ServeHTTP(recSTT, reqSTT)
	if recSTT.Code != http.StatusUnprocessableEntity && recSTT.Code != http.StatusBadRequest {
		t.Fatalf("expected validation error for cli_gateway STT, got %d: %s", recSTT.Code, recSTT.Body.String())
	}
}

func ptrCap(c ModelCapability) *ModelCapability { return &c }
