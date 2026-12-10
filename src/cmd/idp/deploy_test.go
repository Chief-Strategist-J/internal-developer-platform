package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDeployAddsOnlyNewServicesToCatalog(t *testing.T) {
	var added []catalogService
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"data":[{"id":"old-app","name":"old-app"}]}`))
			return
		}
		var entry catalogService
		if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
			t.Error(err)
		}
		added = append(added, entry)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	t.Setenv("IDP_API_URL", server.URL)

	for _, name := range []string{"old-app", "new-app"} {
		if err := registerInCatalog(context.Background(), "token", deployRequest{TenantID: "t1", ServiceName: name, Environment: "prod"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(added) != 1 || added[0].Name != "new-app" || added[0].Lifecycle != "production" || added[0].Owner == "" {
		t.Errorf("added = %+v, want only new-app in production with an owner", added)
	}
}

func TestDeployPortComesFromDockerfile(t *testing.T) {
	dir := t.TempDir()
	dockerfile := "FROM alpine AS build\nEXPOSE 9000\nFROM alpine\nexpose 3000/tcp\n"
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args []string
		want int
	}{
		{[]string{dir}, 3000},
		{[]string{dir, "--port", "5000"}, 5000},
		{[]string{t.TempDir()}, defaultDeployPort},
	}
	for _, c := range cases {
		_, req, err := parseDeployArgs(c.args)
		if err != nil {
			t.Fatal(err)
		}
		if req.Port != c.want {
			t.Errorf("%v: port = %d, want %d", c.args, req.Port, c.want)
		}
	}
}
