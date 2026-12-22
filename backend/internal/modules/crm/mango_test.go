package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

func mangoForm(raw string) url.Values {
	return url.Values{"vpbx_api_key": {"key"}, "json": {raw}, "sign": {mangoSign("key", raw, "secret")}}
}
func TestMangoSignatureAndSequence(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	svc := NewService(repo, nil, nil, nil, Config{TelephonyProvider: "mango", MangoAPIKey: "key", MangoAPISecret: "secret"}, nil)
	event := func(seq int, state string) url.Values {
		return mangoForm(fmt.Sprintf(`{"call_id":"test-leg","entry_id":"group","seq":"%d","timestamp":1700000000,"call_state":"%s","from":{"number":"79990000001"},"to":{"number":"101","extension":"101"}}`, seq, state))
	}
	bad := event(1, "Appeared")
	bad.Set("sign", "bad")
	if _, err := svc.HandleMangoWebhook(ctx, "call", bad); err == nil {
		t.Fatal("bad signature accepted")
	}
	a, err := svc.HandleMangoWebhook(ctx, "call", event(1, "Appeared"))
	if err != nil {
		t.Fatal(err)
	}
	if a.ExternalCallID != "mango:entry:group" || a.Direction != "inbound" {
		t.Fatal("wrong event mapping")
	}
	if _, err = svc.HandleMangoWebhook(ctx, "call", event(2, "Connected")); err != nil {
		t.Fatal(err)
	}
	c, err := svc.HandleMangoWebhook(ctx, "call", event(3, "Disconnected"))
	if err != nil {
		t.Fatal(err)
	}
	if c.EndedAt == nil {
		t.Fatal("call not ended")
	}
	older, err := svc.HandleMangoWebhook(ctx, "call", event(1, "Appeared"))
	if err != nil || older.EndedAt == nil {
		t.Fatal("old event resurrected call")
	}
	dup := event(4, "Appeared")
	dup.Add("json", "{}")
	if _, err = svc.HandleMangoWebhook(ctx, "call", dup); err == nil {
		t.Fatal("duplicate form accepted")
	}
}
func TestMangoTransferAndRecordingContracts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		adapter := MangoAdapter{Key: "key", Secret: "secret"}
		if _, err := adapter.verify(r.PostForm); err != nil {
			t.Error("invalid request signature")
		}
		switch r.URL.Path {
		case "/commands/transfer":
			fmt.Fprint(w, `{"result":1000}`)
		case "/queries/recording/post":
			w.Header().Set("Content-Type", "audio/mpeg")
			fmt.Fprint(w, "audio")
		default:
			t.Error("wrong API path")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	a := MangoAdapter{Key: "key", Secret: "secret", BaseURL: server.URL, Client: server.Client()}
	if err := a.Transfer(context.Background(), "leg", "101"); err != nil {
		t.Fatal(err)
	}
	typ, data, err := a.Recording(context.Background(), "record")
	if err != nil || typ != "audio/mpeg" || string(data) != "audio" {
		t.Fatal("recording contract failed", err)
	}
	if err := a.Transfer(context.Background(), "leg", "\n"); err == nil {
		t.Fatal("invalid target accepted")
	}
}
func TestMangoRejectsForeignRecordingRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://example.com/private")
		w.WriteHeader(302)
	}))
	defer server.Close()
	a := MangoAdapter{Key: "key", Secret: "secret", BaseURL: server.URL, Client: server.Client()}
	if _, _, err := a.Recording(context.Background(), "r"); err == nil {
		t.Fatal("foreign redirect accepted")
	}
}

func TestMangoCallbackContractAndService(t *testing.T) {
	var captured struct {
		CommandID string            `json:"command_id"`
		From      map[string]string `json:"from"`
		ToNumber  string            `json:"to_number"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/commands/callback" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
			return
		}
		adapter := MangoAdapter{Key: "key", Secret: "secret"}
		raw, err := adapter.verify(r.PostForm)
		if err != nil {
			t.Errorf("invalid signature: %v", err)
			w.WriteHeader(401)
			return
		}
		if err := json.Unmarshal(raw, &captured); err != nil {
			t.Error(err)
			return
		}
		if captured.ToNumber == "70000000000" {
			fmt.Fprint(w, `{"result":3103}`)
			return
		}
		fmt.Fprint(w, `{"result":1000}`)
	}))
	defer server.Close()

	repo := newMemRepo()
	uid := int64(42)
	if err := repo.SaveSipAccount(context.Background(), &SipAccount{
		Name:      "MANGO 12",
		AbonentID: "12",
		UserID:    &uid,
		Active:    true,
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(repo, nil, nil, nil, Config{
		TelephonyProvider: "mango",
		MangoBaseURL:      server.URL,
		MangoAPIKey:       "key",
		MangoAPISecret:    "secret",
	}, nil)
	svc.httpClient = server.Client()

	auth := &platform.AuthContext{UserID: uid}
	cfg, err := svc.GetSoftPhoneConfig(context.Background(), auth)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || !cfg.CallbackEnabled || cfg.AbonentID != "12" {
		t.Fatalf("unexpected softphone config: %+v", cfg)
	}

	cmdID, err := svc.InitiateCallback(context.Background(), auth, "+7 (920) 705-07-07")
	if err != nil {
		t.Fatalf("InitiateCallback failed: %v", err)
	}
	if cmdID == "" || captured.CommandID != cmdID || captured.From["extension"] != "12" || captured.ToNumber != "79207050707" {
		t.Fatalf("unexpected callback payload: cmd=%q captured=%+v", cmdID, captured)
	}

	if _, err := svc.InitiateCallback(context.Background(), auth, "89207050707"); err != nil {
		t.Fatalf("8-prefix callback failed: %v", err)
	}
	if captured.ToNumber != "79207050707" {
		t.Fatalf("8-prefix not normalized: %q", captured.ToNumber)
	}

	if _, err := svc.InitiateCallback(context.Background(), auth, "70000000000"); err == nil {
		t.Fatal("expected error for MANGO non-1000 result")
	}
	if _, err := svc.InitiateCallback(context.Background(), auth, "abc"); err == nil {
		t.Fatal("expected validation error for invalid target")
	}
	if _, err := svc.InitiateCallback(context.Background(), &platform.AuthContext{UserID: 999}, "+79207050707"); err == nil {
		t.Fatal("expected error for user without sip account")
	}
}

func TestMangoLegSequenceAndReplay(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(repo, nil, nil, nil, Config{TelephonyProvider: "mango", MangoAPIKey: "key", MangoAPISecret: "secret"}, nil)
	send := func(leg string, seq int, state string) *CallRecord {
		data := fmt.Sprintf(`{"call_id":"%s","entry_id":"one","seq":%d,"timestamp":1700000000,"call_state":"%s","from":{"number":"79990000001"},"to":{"number":"101","extension":"101"}}`, leg, seq, state)
		rec, err := svc.HandleMangoWebhook(context.Background(), "call", mangoForm(data))
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	a := send("a", 8, "Appeared")
	send("b", 1, "Connected")
	b := send("a", 9, "Disconnected")
	key, err := mangoLegID(b)
	if err != nil || key != "b" || b.ID != a.ID || b.EndedAt != nil || b.AnswerTime == nil {
		t.Fatalf("active leg=%s record=%+v", key, b)
	}
	send("b", 2, "Disconnected")
	dup := send("a", 8, "Appeared")
	if dup.EndedAt == nil || dup.Status == "missed" || len(repo.calls) != 1 {
		t.Fatal("replayed leg corrupted completed call")
	}
}
