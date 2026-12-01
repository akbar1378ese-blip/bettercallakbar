package sub

import (
	"embed"
	"html/template"
	"sync"
)

//go:embed subtheme/ourenus.html
var subThemeFS embed.FS

var (
	embeddedSubThemeOnce sync.Once
	embeddedSubTheme     *template.Template
	embeddedSubThemeErr  error
)

func loadEmbeddedSubTheme() (*template.Template, error) {
	embeddedSubThemeOnce.Do(func() {
		body, err := subThemeFS.ReadFile("subtheme/ourenus.html")
		if err != nil {
			embeddedSubThemeErr = err
			return
		}
		embeddedSubTheme, embeddedSubThemeErr = template.New("ourenus.html").Parse(string(body))
	})
	return embeddedSubTheme, embeddedSubThemeErr
}
