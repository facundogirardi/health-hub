package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/facundogirardi/health-hub/internal/auth"
	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/store"
)

var usernameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

func (s *Server) meta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"version": s.cfg.Version, "metric_types": model.MetricTypes, "record_types": model.RecordTypes,
		"document_categories": model.DocumentCategories, "max_upload_mb": s.cfg.MaxUploadMB, "min_password": auth.MinPasswordLen,
		"demo": s.cfg.Demo,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		// Remember: "recordarme en este dispositivo", la sesión dura RememberTTL en vez de SessionTTL.
		Remember bool `json:"remember"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	username := strings.ToLower(strings.TrimSpace(in.Username))
	ip := clientIP(r)
	for _, k := range []string{"ip:" + ip, "user:" + username} {
		lim := s.ipLimit
		if strings.HasPrefix(k, "user:") {
			lim = s.usLimit
		}
		if locked, until := lim.Locked(k); locked {
			s.obs.Event("login_blocked", 1)
			w.Header().Set("Retry-After", fmt.Sprint(int(time.Until(until).Seconds())+1))
			writeErr(w, http.StatusTooManyRequests, "demasiados intentos fallidos: probá de nuevo en unos minutos")
			return
		}
	}
	u, err := s.store.GetUserByUsername(r.Context(), username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internal(w, r, err)
		return
	}
	if !auth.CheckPasswordOrDummy(u.PasswordHash, in.Password) || u.Disabled {
		s.ipLimit.Fail("ip:" + ip)
		if s.usLimit.Fail("user:" + username) {
			s.log.Warn("usuario bloqueado por intentos fallidos", "username", username, "ip", ip)
		}
		s.obs.Event("login_fail", 1)
		e := model.AuditEntry{Time: s.now().UTC(), Username: username, Action: "login.fallido", IP: ip}
		_ = s.store.AddAudit(context.WithoutCancel(r.Context()), e)
		writeErr(w, http.StatusUnauthorized, "usuario o contraseña incorrectos")
		return
	}
	s.usLimit.Reset("user:" + username)
	s.ipLimit.Reset("ip:" + ip)

	ttl := s.cfg.SessionTTL
	if in.Remember {
		ttl = s.cfg.RememberTTL
	}
	token, id := auth.NewToken()
	sess := model.Session{ID: id, UserID: u.ID, CreatedAt: s.now().UTC(), ExpiresAt: s.now().UTC().Add(ttl), IP: ip, UserAgent: clip(r.UserAgent(), 200)}
	if err := s.store.CreateSession(r.Context(), sess); err != nil {
		s.internal(w, r, err)
		return
	}
	u.LastLogin = s.now().UTC()
	_ = s.store.UpdateUser(r.Context(), u)
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookies,
		SameSite: http.SameSiteStrictMode, Expires: sess.ExpiresAt,
	})
	s.obs.Event("login_ok", 1)
	s.audit(r.WithContext(context.WithValue(r.Context(), userKey, u)), "login", "")
	writeJSON(w, 200, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		id := auth.TokenID(c.Value)
		_ = s.store.DeleteSession(r.Context(), id)
		s.cache.invalidateUser(userFrom(r).ID)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	s.audit(r, "logout", "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, userFrom(r)) }

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := s.store.GetUser(r.Context(), userFrom(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if !auth.CheckPassword(u.PasswordHash, in.Current) {
		writeErr(w, 400, "la contraseña actual no es correcta")
		return
	}
	if in.New == in.Current {
		writeErr(w, 400, "la nueva contraseña debe ser distinta")
		return
	}
	if err := auth.ValidatePassword(in.New, u.Username); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if u.PasswordHash, err = auth.HashPassword(in.New); err != nil {
		s.internal(w, r, err)
		return
	}
	u.MustChange = false
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		s.internal(w, r, err)
		return
	}
	// Cierra las demás sesiones y crea una nueva para este dispositivo.
	_ = s.store.DeleteUserSessions(r.Context(), u.ID)
	s.cache.invalidateUser(u.ID)
	token, id := auth.NewToken()
	sess := model.Session{ID: id, UserID: u.ID, CreatedAt: s.now().UTC(), ExpiresAt: s.now().UTC().Add(s.cfg.SessionTTL), IP: clientIP(r), UserAgent: clip(r.UserAgent(), 200)}
	if err := s.store.CreateSession(r.Context(), sess); err != nil {
		s.internal(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteStrictMode, Expires: sess.ExpiresAt})
	s.audit(r, "password.cambio", "")
	writeJSON(w, 200, u)
}

// ---- usuarios (admin)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	us, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, 200, us)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
		Role        string `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := s.newUser(r.Context(), in.Username, in.DisplayName, in.Password, in.Role, true)
	if err != nil {
		code := 400
		if errors.Is(err, store.ErrConflict) {
			code = 409
			err = errors.New("ese usuario ya existe")
		}
		writeErr(w, code, err.Error())
		return
	}
	s.audit(r, "usuario.alta", u.Username)
	writeJSON(w, 201, u)
}

