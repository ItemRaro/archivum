package main

import (
	"bytes"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
)

// cliRun runs an archivum command in-process and returns its output, so
// the window shows exactly what the CLI would print.
func cliRun(args ...string) (string, error) {
	var buf bytes.Buffer
	err := run(args, &buf, strings.NewReader(""))
	return buf.String(), err
}

// loadConfig reads the config file from its default place.
func loadConfig() (*config.Config, error) {
	p, err := config.DefaultPath()
	if err != nil {
		return nil, err
	}
	return config.Load(p)
}
