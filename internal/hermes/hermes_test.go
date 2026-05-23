package hermes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowedCommandCall(t *testing.T) {
	client := &FakeClient{CommandResponse: "Feed recorded."}
	handler := testMux(client)
	req := hermesRequest(http.MethodPost, "/commands", map[string]string{"command": "FEED baby bottle 2oz"})
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, http.StatusOK, rec.Body.String())
	}
	if client.LastSender != "caregiver@example.com" {
		t.Fatalf("sender = %q, want caregiver@example.com", client.LastSender)
	}
	if client.LastCommand != "FEED baby bottle 2oz" {
		t.Fatalf("command = %q", client.LastCommand)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if body["response"] != "Feed recorded." {
		t.Fatalf("response = %q", body["response"])
	}
}

func TestRejectsMissingHermesSecret(t *testing.T) {
	handler := testMux(&FakeClient{})
	req := hermesRequest(http.MethodPost, "/commands", map[string]string{"command": "HELP"})
	req.Header.Del(hermesSecretHeader)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestRejectsUnknownIMessageSender(t *testing.T) {
	handler := testMux(&FakeClient{})
	req := hermesRequest(http.MethodPost, "/commands", map[string]string{"command": "HELP"})
	req.Header.Set(senderHeader, "unknown@example.com")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestUploadLinkGeneration(t *testing.T) {
	client := &FakeClient{UploadLink: UploadLink{URL: "https://bimp.example/upload?token=test-token", Token: "test-token"}}
	handler := testMux(client)
	req := hermesRequest(http.MethodPost, "/upload-links", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if client.LastSender != "caregiver@example.com" {
		t.Fatalf("sender = %q, want caregiver@example.com", client.LastSender)
	}
	var body UploadLink
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if body.URL != "https://bimp.example/upload?token=test-token" {
		t.Fatalf("url = %q", body.URL)
	}
	if body.Token != "test-token" {
		t.Fatalf("token = %q", body.Token)
	}
}

func testMux(client Client) http.Handler {
	return NewMux(client, "shared-secret", []string{"caregiver@example.com"})
}

func hermesRequest(method string, target string, payload any) *http.Request {
	body := bytes.NewReader(nil)
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			panic(err)
		}
		body = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, target, body)
	req.Header.Set(hermesSecretHeader, "shared-secret")
	req.Header.Set(senderHeader, " Caregiver@Example.com ")
	return req
}

type FakeClient struct {
	Messages        []Message
	UploadLink      UploadLink
	CommandResponse string
	HelpResponse    string
	LastSender      string
	LastCommand     string
}

func (f *FakeClient) SendMessage(ctx context.Context, message Message) error {
	f.Messages = append(f.Messages, message)
	return nil
}

func (f *FakeClient) CreateUploadLink(ctx context.Context, sender string) (UploadLink, error) {
	f.LastSender = sender
	return f.UploadLink, nil
}

func (f *FakeClient) SubmitCommand(ctx context.Context, sender string, command string) (string, error) {
	f.LastSender = sender
	f.LastCommand = command
	return f.CommandResponse, nil
}

func (f *FakeClient) GetHelp(ctx context.Context, sender string) (string, error) {
	f.LastSender = sender
	return f.HelpResponse, nil
}
