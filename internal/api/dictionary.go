package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"lps/internal/pack"
)

type dictMeta struct {
	Size   int64
	SHA256 string
}

// dictCache holds the size and checksum of dictionary files, computed once per path.
type dictCache struct {
	mu sync.Mutex
	m  map[string]dictMeta
}

func (c *dictCache) meta(path string) (dictMeta, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if m, ok := c.m[path]; ok {
		return m, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return dictMeta{}, err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()

	n, err := io.Copy(h, f)
	if err != nil {
		return dictMeta{}, err
	}

	m := dictMeta{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}
	if c.m == nil {
		c.m = map[string]dictMeta{}
	}

	c.m[path] = m

	return m, nil
}

// currentPack returns the loaded pack or nil.
func (s *Server) currentPack() *pack.Pack {
	if s.d.Pack == nil {
		return nil
	}

	return s.d.Pack()
}

// servablePack returns the pack a client may download; a pack that lost its coordinates only
// provides the dictionary.
func (s *Server) servablePack() *pack.Pack {
	if p := s.currentPack(); p != nil && p.Raw != nil {
		return p
	}

	return nil
}

func (s *Server) handleDictionary(w http.ResponseWriter, _ *http.Request) {
	if p := s.currentPack(); p != nil {
		sum := sha256.Sum256(p.CitiesDB2)
		writeJSON(w, http.StatusOK, map[string]any{
			"version": p.Dict.Version, "size": len(p.CitiesDB2), "sha256": hex.EncodeToString(sum[:]),
		})

		return
	}

	if s.d.Dict == nil || s.d.DictPath == nil {
		writeNotFound(w, "Словарь не загружен")

		return
	}

	m, err := s.dicts.meta(s.d.DictPath())
	if err != nil {
		writeInternal(w, err)

		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"version": s.d.Dict().Version, "size": m.Size, "sha256": m.SHA256})
}

func (s *Server) handleDictionaryFile(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutSuffix(r.PathValue("file"), ".db2")
	v, err := strconv.Atoi(name)

	if p := s.currentPack(); p != nil {
		if !ok || err != nil || v != p.Dict.Version {
			writeNotFound(w, "Версия словаря не найдена")

			return
		}

		serveImmutable(w, r, p.CitiesDB2)

		return
	}

	if !ok || err != nil || s.d.Dict == nil || s.d.DictPath == nil || v != s.d.Dict().Version {
		writeNotFound(w, "Версия словаря не найдена")

		return
	}

	f, err := os.Open(s.d.DictPath())
	if err != nil {
		writeInternal(w, err)

		return
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		writeInternal(w, err)

		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// serveImmutable sends a versioned file that never changes under its URL.
func serveImmutable(w http.ResponseWriter, r *http.Request, b []byte) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}

func (s *Server) handlePack(w http.ResponseWriter, _ *http.Request) {
	p := s.servablePack()
	if p == nil {
		writeNotFound(w, "Пакет словаря не загружен")

		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version": p.Manifest.Version, "format": p.Manifest.Format, "size": len(p.Raw), "sha256": p.SHA256,
	})
}

func (s *Server) handlePackFile(w http.ResponseWriter, r *http.Request) {
	p := s.servablePack()
	name, ok := strings.CutSuffix(r.PathValue("file"), ".lpspack")
	v, err := strconv.Atoi(name)

	if p == nil || !ok || err != nil || v != p.Manifest.Version {
		writeNotFound(w, "Версия пакета не найдена")

		return
	}

	serveImmutable(w, r, p.Raw)
}
