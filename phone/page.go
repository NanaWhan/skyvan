package phone

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Set here because Windows takes these from the registry, where another program
// may have changed them, and the browser refuses a script with the wrong type.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".woff2": "font/woff2", ".woff": "font/woff",
}

// Page serves the phone's page and its assets from the built interface.
func Page(files fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "phone.html"
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			name = strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		} else if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		body, err := fs.ReadFile(files, name)
		kind := types[path.Ext(name)]
		if err != nil || kind == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(body)
	})
}
