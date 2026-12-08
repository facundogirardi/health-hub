package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/facundogirardi/health-hub/internal/blob"
	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/store"
)

// Tipos aceptados: se validan por contenido (firma del archivo), no por extensión.
var allowedTypes = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
}

const maxDocsPerPerson = 2000

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	ds, err := s.store.ListDocuments(r.Context(), p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if ds == nil {
		ds = []model.Document{}
	}
	writeJSON(w, 200, ds)
}

func (s *Server) uploadDocument(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	limit := s.cfg.MaxUploadMB << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("el archivo supera los %d MB", s.cfg.MaxUploadMB))
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "falta el archivo (campo file)")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if int64(len(data)) > limit {
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("el archivo supera los %d MB", s.cfg.MaxUploadMB))
		return
	}
	if len(data) == 0 {
		writeErr(w, 400, "el archivo está vacío")
		return
	}
	ctype := sniff(data)
	if _, ok := allowedTypes[ctype]; !ok {
		writeErr(w, 415, "solo se aceptan PDF, JPG, PNG o WEBP")
		return
	}
	category := r.FormValue("category")
	if category == "" {
		category = "otro"
	}
	if !slices.Contains(model.DocumentCategories, category) {
		writeErr(w, 400, "categoría inválida")
		return
	}
	date := r.FormValue("date")
	if date == "" {
		date = s.now().UTC().Format("2006-01-02")
	}
	if !validDate(date) {
		writeErr(w, 400, "fecha inválida (AAAA-MM-DD)")
		return
	}
	recordID := r.FormValue("record_id")
	if recordID != "" {
		rec, err := s.store.GetRecord(r.Context(), recordID)
		if err != nil || rec.PersonID != p.ID {
			writeErr(w, 400, "registro inexistente")
			return
		}
	}

	// Límites: por persona y global (mantiene el uso dentro de la capa gratuita).
	existing, err := s.store.ListDocuments(r.Context(), p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if len(existing) >= maxDocsPerPerson {
		writeErr(w, 400, "esta persona llegó al máximo de documentos")
		return
	}
	_, total, err := s.store.DocumentStats(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if total+int64(len(data)) > s.cfg.MaxStorageMB<<20 {
		writeErr(w, http.StatusInsufficientStorage, "se alcanzó el espacio total configurado para documentos")
		return
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	for _, d := range existing {
		if d.SHA256 == hash {
			writeErr(w, 409, fmt.Sprintf("ese archivo ya está cargado (%s)", d.Filename))
			return
		}
	}

	doc := model.Document{
		ID: store.NewID(), PersonID: p.ID, RecordID: recordID, Filename: safeFilename(hdr.Filename, ctype),
		ContentType: ctype, Size: int64(len(data)), SHA256: hash, Category: category, Date: date,
		Description: clip(r.FormValue("description"), 500), UploadedBy: userFrom(r).ID,
	}
	doc.BlobKey = "persons/" + p.ID + "/" + doc.ID
	if err := s.blobs.Put(r.Context(), doc.BlobKey, ctype, bytes.NewReader(data)); err != nil {
		s.internal(w, r, err)
		return
	}
	doc, err = s.store.CreateDocument(r.Context(), doc)
	if err != nil {
		_ = s.blobs.Delete(r.Context(), doc.BlobKey)
		s.internal(w, r, err)
		return
	}
	if recordID != "" {
		if rec, err := s.store.GetRecord(r.Context(), recordID); err == nil {
			rec.DocumentIDs = append(rec.DocumentIDs, doc.ID)
			_ = s.store.UpdateRecord(r.Context(), rec)
		}
	}
	s.obs.Event("documents_uploaded", 1)
	s.obs.Event("documents_uploaded_bytes", doc.Size)
	s.audit(r, "documento.alta", p.ID+"/"+doc.ID)
	writeJSON(w, 201, doc)
}

// sniff detecta el tipo por los primeros bytes.
func sniff(b []byte) string {
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		return "application/pdf"
	}
	t := http.DetectContentType(b)
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = t[:i]
	}
	return t
}

// safeFilename limpia el nombre y le asegura la extensión correcta.
func safeFilename(name, ctype string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-()", r) {
			return r
		}
		return '_'
	}, name)
	name = strings.TrimSpace(name)
	ext := allowedTypes[ctype]
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" || base == "." {
		base = "documento"
	}
	return clip(base, 120) + ext
}

func (s *Server) document(w http.ResponseWriter, r *http.Request, p model.Person) (model.Document, bool) {
	d, err := s.store.GetDocument(r.Context(), r.PathValue("did"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && d.PersonID != p.ID) {
		writeErr(w, 404, "documento inexistente")
		return d, false
	}
	if err != nil {
		s.internal(w, r, err)
		return d, false
	}
	return d, true
}

func (s *Server) updateDocument(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	d, ok := s.document(w, r, p)
	if !ok {
		return
	}
	var in struct {
		Category    string `json:"category"`
		Date        string `json:"date"`
		Description string `json:"description"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !slices.Contains(model.DocumentCategories, in.Category) || !validDate(in.Date) {
		writeErr(w, 400, "categoría o fecha inválida")
		return
	}
	d.Category, d.Date, d.Description = in.Category, in.Date, clip(in.Description, 500)
	if err := s.store.UpdateDocument(r.Context(), d); err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) downloadDocument(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	d, ok := s.document(w, r, p)
	if !ok {
		return
	}
	rc, err := s.blobs.Get(r.Context(), d.BlobKey)
	if errors.Is(err, blob.ErrNotFound) {
		writeErr(w, 404, "el archivo ya no está disponible")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	defer rc.Close()
	disp := "inline"
	if r.URL.Query().Get("download") == "1" {
		disp = "attachment"
	}
	h := w.Header()
	h.Set("Content-Type", d.ContentType)
	h.Set("Content-Length", fmt.Sprint(d.Size))
	h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": d.Filename}))
	h.Set("Cache-Control", "private, no-store")
	// Solo el propio sitio puede mostrarlo en un iframe (vista previa); sin scripts.
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	s.audit(r, "documento.lectura", p.ID+"/"+d.ID)
	_, _ = io.Copy(w, rc)
}

func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	d, ok := s.document(w, r, p)
	if !ok {
		return
	}
	if err := s.blobs.Delete(r.Context(), d.BlobKey); err != nil {
		s.internal(w, r, err)
		return
	}
	if err := s.store.DeleteDocument(r.Context(), d.ID); err != nil {
		s.internal(w, r, err)
		return
	}
	// Quita la referencia de los registros que lo adjuntaban.
	if recs, err := s.store.ListRecords(r.Context(), p.ID); err == nil {
		for _, rec := range recs {
			if slices.Contains(rec.DocumentIDs, d.ID) {
				rec.DocumentIDs = removeString(rec.DocumentIDs, d.ID)
				_ = s.store.UpdateRecord(r.Context(), rec)
			}
		}
	}
	s.audit(r, "documento.baja", p.ID+"/"+d.ID)
	w.WriteHeader(http.StatusNoContent)
}
