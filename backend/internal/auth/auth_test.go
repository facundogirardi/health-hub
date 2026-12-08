package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword("clave-segura-123")
	if err != nil || !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash: %q %v", h, err)
	}
	if !CheckPassword(h, "clave-segura-123") || CheckPassword(h, "clave-segura-124") {
		t.Error("verificación incorrecta")
	}
	h2, _ := HashPassword("clave-segura-123")
	if h == h2 {
		t.Error("la sal debería ser aleatoria")
	}
	if CheckPassword("basura", "x") || CheckPasswordOrDummy("", "x") {
		t.Error("hash inválido o vacío no debería validar")
	}
}

func TestValidatePassword(t *testing.T) {
	for pw, ok := range map[string]bool{"corta1": false, "sololetrasmuchas": false, "1234567890123": false, "facundo2026xx": false, "Montaña-azul-77": true} {
		if err := ValidatePassword(pw, "facundo"); (err == nil) != ok {
			t.Errorf("%q: %v", pw, err)
		}
	}
}

func TestToken(t *testing.T) {
	tok, id := NewToken()
	if len(tok) < 40 || TokenID(tok) != id || id == tok {
		t.Error("token")
	}
}

func TestLimiter(t *testing.T) {
	now := time.Now()
	l := NewLimiter(3, time.Minute, 10*time.Minute)
	l.now = func() time.Time { return now }
	l.Fail("a")
	l.Fail("a")
	if locked, _ := l.Locked("a"); locked {
		t.Fatal("todavía no")
	}
	if !l.Fail("a") {
		t.Fatal("al tercer fallo se bloquea")
	}
	if locked, _ := l.Locked("a"); !locked {
		t.Fatal("bloqueado")
	}
	now = now.Add(11 * time.Minute)
	if locked, _ := l.Locked("a"); locked {
		t.Fatal("el bloqueo vence")
	}
}
