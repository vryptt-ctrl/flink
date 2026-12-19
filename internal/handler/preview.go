package handler

import (
	"path"
	"strings"
)

const maxPreviewBytes = 256 * 1024

func previewKind(key string) string {
	switch strings.ToLower(path.Ext(key)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".bmp", ".svg":
		return "image"
	case ".mp4", ".webm", ".mov", ".mkv":
		return "video"
	case ".mp3", ".wav", ".ogg", ".flac", ".m4a":
		return "audio"
	case ".pdf":
		return "pdf"
	case ".txt", ".md", ".log", ".csv", ".json", ".xml", ".yaml", ".yml", ".toml",
		".go", ".py", ".js", ".ts", ".css", ".html", ".sql", ".sh", ".ini", ".conf":
		return "text"
	default:
		return ""
	}
}
