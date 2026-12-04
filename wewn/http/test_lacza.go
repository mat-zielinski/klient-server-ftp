package http

import (
	"crypto/rand"
	nethttp "net/http"
	"strconv"
	"sync"

	"skrytka/wewn/konfiguracja"
	"skrytka/wewn/rdzen"
)

// Test łącza (docs/api.md, „Szybkie pobieranie i test łącza”): strumień nieściśliwych danych do
// pomiaru przepustowości z przeglądarki. Nie trafia do transferów ani dziennika pobrań.

var errZlyRozmiarTestu = nowyBlad(nethttp.StatusBadRequest, "Nieprawidłowa liczba bajtów testu łącza.")

var errZaDuzoTestow = nowyBlad(nethttp.StatusTooManyRequests,
	"Za dużo równoległych testów łącza. Poczekaj, aż skończą się poprzednie.")

// daneTestuLacza: jeden losowy bufor tworzony raz (crypto/rand: nieściśliwy dla pośredników).
var daneTestuLacza = sync.OnceValue(func() []byte {
	b := make([]byte, konfiguracja.RozmiarDanychTestuLacza)
	_, _ = rand.Read(b) // celowo: od Go 1.24 crypto/rand.Read nigdy nie zwraca błędu
	return b
})

// testyLacza: liczba trwających testów na konto.
type testyLacza struct {
	mu      sync.Mutex
	aktywne map[string]int
}

// zajmij: false, gdy konto ma już MaksRownoleglychTestowLacza testów.
func (t *testyLacza) zajmij(login string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.aktywne == nil {
		t.aktywne = map[string]int{}
	}
	if t.aktywne[login] >= konfiguracja.MaksRownoleglychTestowLacza {
		return false
	}
	t.aktywne[login]++
	return true
}

func (t *testyLacza) zwolnij(login string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.aktywne[login]--
	if t.aktywne[login] <= 0 {
		delete(t.aktywne, login)
	}
}

// bajtyTestuLacza: liczba dziesiętna od MinTestuLacza do LimitTestuLacza.
func bajtyTestuLacza(tekst string) (int64, error) {
	for i := 0; i < len(tekst); i++ {
		if tekst[i] < '0' || tekst[i] > '9' {
			return 0, errZlyRozmiarTestu
		}
	}
	n, err := strconv.ParseInt(tekst, 10, 64)
	if err != nil || n < konfiguracja.MinTestuLacza || n > konfiguracja.LimitTestuLacza {
		return 0, errZlyRozmiarTestu
	}
	return n, nil
}

// testLacza: GET /api/test-lacza?bajty=N (tylko zalogowani).
func (s *serwer) testLacza(w nethttp.ResponseWriter, r *nethttp.Request, u rdzen.Uzytkownik) {
	n, err := bajtyTestuLacza(r.URL.Query().Get("bajty"))
	if err != nil {
		s.blad(w, r, err)
		return
	}
	if !s.testyLacza.zajmij(u.Login) {
		s.blad(w, r, errZaDuzoTestow)
		return
	}
	defer s.testyLacza.zwolnij(u.Login)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(n, 10))
	h.Set("Cache-Control", "no-store")
	h.Del("Content-Encoding")
	w.WriteHeader(nethttp.StatusOK)
	dane := daneTestuLacza()
	for n > 0 {
		k := min(n, int64(len(dane)))
		if _, err := w.Write(dane[:k]); err != nil {
			return // klient przerwał test
		}
		n -= k
	}
}
