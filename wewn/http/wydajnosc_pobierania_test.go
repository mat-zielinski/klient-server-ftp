package http

import (
	"crypto/rand"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"skrytka/wewn/konfiguracja"
)

// rozmiarPlikuWydajnosci: plik do pomiaru przepływu jednym połączeniem (pobranie całości przez TLS).
const rozmiarPlikuWydajnosci = 64 << 20

// BenchmarkPobieranieTLS: GET /api/pobierz przez httptest z TLS, jedno połączenie, cały plik.
// Uruchomienie: go test ./wewn/http/ -run=^$ -bench=PobieranieTLS -benchtime=20x
func BenchmarkPobieranieTLS(b *testing.B) {
	sr := noweSrodowisko(b, true)
	dane := make([]byte, rozmiarPlikuWydajnosci)
	_, _ = rand.Read(dane) // celowo: crypto/rand.Read nie zwraca błędu od Go 1.24
	if err := os.WriteFile(filepath.Join(sr.katalog, "Filmy", "duzy.bin"), dane, 0o600); err != nil {
		b.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(sr.h)
	srv.StartTLS()
	b.Cleanup(srv.Close)
	klient := srv.Client()
	token := sr.token("jan")
	b.SetBytes(rozmiarPlikuWydajnosci)
	b.ResetTimer()
	for b.Loop() {
		r, err := nethttp.NewRequest("GET", srv.URL+"/api/pobierz?udzial=Filmy&sciezka=/duzy.bin", nil)
		if err != nil {
			b.Fatal(err)
		}
		r.AddCookie(&nethttp.Cookie{Name: konfiguracja.NazwaCiasteczkaSesji, Value: token})
		odp, err := klient.Do(r)
		if err != nil {
			b.Fatal(err)
		}
		n, err := io.Copy(io.Discard, odp.Body)
		_ = odp.Body.Close() // celowo: treść przeczytana do końca
		if err != nil || n != rozmiarPlikuWydajnosci {
			b.Fatalf("przeczytano %d: %v", n, err)
		}
	}
}
