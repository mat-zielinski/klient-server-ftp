package http

import (
	"bytes"
	"compress/gzip"
	nethttp "net/http"
	"strconv"
	"testing"

	"skrytka/wewn/konfiguracja"
	"skrytka/wewn/uslugi/dziennik"
)

func TestTestLacza(t *testing.T) {
	przypadki := []struct {
		nazwa, bajty, login string
		kod                 int
	}{
		{"minimum", strconv.Itoa(konfiguracja.MinTestuLacza), "jan", 200},
		{"nie wielokrotność bufora", strconv.Itoa(konfiguracja.MinTestuLacza*2 + 7), "jan", 200},
		{"za mało", strconv.Itoa(konfiguracja.MinTestuLacza - 1), "jan", 400},
		{"za dużo", strconv.Itoa(konfiguracja.LimitTestuLacza + 1), "jan", 400},
		{"ujemne", "-1048576", "jan", 400},
		{"z jednostką", "1MB", "jan", 400},
		{"z plusem", "+1048576", "jan", 400},
		{"puste", "", "jan", 400},
		{"bez sesji", strconv.Itoa(konfiguracja.MinTestuLacza), "", 401},
	}
	for _, p := range przypadki {
		t.Run(p.nazwa, func(t *testing.T) {
			sr := noweSrodowisko(t, true)
			w := sr.wykonaj(zadanie{metoda: "GET", adres: "/api/test-lacza?bajty=" + p.bajty, login: p.login,
				naglowki: map[string]string{"Accept-Encoding": "gzip"}})
			if w.Code != p.kod {
				t.Fatalf("kod %d: %s", w.Code, w.Body)
			}
			if p.kod != 200 {
				return
			}
			h := w.Header()
			if h.Get("Content-Length") != p.bajty || w.Body.Len() != atoi(t, p.bajty) {
				t.Fatalf("Content-Length %q, treść %d", h.Get("Content-Length"), w.Body.Len())
			}
			if h.Get("Content-Encoding") != "" || h.Get("Cache-Control") != "no-store" ||
				h.Get("Content-Type") != "application/octet-stream" {
				t.Fatalf("nagłówki %v", h)
			}
			if spakowane := gzipuj(t, w.Body.Bytes()); len(spakowane) < w.Body.Len()*9/10 {
				t.Fatalf("dane ściśliwe: %d → %d", w.Body.Len(), len(spakowane))
			}
			if n := sr.koniec.ile(); n != 0 || len(sr.rejestr.Aktywne("")) != 0 {
				t.Fatalf("test łącza w transferach: %d", n)
			}
			for _, wp := range sr.dziennik.kopia() {
				if wp.Rodzaj == dziennik.RodzajPobranie {
					t.Fatalf("test łącza w dzienniku: %+v", wp)
				}
			}
		})
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func gzipuj(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestTestLaczaLimitRownoleglych: przy MaksRownoleglychTestowLacza trwających testach konta kolejny = 429;
// inne konto bez zmian; po zwolnieniu znowu 200.
func TestTestLaczaLimitRownoleglych(t *testing.T) {
	sr := noweSrodowisko(t, true)
	adres := "/api/test-lacza?bajty=" + strconv.Itoa(konfiguracja.MinTestuLacza)
	for i := 0; i < konfiguracja.MaksRownoleglychTestowLacza; i++ {
		if !sr.s.testyLacza.zajmij("jan") {
			t.Fatalf("zajęcie %d odrzucone", i)
		}
	}
	if w := sr.wykonaj(zadanie{metoda: "GET", adres: adres, login: "jan"}); w.Code != nethttp.StatusTooManyRequests {
		t.Fatalf("nadmiar: kod %d, chcę 429", w.Code)
	}
	if w := sr.wykonaj(zadanie{metoda: "GET", adres: adres, login: "admin"}); w.Code != 200 {
		t.Fatalf("inne konto: kod %d", w.Code)
	}
	sr.s.testyLacza.zwolnij("jan")
	if w := sr.wykonaj(zadanie{metoda: "GET", adres: adres, login: "jan"}); w.Code != 200 {
		t.Fatalf("po zwolnieniu: kod %d", w.Code)
	}
	// Zakończony test zwalnia miejsce (defer): wciąż jedno wolne.
	if w := sr.wykonaj(zadanie{metoda: "GET", adres: adres, login: "jan"}); w.Code != 200 {
		t.Fatalf("drugi po zwolnieniu: kod %d", w.Code)
	}
}
