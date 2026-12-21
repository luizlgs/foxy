package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSkills(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "personalidade.md", "# Personalidade\n\nSeja legal.\n")
	writeFile(t, dir, "b-regras.md", "  Não xingue.  ")
	writeFile(t, dir, "vazia.md", "   \n")
	writeFile(t, dir, "notas.txt", "ignorar")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "sub"), "dentro.md", "ignorar")

	got, err := LoadSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"b-regras.md", "personalidade.md"}; !reflect.DeepEqual(got.Names, want) {
		t.Errorf("Names = %v, want %v", got.Names, want)
	}
	want := "Não xingue." + skillSeparator + "# Personalidade\n\nSeja legal."
	if got.Prompt != want {
		t.Errorf("Prompt = %q, want %q", got.Prompt, want)
	}
}

func TestLoadSkillsErrors(t *testing.T) {
	if _, err := LoadSkills(filepath.Join(t.TempDir(), "nao-existe")); err == nil || !strings.Contains(err.Error(), "não existe") {
		t.Errorf("pasta inexistente: err = %v", err)
	}

	empty := t.TempDir()
	writeFile(t, empty, "vazia.md", "")
	if _, err := LoadSkills(empty); err == nil || !strings.Contains(err.Error(), "nenhuma skill") {
		t.Errorf("pasta sem skills: err = %v", err)
	}
}

// Garante que as skills reais do projeto carregam.
func TestLoadProjectSkills(t *testing.T) {
	got, err := LoadSkills("../../skills")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Prompt, "Foxy") {
		t.Errorf("a skill de personalidade deveria citar o Foxy: %q", got.Prompt)
	}
}
