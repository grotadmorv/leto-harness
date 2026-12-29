package server

import (
	"fmt"
	"net/http"
	"os"
	"strings"
)

func Start(config string) error {
	raw, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(raw)) {
		if port, ok := strings.CutPrefix(line, "port = "); ok {
			return http.ListenAndServe(":"+strings.TrimSpace(port), nil)
		}
	}
	return fmt.Errorf("no port in %s", config)
}
