package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/bakito/adguardhome-sync/internal/types"
)

func TestClientDebugMetadata(t *testing.T) {
	inst := types.AdGuardInstance{
		Username:       "setup-user",
		Password:       "setup-password",
		RequestHeaders: map[string]string{"X-Custom": "header-value"},
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Custom") != "header-value" {
			t.Error("missing custom header")
		}
		if r.URL.Path == "/control/install/configure" {
			var body types.InstallConfig
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Username != inst.Username || body.Password != inst.Password {
				t.Error("missing setup credentials")
			}
			return
		}
		http.Error(w, "response-value", http.StatusBadRequest)
	}))
	defer ts.Close()

	inst.URL = ts.URL
	c, err := New(inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	cl, ok := c.(*client)
	if !ok {
		t.Fatalf("unexpected client type %T", c)
	}
	var logs bytes.Buffer
	enc := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	cl.log = zap.New(zapcore.NewCore(enc, zapcore.AddSync(&logs), zap.DebugLevel)).Sugar()

	if err := cl.Setup(); err != nil {
		t.Fatal(err)
	}
	req := cl.client.R().SetBody(map[string]string{"key": "put-value"})
	if err := cl.doPut(req, "/update"); err == nil || err.Error() != "400 Bad Request" {
		t.Errorf("PUT error = %v, want 400 Bad Request", err)
	}
	if _, err := cl.Status(); err == nil || err.Error() != "400 Bad Request" {
		t.Errorf("GET error = %v, want 400 Bad Request", err)
	}
	if !strings.Contains(logs.String(), "/install/configure") {
		t.Error("expected request metadata in debug logs")
	}
	for _, value := range []string{inst.Username, inst.Password, "header-value", "put-value", "response-value"} {
		if strings.Contains(logs.String(), value) {
			t.Errorf("unexpected %q in debug logs", value)
		}
	}
}
