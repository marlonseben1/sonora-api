package httpx

import (
	"testing"
	"time"
)

func TestLimitePorDia(t *testing.T) {
	esperaDe := novoLimitePorChave(5, 24*time.Hour)
	for i := range 5 {
		if espera := esperaDe("ana"); espera != 0 {
			t.Fatalf("request %d: espera %v", i+1, espera)
		}
	}
	// A 6ª espera a primeira ficha voltar: um quinto do dia, menos o pouco que já passou.
	if espera := esperaDe("ana"); espera < 4*time.Hour || espera > 24*time.Hour/5 {
		t.Errorf("6ª request: espera %v", espera)
	}
	if espera := esperaDe("bia"); espera != 0 {
		t.Errorf("outra pessoa tem o próprio limite: espera %v", espera)
	}
}

func TestLimitePorMinutoContinuaIgual(t *testing.T) {
	esperaDe := novoLimitePorChave(60, time.Minute)
	for i := range 60 {
		if espera := esperaDe("ana"); espera != 0 {
			t.Fatalf("request %d: espera %v", i+1, espera)
		}
	}
	// Uma ficha volta a cada segundo.
	if espera := esperaDe("ana"); espera <= 0 || espera > time.Second {
		t.Errorf("61ª request: espera %v", espera)
	}
}
