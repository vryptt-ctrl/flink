package handler

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"
)

const maxZipObjects = 1000

func (h *Handler) prepareZip(ctx context.Context, rawKeys []string) (keys []string, zipName string, errMsg string, err error) {
	if len(rawKeys) == 0 {
		return nil, "", "Select at least one item to download.", nil
	}

	seen := make(map[string]bool)
	add := func(key string) {
		if strings.HasSuffix(key, "/") || seen[key] {
			return
		}
		seen[key] = true
		keys = append(keys, key)
	}

	for _, rawKey := range rawKeys {
		key, ok := validateObjectKey(rawKey)
		if !ok || reservedPath(key) {
			return nil, "", "Invalid item.", nil
		}
		if !strings.HasSuffix(key, "/") {
			add(key)
			continue
		}

		objects, listErr := h.store.ListAll(ctx, key)
		if listErr != nil {
			return nil, "", "", listErr
		}
		for _, obj := range objects {
			add(obj.Key)
		}
	}

	if len(keys) == 0 {
		return nil, "", "No files to download.", nil
	}
	if len(keys) > maxZipObjects {
		return nil, "", fmt.Sprintf("Too many files (%d); maximum %d per ZIP.", len(keys), maxZipObjects), nil
	}
	sort.Strings(keys)

	zipName = "flink-files.zip"
	if len(rawKeys) == 1 {
		if base := keyBase(rawKeys[0]); base != "" {
			zipName = base + ".zip"
		}
	}
	return keys, zipName, "", nil
}

func (h *Handler) streamZip(w http.ResponseWriter, r *http.Request, keys []string, zipName string) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+asciiFilename(zipName)+`"`)

	zw := zip.NewWriter(w)
	for _, key := range keys {
		name, ok := safeZipEntryName(key)
		if !ok {
			log.Printf("zip: skip unsafe key %q", key)
			continue
		}

		body, err := h.store.Get(r.Context(), key)
		if err != nil {
			log.Printf("zip: get %q: %v", key, err)
			continue
		}

		entry, err := zw.CreateHeader(&zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: time.Now(),
		})
		if err == nil {
			_, err = io.Copy(entry, body)
		}
		body.Close()
		if err != nil {
			log.Printf("zip: write %q: %v", key, err)
			break
		}
	}
	if err := zw.Close(); err != nil {
		log.Printf("zip: close: %v", err)
	}
}

func safeZipEntryName(key string) (string, bool) {
	name := strings.ReplaceAll(key, "\\", "/")
	name = strings.TrimLeft(name, "/")
	if name == "" {
		return "", false
	}

	segments := strings.Split(name, "/")
	clean := make([]string, 0, len(segments))
	for _, seg := range segments {
		switch seg {
		case "", ".":
			continue
		case "..":
			return "", false
		}
		clean = append(clean, seg)
	}
	if len(clean) == 0 {
		return "", false
	}
	if len(clean[0]) == 2 && clean[0][1] == ':' && isAlpha(clean[0][0]) {
		return "", false
	}
	return strings.Join(clean, "/"), true
}

func isAlpha(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func asciiFilename(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
}
