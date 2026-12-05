package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/takeshy/kakeratta/internal/store"
	"github.com/takeshy/kakeratta/internal/timeline"
)

func TestRetiredReviewEndpoints(t *testing.T) {
	g := testGateway(t)
	cookie := sessionCookie(t, g, "owner")
	for _, endpoint := range []struct{ method, path string }{
		{"POST", "/api/auth/judge"}, {"GET", "/internal/judge-workspaces"},
		{"POST", "/api/check-ins/daily"}, {"POST", "/api/check-ins/monthly"},
	} {
		req := httptest.NewRequest(endpoint.method, endpoint.path, nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", endpoint.path, w.Code)
		}
	}
}

func TestRetiredDemoSkipsQueuedWorkAndAlarms(t *testing.T) {
	for _, marker := range []string{"judge-english-seed-v1", "judge-shared-mcp", alexaCredential, "review-example-reply"} {
		t.Run(marker, func(t *testing.T) {
			ws, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if marker == "review-example-reply" {
				if err := ws.Append(timeline.Entry{ID: "review-example", Root: "review-example", Kind: timeline.KindPost, Speaker: timeline.User, At: time.Now()}); err != nil {
					t.Fatal(err)
				}
				if err := ws.Append(timeline.Entry{ID: marker, Root: "review-example", Kind: timeline.KindRemark, Speaker: "routine", At: time.Now()}); err != nil {
					t.Fatal(err)
				}
			} else {
				data := []byte("registered")
				if marker == alexaCredential {
					data = []byte(`{"JudgeUID":"reviewer"}`)
				}
				if ok, err := ws.SwapSocialValue(context.Background(), marker, "", store.SocialValue{Data: data}); err != nil || !ok {
					t.Fatal("save marker", err)
				}
			}
			key := workspaceKey("reviewer")
			for _, mode := range []string{"worker", "web"} {
				g, _ := dueGateway(t, func(*http.Request) (string, error) { return key, nil }, func(o *AuthOptions) {
					o.Mode = mode
					o.OpenWorkspace = func(string, store.BlobStore) (store.Workspace, error) { return ws, nil }
					o.VerifyJob = func(*http.Request) (store.Job, error) {
						return store.Job{Workspace: key, Reaction: "demo", Dispatch: "dispatch"}, nil
					}
				})
				path := "/internal/work"
				if mode == "web" {
					path = "/internal/due"
				}
				w := httptest.NewRecorder()
				g.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
				if w.Code != http.StatusNoContent {
					t.Errorf("%s: %d", mode, w.Code)
				}
			}
			if jobs, err := ws.Reactions(context.Background()); err != nil || len(jobs) != 0 {
				t.Fatalf("unexpected demo jobs: %v, %v", jobs, err)
			}
		})
	}
}

func TestRetiredReviewCredentials(t *testing.T) {
	s, ws := app(t)
	key := strings.Repeat("a", 64)
	digest := sha256.Sum256([]byte(key))
	data, _ := json.Marshal([]mcpConnectionRecord{{ID: "judge-shared-hermes", Active: true, Digest: digest[:]}})
	if ok, err := ws.SwapSocialValue(context.Background(), mcpCredential, "", store.SocialValue{Data: data}); err != nil || !ok {
		t.Fatal("save MCP credential", err)
	}
	req := httptest.NewRequest("POST", "/api/mcp/users/"+s.mcpWorkspace(), nil)
	req.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("retired MCP credential: %d", w.Code)
	}

	uid := "reviewer"
	until := time.Now().Add(time.Hour)
	data, _ = json.Marshal(alexaCredentials{JudgeUID: uid, CodeJudgeUID: &uid,
		Code: alexaHash("code"), Refresh: alexaHash("refresh"), Redirect: "https://example.org/return", CodeUntil: until, RefreshUntil: until})
	if ok, err := ws.SwapSocialValue(context.Background(), alexaCredential, "", store.SocialValue{Data: data}); err != nil || !ok {
		t.Fatal("save Alexa credential", err)
	}
	for _, grant := range []string{"authorization_code", "refresh_token"} {
		req := httptest.NewRequest("POST", "/api/alexa/token", nil)
		req.Form = url.Values{"grant_type": {grant}, "code": {"code"}, "refresh_token": {"refresh"}, "redirect_uri": {"https://example.org/return"}}
		w := httptest.NewRecorder()
		s.exchangeAlexa(w, req)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_grant") {
			t.Errorf("retired Alexa %s: %d %s", grant, w.Code, w.Body.String())
		}
	}
}
