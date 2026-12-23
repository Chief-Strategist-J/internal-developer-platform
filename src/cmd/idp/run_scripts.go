/*
ALGORITHM & ARCHITECTURE BLUEPRINT: `idp run` (every repository script behind the CLI)

 1. Role:
    - Lists the scripts under scripts/ and runs one by name from the repository root.
 2. Invariants:
    - Commands are discovered from disk, so a new script needs no registration.
    - Only a discovered name runs; lib/ holds sourced helpers and is never offered.
    - Zero inline comments below this header.
*/
package main

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"internal-developer-platform/src/infra/config"
)

var scriptInterpreters = map[string]string{".sh": "bash", ".py": "python3"}

func discoverScripts(root string) (map[string]string, error) {
	found := map[string]string{}
	dir := filepath.Join(root, "scripts")
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == "lib" {
			return filepath.SkipDir
		}
		ext := filepath.Ext(path)
		if entry.IsDir() || scriptInterpreters[ext] == "" || entry.Name() == "lib.sh" {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		found[strings.TrimSuffix(filepath.ToSlash(rel), ext)] = path
		return err
	})
	return found, err
}

func runScript(ctx context.Context, args []string) error {
	root, err := resolveRepoRoot(config.LoadCLISettings().RepoRoot)
	if err != nil {
		return err
	}
	scripts, err := discoverScripts(root)
	if err != nil {
		return err
	}
	names := slices.Sorted(maps.Keys(scripts))
	if len(args) == 0 {
		fmt.Printf("Usage: idp run <script> [args]\n\n  %s\n", strings.Join(names, "\n  "))
		return nil
	}
	path, ok := scripts[args[0]]
	if !ok {
		return fmt.Errorf("unknown script %q; run `idp run` to list them", args[0])
	}
	cmd := exec.CommandContext(ctx, scriptInterpreters[filepath.Ext(path)], append([]string{path}, args[1:]...)...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = root, os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
