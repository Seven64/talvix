package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/files"
)

func (s *Server) registerFiles() {
	s.mux.HandleFunc("POST /api/v1/files", RequireAuth(s.pool, s.uploadFile))
	s.mux.HandleFunc("GET /api/v1/files/{id}", RequireAuth(s.pool, s.downloadFile))
}

// uploadFile nimmt den Dateiinhalt als Body entgegen. code ist die Transaktion,
// für die die Datei bestimmt ist; das Recht darauf ist Voraussetzung.
func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request) {
	code, ok := s.wsServer.registry.Resolve(strings.ToUpper(r.URL.Query().Get("code")), false)
	if !ok || !s.wsServer.registry.Has(code) {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "code ist Pflicht")
		return
	}
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, files.MaxUpload))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Die Datei ist zu groß (höchstens 20 MB)")
			return
		}
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_BODY", "Datei konnte nicht gelesen werden")
		return
	}
	if len(content) == 0 {
		writeError(w, http.StatusBadRequest, "FILE_EMPTY", "Die Datei ist leer")
		return
	}
	ctx := r.Context()
	var ref files.Ref
	err = s.pool.WithTenant(ctx, TenantFromCtx(ctx), func(tx pgx.Tx) error {
		if err := CheckPermission(ctx, tx, "transaction", code, "execute"); err != nil {
			return err
		}
		var err error
		ref, err = files.Save(ctx, tx, TenantFromCtx(ctx), UserFromCtx(ctx), files.Upload, []string{code},
			r.URL.Query().Get("name"), "application/octet-stream", content)
		return err
	})
	if err != nil {
		permErr(w, "file-upload", err)
		return
	}
	writeJSON(w, http.StatusCreated, ref)
}

func (s *Server) downloadFile(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "nicht gefunden")
		return
	}
	ctx := r.Context()
	var f *files.File
	err = s.pool.WithTenant(ctx, TenantFromCtx(ctx), func(tx pgx.Tx) error {
		var err error
		f, err = files.Load(ctx, tx, TenantFromCtx(ctx), UserFromCtx(ctx), id)
		return err
	})
	if errors.Is(err, files.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "nicht gefunden")
		return
	}
	if err != nil {
		writeInternalError(w, "file-download", err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", f.Mime)
	h.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(f.Content)
}
