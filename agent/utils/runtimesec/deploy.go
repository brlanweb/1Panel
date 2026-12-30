package runtimesec

import (
	"embed"
	"os"
	"path/filepath"
	"strings"
)

const (
	FalcoContainer = "1panel-falco"
	FalcoVersion   = "0.45.2"
	FalcoImage     = "falcosecurity/falco:" + FalcoVersion
)

//go:embed falco/*
var falcoFiles embed.FS

// WriteFalcoFiles renders the deployment into dir and returns the compose path.
func WriteFalcoFiles(dir, tracefs string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	replacer := strings.NewReplacer("${FALCO_IMAGE}", FalcoImage, "${FALCO_TRACEFS}", tracefs)
	for _, name := range []string{"docker-compose.yml", "1panel-config.yaml", "1panel-rules.yaml"} {
		content, err := falcoFiles.ReadFile("falco/" + name)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(replacer.Replace(string(content))), 0o644); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "docker-compose.yml"), nil
}
