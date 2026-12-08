// Package auth: hash de contraseñas (argon2id), tokens de sesión y protección contra
// fuerza bruta.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/crypto/argon2"
)

// Parámetros de argon2id (recomendación OWASP: m=19 MiB, t=2, p=1).
const (
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
)

// MinPasswordLen es el largo mínimo de contraseña.
const MinPasswordLen = 10

// HashPassword devuelve el hash en formato PHC: $argon2id$v=19$m=...,t=...,p=...$sal$hash.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// CheckPassword compara en tiempo constante.
func CheckPassword(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[4])
	want, err2 := enc.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash se usa para que un usuario inexistente tarde lo mismo que uno existente.
var dummyHash, _ = HashPassword("no-es-una-contraseña-real")

// CheckPasswordOrDummy verifica contra hash, o contra un hash ficticio si hash está vacío.
func CheckPasswordOrDummy(hash, pw string) bool {
	if hash == "" {
		CheckPassword(dummyHash, pw)
		return false
	}
	return CheckPassword(hash, pw)
}

// ValidatePassword aplica la política de contraseñas.
func ValidatePassword(pw, username string) error {
	if len([]rune(pw)) < MinPasswordLen {
		return fmt.Errorf("la contraseña debe tener al menos %d caracteres", MinPasswordLen)
	}
	if len(pw) > 128 {
		return errors.New("la contraseña es demasiado larga")
	}
	var letter, digit bool
	for _, r := range pw {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if !letter || !digit {
		return errors.New("la contraseña debe tener letras y números")
	}
	if username != "" && strings.Contains(strings.ToLower(pw), strings.ToLower(username)) {
		return errors.New("la contraseña no puede contener el usuario")
	}
	return nil
}

// NewToken genera un token de sesión aleatorio (256 bits) y su ID de almacenamiento (SHA-256).
func NewToken() (token, id string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, TokenID(token)
}

// TokenID es el hash con el que se guarda la sesión.
func TokenID(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Limiter bloquea temporalmente una clave (IP o usuario) después de varios fallos.
type Limiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	lockout  time.Duration
	failures map[string][]time.Time
	locked   map[string]time.Time
	now      func() time.Time
}

// NewLimiter: max fallos dentro de window bloquean la clave por lockout.
func NewLimiter(max int, window, lockout time.Duration) *Limiter {
	return &Limiter{max: max, window: window, lockout: lockout, failures: map[string][]time.Time{}, locked: map[string]time.Time{}, now: time.Now}
}

// Locked indica si la clave está bloqueada y hasta cuándo.
func (l *Limiter) Locked(key string) (bool, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	until, ok := l.locked[key]
	if !ok {
		return false, time.Time{}
	}
	if l.now().After(until) {
		delete(l.locked, key)
		return false, time.Time{}
	}
	return true, until
}

// Fail registra un fallo. Devuelve true si la clave quedó bloqueada.
func (l *Limiter) Fail(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var recent []time.Time
	for _, t := range l.failures[key] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	recent = append(recent, now)
	l.failures[key] = recent
	if len(recent) >= l.max {
		l.locked[key] = now.Add(l.lockout)
		delete(l.failures, key)
		return true
	}
	return false
}

// Reset limpia los fallos de la clave (después de un login correcto).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}
