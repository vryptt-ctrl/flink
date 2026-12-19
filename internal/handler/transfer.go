package handler

import (
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"

	"flink/internal/storage"
)

const downloadTTL = 15 * time.Minute

func (h *Handler) filesDownload(w http.ResponseWriter, r *http.Request) {
	key, ok := storage.NormalizeKey(r.URL.Query().Get("key"))
	if !ok || reservedPath(key) {
		http.Error(w, "invalid key", http.StatusBadRequest)
		return
	}
	if h.store == nil {
		http.Error(w, "storage is not configured", http.StatusServiceUnavailable)
		return
	}

	target, err := h.store.PresignGet(r.Context(), key, path.Base(key), downloadTTL)
	if err != nil {
		log.Printf("presign download %q: %v", key, err)
		http.Error(w, "failed to prepare download", http.StatusBadGateway)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func readField(part *multipart.Part) string {
	buf, _ := io.ReadAll(io.LimitReader(part, 4096))
	return strings.TrimSpace(string(buf))
}

func cleanFilename(name string) (string, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.TrimSpace(name)

	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return "", false
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f {
			return "", false
		}
	}
	return name, true
}
