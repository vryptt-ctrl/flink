package handler

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"flink/internal/storage"
)

const maxSearchResults = 200

type apiCrumb struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type apiFolder struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

type apiFile struct {
	Name     string `json:"name"`
	Key      string `json:"key"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Kind     string `json:"kind"`
}

type apiFilesResponse struct {
	Path       string      `json:"path"`
	Breadcrumb []apiCrumb  `json:"breadcrumb"`
	Folders    []apiFolder `json:"folders"`
	Files      []apiFile   `json:"files"`
	Query      string      `json:"query"`
	Truncated  bool        `json:"truncated"`
	NextToken  string      `json:"nextToken"`
}

type pathNameRequest struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type keysRequest struct {
	Path string   `json:"path"`
	Keys []string `json:"keys"`
	Dest string   `json:"dest"`
}

func apiCrumbs(prefix string) []apiCrumb {
	crumbs := []apiCrumb{{Name: "Root", Path: ""}}
	display := storage.DisplayPath(prefix)
	if display == "" {
		return crumbs
	}

	var cumulative string
	for _, part := range strings.Split(display, "/") {
		if cumulative == "" {
			cumulative = part
		} else {
			cumulative += "/" + part
		}
		crumbs = append(crumbs, apiCrumb{Name: part, Path: cumulative})
	}
	return crumbs
}

func toAPIFile(prefix string, key string, size int64, modified time.Time) apiFile {
	return apiFile{
		Name:     strings.TrimPrefix(key, prefix),
		Key:      key,
		Size:     size,
		Modified: modified.UTC().Format(time.RFC3339),
		Kind:     previewKind(key),
	}
}

func (h *Handler) apiFiles(w http.ResponseWriter, r *http.Request) {
	prefix, ok := storage.NormalizePath(r.URL.Query().Get("path"))
	if !ok || reservedPath(prefix) {
		apiError(w, http.StatusBadRequest, "invalid path")
		return
	}
	if !h.apiStoreReady(w) {
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	resp := apiFilesResponse{
		Path:       storage.DisplayPath(prefix),
		Breadcrumb: apiCrumbs(prefix),
		Folders:    []apiFolder{},
		Files:      []apiFile{},
		Query:      query,
	}

	if query != "" {
		objects, err := h.store.ListAll(r.Context(), prefix)
		if err != nil {
			log.Printf("search storage: %v", err)
			apiError(w, http.StatusBadGateway, "storage operation failed")
			return
		}

		needle := strings.ToLower(query)
		for _, obj := range objects {
			if strings.HasSuffix(obj.Key, "/") || !strings.Contains(strings.ToLower(obj.Key), needle) {
				continue
			}
			if len(resp.Files) >= maxSearchResults {
				resp.Truncated = true
				break
			}
			resp.Files = append(resp.Files, toAPIFile(prefix, obj.Key, obj.Size, obj.LastModified))
		}

		writeJSON(w, http.StatusOK, resp)
		return
	}

	result, err := h.store.List(r.Context(), prefix, r.URL.Query().Get("continuation"))
	if err != nil {
		log.Printf("list storage: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}

	for _, folder := range result.Folders {
		if folder == "_trash/" && prefix == "" {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(folder, prefix), "/")
		if name == "" {
			continue
		}
		resp.Folders = append(resp.Folders, apiFolder{Name: name, Key: folder})
	}
	for _, obj := range result.Objects {
		if strings.TrimPrefix(obj.Key, prefix) == "" {
			continue
		}
		resp.Files = append(resp.Files, toAPIFile(prefix, obj.Key, obj.Size, obj.LastModified))
	}
	resp.Truncated = result.Truncated
	resp.NextToken = result.NextToken

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) apiCreateFolder(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req pathNameRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	prefix, ok := storage.NormalizePath(req.Path)
	if !ok || reservedPath(prefix) {
		apiError(w, http.StatusBadRequest, "invalid path")
		return
	}
	name := strings.TrimSpace(req.Name)
	if !validFolderName(name) {
		apiError(w, http.StatusBadRequest, "invalid folder name")
		return
	}

	key := prefix + name + "/"
	if reservedPath(key) {
		apiError(w, http.StatusBadRequest, "reserved folder name")
		return
	}

	if err := h.store.CreateFolder(r.Context(), key); err != nil {
		log.Printf("create folder: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}

	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, "folder.create", prefix+name+"/")
	}
	writeJSON(w, http.StatusOK, map[string]string{"notice": "Folder " + name + " created."})
}

func (h *Handler) apiRename(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req struct {
		Path string `json:"path"`
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	src, ok := validateObjectKey(req.Key)
	if !ok || reservedPath(src) {
		apiError(w, http.StatusBadRequest, "invalid item")
		return
	}

	name := strings.TrimSpace(req.Name)
	if !validFolderName(name) {
		apiError(w, http.StatusBadRequest, "invalid name")
		return
	}

	dst := keyParent(src) + name
	if strings.HasSuffix(src, "/") {
		dst += "/"
	}
	if dst == src {
		apiError(w, http.StatusBadRequest, "name unchanged")
		return
	}
	if reservedPath(dst) {
		apiError(w, http.StatusBadRequest, "reserved destination name")
		return
	}

	exists, err := h.targetExists(r.Context(), dst)
	if err != nil {
		log.Printf("check target: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}
	if exists {
		apiError(w, http.StatusConflict, "destination already exists")
		return
	}

	if err := h.copyObject(r.Context(), src, dst, true); err != nil {
		log.Printf("rename: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}
	h.revokeShares(r.Context(), src)

	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, "rename", src+" -> "+dst)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"notice": fmt.Sprintf("%s renamed to %s.", keyBase(src), name),
	})
}

func (h *Handler) apiCopy(w http.ResponseWriter, r *http.Request) {
	h.apiCopyOrMove(w, r, false)
}

func (h *Handler) apiMove(w http.ResponseWriter, r *http.Request) {
	h.apiCopyOrMove(w, r, true)
}

func (h *Handler) apiCopyOrMove(w http.ResponseWriter, r *http.Request, move bool) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req keysRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Keys) == 0 {
		apiError(w, http.StatusBadRequest, "select at least one item")
		return
	}

	dest, ok := storage.NormalizePath(req.Dest)
	if !ok || reservedPath(dest) {
		apiError(w, http.StatusBadRequest, "invalid destination path")
		return
	}

	type pair struct{ src, dst string }
	var pairs []pair
	seen := make(map[string]bool)

	for _, rawKey := range req.Keys {
		src, ok := validateObjectKey(rawKey)
		if !ok || reservedPath(src) {
			apiError(w, http.StatusBadRequest, "invalid item")
			return
		}

		isDir := strings.HasSuffix(src, "/")
		dst := dest + keyBase(src)
		if isDir {
			dst += "/"
		}

		if dst == src {
			apiError(w, http.StatusBadRequest, keyBase(src)+" is already at the destination")
			return
		}
		if isDir && strings.HasPrefix(dst, src) {
			apiError(w, http.StatusBadRequest, "a folder cannot be moved into itself")
			return
		}
		if seen[dst] {
			apiError(w, http.StatusConflict, "destination name conflict: "+keyBase(src))
			return
		}
		seen[dst] = true

		exists, err := h.targetExists(r.Context(), dst)
		if err != nil {
			log.Printf("check target: %v", err)
			apiError(w, http.StatusBadGateway, "storage operation failed")
			return
		}
		if exists {
			apiError(w, http.StatusConflict, "destination already exists: "+dst)
			return
		}

		pairs = append(pairs, pair{src: src, dst: dst})
	}

	for _, p := range pairs {
		if err := h.copyObject(r.Context(), p.src, p.dst, move); err != nil {
			log.Printf("copy/move: %v", err)
			apiError(w, http.StatusBadGateway, "storage operation failed")
			return
		}
		if move {
			h.revokeShares(r.Context(), p.src)
		}
	}

	verb := "copied"
	action := "copy"
	if move {
		verb = "moved"
		action = "move"
	}
	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, action, fmt.Sprintf("%d items -> %s", len(pairs), dest))
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"notice": fmt.Sprintf("%d items %s.", len(pairs), verb),
	})
}

func (h *Handler) apiDelete(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req keysRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Keys) == 0 {
		apiError(w, http.StatusBadRequest, "select at least one item")
		return
	}

	user, ok := h.mustUser(w, r)
	if !ok {
		return
	}
	count := 0
	for _, rawKey := range req.Keys {
		src, ok := validateObjectKey(rawKey)
		if !ok || reservedPath(src) {
			continue
		}

		id, err := randomToken(16)
		if err != nil {
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		trashKey := "_trash/" + id + "/" + src

		size, err := h.copyToTrash(r.Context(), src, trashKey)
		if err != nil {
			log.Printf("move to trash: %v", err)
			apiError(w, http.StatusBadGateway, "storage operation failed")
			return
		}

		if _, err := h.db.ExecContext(r.Context(),
			`INSERT INTO trash (id, original_key, trash_key, size, deleted_by) VALUES (?, ?, ?, ?, ?)`,
			id, src, trashKey, size, nullableID(user.ID)); err != nil {
			log.Printf("record trash: %v", err)
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}

		if err := h.deleteObjects(r.Context(), src); err != nil {
			log.Printf("delete source: %v", err)
			apiError(w, http.StatusBadGateway, "storage operation failed")
			return
		}
		h.revokeShares(r.Context(), src)
		count++
	}

	h.audit(r, user.ID, "trash.delete", fmt.Sprintf("%d items", count))
	writeJSON(w, http.StatusOK, map[string]string{
		"notice": fmt.Sprintf("%d items moved to trash.", count),
	})
}

func (h *Handler) apiUpload(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	if h.maxUploadBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)
	}

	mr, err := r.MultipartReader()
	if err != nil {
		apiError(w, http.StatusBadRequest, "invalid upload form")
		return
	}

	prefix := ""
	havePath := false
	uploaded := []string{}

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			apiError(w, http.StatusBadRequest, "invalid upload form")
			return
		}

		switch part.FormName() {
		case "path":
			p, ok := storage.NormalizePath(readField(part))
			if !ok || reservedPath(p) {
				apiError(w, http.StatusBadRequest, "invalid path")
				return
			}
			prefix = p
			havePath = true

		case "file":
			if !havePath {
				apiError(w, http.StatusBadRequest, "path must be sent before files")
				return
			}
			name, ok := cleanFilename(part.FileName())
			if !ok {
				apiError(w, http.StatusBadRequest, "invalid file name")
				return
			}

			key := prefix + name
			if err := h.store.Upload(r.Context(), key, part, part.Header.Get("Content-Type")); err != nil {
				log.Printf("upload %q: %v", key, err)
				apiError(w, http.StatusBadGateway, "failed to upload "+name)
				return
			}
			if user := h.currentUser(r); user != nil {
				h.audit(r, user.ID, "upload", key)
			}
			h.revokeShares(r.Context(), key)
			uploaded = append(uploaded, name)

		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"uploaded": uploaded})
}

type apiPreviewResponse struct {
	Kind      string `json:"kind"`
	URL       string `json:"url,omitempty"`
	Text      string `json:"text,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

func (h *Handler) apiPreview(w http.ResponseWriter, r *http.Request) {
	key, ok := storage.NormalizeKey(r.URL.Query().Get("key"))
	if !ok || reservedPath(key) {
		apiError(w, http.StatusBadRequest, "invalid key")
		return
	}
	if !h.apiStoreReady(w) {
		return
	}

	resp := apiPreviewResponse{Kind: previewKind(key)}
	switch resp.Kind {
	case "image", "video", "audio", "pdf":
		target, err := h.store.PresignView(r.Context(), key, downloadTTL)
		if err != nil {
			log.Printf("presign preview %q: %v", key, err)
			apiError(w, http.StatusBadGateway, "failed to prepare preview")
			return
		}
		resp.URL = target

	case "text":
		body, err := h.store.Get(r.Context(), key)
		if err != nil {
			log.Printf("read preview %q: %v", key, err)
			apiError(w, http.StatusBadGateway, "failed to read object")
			return
		}
		defer body.Close()

		buf, err := io.ReadAll(io.LimitReader(body, maxPreviewBytes+1))
		if err != nil {
			log.Printf("read preview %q: %v", key, err)
			apiError(w, http.StatusBadGateway, "failed to read object")
			return
		}
		if len(buf) > maxPreviewBytes {
			resp.Truncated = true
			buf = buf[:maxPreviewBytes]
		}
		if bytes.IndexByte(buf, 0) >= 0 {
			resp.Kind = ""
		} else {
			resp.Text = string(buf)
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) apiZip(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req keysRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	keys, zipName, errMsg, err := h.prepareZip(r.Context(), req.Keys)
	if err != nil {
		log.Printf("prepare zip: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}
	if errMsg != "" {
		apiError(w, http.StatusBadRequest, errMsg)
		return
	}
	h.streamZip(w, r, keys, zipName)
}
