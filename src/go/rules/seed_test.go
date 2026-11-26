package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSeedFileCopiesTheDefaultWhenTheFileIsMissing(t *testing.T) {
	dir := t.TempDir()
	defaultPath := filepath.Join(dir, "rules.default.md")
	target := filepath.Join(dir, "rules", "rules.md")

	if err := os.WriteFile(defaultPath, []byte("standardregler"), 0o644); err != nil {
		t.Fatalf("kunde inte skriva standardreglerna: %v", err)
	}

	if err := SeedFile(target, defaultPath); err != nil {
		t.Fatalf("SeedFile: %v", err)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("kunde inte läsa den seedade filen: %v", err)
	}
	if string(data) != "standardregler" {
		t.Errorf("filen innehåller %q, vill ha %q", data, "standardregler")
	}
}

func TestSeedFileKeepsAnExistingFile(t *testing.T) {
	dir := t.TempDir()
	defaultPath := filepath.Join(dir, "rules.default.md")
	target := filepath.Join(dir, "rules.md")

	if err := os.WriteFile(defaultPath, []byte("standardregler"), 0o644); err != nil {
		t.Fatalf("kunde inte skriva standardreglerna: %v", err)
	}
	if err := os.WriteFile(target, []byte("sparade regler"), 0o644); err != nil {
		t.Fatalf("kunde inte skriva regelfilen: %v", err)
	}

	if err := SeedFile(target, defaultPath); err != nil {
		t.Fatalf("SeedFile: %v", err)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("kunde inte läsa regelfilen: %v", err)
	}
	if string(data) != "sparade regler" {
		t.Errorf("den sparade versionen skrevs över: %q", data)
	}
}

func TestSeedFileReplacesAnEmptyFile(t *testing.T) {
	dir := t.TempDir()
	defaultPath := filepath.Join(dir, "rules.default.md")
	target := filepath.Join(dir, "rules.md")

	if err := os.WriteFile(defaultPath, []byte("standardregler"), 0o644); err != nil {
		t.Fatalf("kunde inte skriva standardreglerna: %v", err)
	}
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		t.Fatalf("kunde inte skriva regelfilen: %v", err)
	}

	if err := SeedFile(target, defaultPath); err != nil {
		t.Fatalf("SeedFile: %v", err)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("kunde inte läsa regelfilen: %v", err)
	}
	if string(data) != "standardregler" {
		t.Errorf("filen innehåller %q, vill ha %q", data, "standardregler")
	}
}

func TestSeedFileFailsWhenTheDefaultIsMissing(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "rules.md")

	err := SeedFile(target, filepath.Join(dir, "saknas.md"))
	if err == nil {
		t.Fatal("ville ha ett fel när standardreglerna saknas")
	}

	if _, statErr := os.Stat(target); statErr == nil {
		t.Error("filen skapades trots att standardreglerna saknades")
	}
}