// newUser valida y crea un usuario.
func (s *Server) newUser(ctx context.Context, username, display, password, role string, mustChange bool) (model.User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if !usernameRE.MatchString(username) {
		return model.User{}, errors.New("usuario inválido: 3 a 32 caracteres, letras minúsculas, números, punto, guion")
	}
	if role == "" {
		role = model.RoleMember
	}
	if role != model.RoleAdmin && role != model.RoleMember {
		return model.User{}, errors.New("rol inválido")
	}
	if err := auth.ValidatePassword(password, username); err != nil {
		return model.User{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return model.User{}, err
	}
	display = clip(display, 80)
	if display == "" {
		display = username
	}
	return s.store.CreateUser(ctx, model.User{Username: username, DisplayName: display, Role: role, PasswordHash: hash, MustChange: mustChange})
}

// Bootstrap crea el primer administrador si no hay usuarios.
func (s *Server) Bootstrap(ctx context.Context, username, password string) error {
	n, err := s.store.CountUsers(ctx)
	if err != nil || n > 0 || username == "" {
		return err
	}
	if password == "" {
		return errors.New("no hay usuarios: definí ADMIN_USERNAME y ADMIN_PASSWORD para crear el administrador")
	}
	u, err := s.newUser(ctx, username, "Administrador", password, model.RoleAdmin, true)
	if err != nil {
		return fmt.Errorf("creando el administrador inicial: %w", err)
	}
	s.log.Info("administrador inicial creado", "username", u.Username)
	return nil
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName *string `json:"display_name"`
		Role        *string `json:"role"`
		Disabled    *bool   `json:"disabled"`
		Password    *string `json:"password"` // reseteo: queda como temporal
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := s.store.GetUser(r.Context(), r.PathValue("uid"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "usuario inexistente")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	self := u.ID == userFrom(r).ID
	if in.DisplayName != nil {
		u.DisplayName = clip(*in.DisplayName, 80)
	}
	if in.Role != nil {
		if *in.Role != model.RoleAdmin && *in.Role != model.RoleMember {
			writeErr(w, 400, "rol inválido")
			return
		}
		if self && *in.Role != model.RoleAdmin {
			writeErr(w, 400, "no podés quitarte el rol de administrador")
			return
		}
		u.Role = *in.Role
	}
	if in.Disabled != nil {
		if self && *in.Disabled {
			writeErr(w, 400, "no podés deshabilitar tu propio usuario")
			return
		}
		u.Disabled = *in.Disabled
	}
	if in.Password != nil {
		if err := auth.ValidatePassword(*in.Password, u.Username); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if u.PasswordHash, err = auth.HashPassword(*in.Password); err != nil {
			s.internal(w, r, err)
			return
		}
		u.MustChange = !self
	}
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		s.internal(w, r, err)
		return
	}
	if in.Password != nil || (in.Disabled != nil && *in.Disabled) {
		_ = s.store.DeleteUserSessions(r.Context(), u.ID)
	}
	s.cache.invalidateUser(u.ID)
	s.audit(r, "usuario.modificacion", u.Username)
	writeJSON(w, 200, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("uid")
	if id == userFrom(r).ID {
		writeErr(w, 400, "no podés borrar tu propio usuario")
		return
	}
	u, err := s.store.GetUser(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "usuario inexistente")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	// Las personas que eran solo de este usuario pasan al administrador que lo borra,
	// así nunca quedan historias clínicas huérfanas.
	persons, err := s.store.ListPersons(r.Context(), id)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	admin := userFrom(r)
	for _, p := range persons {
		p.Members = removeString(p.Members, id)
		if p.OwnerID == id {
			p.OwnerID = admin.ID
			if !p.HasMember(admin.ID) {
				p.Members = append(p.Members, admin.ID)
			}
		}
		if err := s.store.UpdatePerson(r.Context(), p); err != nil {
			s.internal(w, r, err)
			return
		}
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		s.internal(w, r, err)
		return
	}
	s.cache.invalidateUser(id)
	s.audit(r, "usuario.baja", u.Username)
	w.WriteHeader(http.StatusNoContent)
}

func removeString(xs []string, x string) []string {
	out := xs[:0:0]
	for _, v := range xs {
		if v != x {
			out = append(out, v)
		}
	}
	return out
}
