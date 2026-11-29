package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCountJobs(t *testing.T) {
	jobs := []Job{
		{Status: "queued", Labels: []string{"self-hosted", "tukang"}},
		{Status: "queued", Labels: []string{"ubuntu-latest"}},
		{Status: "in_progress", Labels: []string{"tukang"}},
		{Status: "completed", Labels: []string{"tukang"}},
	}
	queued, open := CountJobs(jobs, "tukang")
	if queued != 1 || open != 3 {
		t.Fatalf("queued %d open %d, want 1 and 3", queued, open)
	}
}

func TestJITConfigAndRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/repos/acme/web/actions/runners/generate-jitconfig" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "tukang-web-1" {
			t.Errorf("name = %v", body["name"])
		}
		w.Header().Set("X-RateLimit-Limit", "5000")
		w.Header().Set("X-RateLimit-Remaining", "4321")
		w.Header().Set("X-RateLimit-Reset", "1700000000")
		_, _ = w.Write([]byte(`{"runner":{"id":42},"encoded_jit_config":"abc"}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "secret")
	jit, err := c.JITConfig(context.Background(), "acme/web", "tukang-web-1", 1, []string{"tukang"})
	if err != nil {
		t.Fatal(err)
	}
	if jit.ID != 42 || jit.Config != "abc" {
		t.Fatalf("jit = %+v", jit)
	}
	if r := c.Rate(); r.Remaining != 4321 || r.Limit != 5000 {
		t.Fatalf("rate = %+v", r)
	}

	_, err = New(srv.URL, "wrong").JITConfig(context.Background(), "acme/web", "x", 1, nil)
	var status *StatusError
	if err == nil || !asStatus(err, &status) || status.Code != 401 || status.Message != "Bad credentials" {
		t.Fatalf("err = %v", err)
	}
}

func TestDeleteRunnerIgnoresNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	defer srv.Close()
	if err := New(srv.URL, "t").DeleteRunner(context.Background(), "acme/web", 7); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func asStatus(err error, target **StatusError) bool {
	s, ok := err.(*StatusError)
	if ok {
		*target = s
	}
	return ok
}
