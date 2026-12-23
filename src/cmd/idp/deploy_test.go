package main

import (
	"os"
	"path/filepath"
	"testing"
)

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
