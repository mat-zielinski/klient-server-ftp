package http

import (
	"fmt"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"skrytka/wewn/konfiguracja"
	"skrytka/wewn/uslugi/dziennik"
	"skrytka/wewn/uslugi/transfery"
)

const (
	adresKawalkowTestu = "/api/pobierz?udzial=Wspolne&sciezka=/film.bin"
	idPobraniaTestu    = "Abc_def-0123456789"
	trescKawalkowTestu = "0123456789abcdefghijklmnopqrstuv" // 32 bajty
)

// kawalekTestu: Range "a-b" pobrania z id (login "" = jan).
type kawalekTestu struct {
	login, id, adres, zakres string
}

func (sr *srodowisko) pobierzKawalekTestu(k kawalekTestu, token string) *httptest.ResponseRecorder {
	n := map[string]string{"Range": "bytes=" + k.zakres}
	if k.id != "-" {
		n[konfiguracja.NaglowekIdPobrania] = k.id
	}
	return sr.wykonaj(zadanie{metoda: "GET", adres: k.adres, ciasteczko: token, naglowki: n})
}

// kawalki: n równych kawałków pliku o rozmiarze rozmiar.
func kawalki(n, rozmiar int) []string {
	z := make([]string, 0, n)
	krok := rozmiar / n
	for i := 0; i < n; i++ {
		koniec := (i+1)*krok - 1
		if i == n-1 {
			koniec = rozmiar - 1
		}
		z = append(z, fmt.Sprintf("%d-%d", i*krok, koniec))
	}
	return z
}

// TestPobieranieKawalkamiJedenTransfer: równoległe kawałki tego samego pobrania = jeden transfer, jeden
// callback naKoniec (jeden wpis dziennika), suma bajtów = rozmiar; inny login, plik lub id = osobno.
func TestPobieranieKawalkamiJedenTransfer(t *testing.T) {
	przypadki := []struct {
		nazwa     string
		kawalki   []kawalekTestu
		wyniki    []string
		przeslano []int64
	}{
		{"cztery równoległe kawałki", kawalkiPliku("", idPobraniaTestu, adresKawalkowTestu, 4),
			[]string{transfery.WynikOk}, []int64{32}},
		{"osiem równoległych kawałków", kawalkiPliku("", idPobraniaTestu, adresKawalkowTestu, 8),
			[]string{transfery.WynikOk}, []int64{32}},
		{"bez nagłówka = transfer na żądanie", kawalkiPliku("", "-", adresKawalkowTestu, 2),
			[]string{transfery.WynikOk, transfery.WynikOk}, []int64{16, 16}},
		{"inny użytkownik z tym samym id = osobny transfer", append(
			kawalkiPliku("", idPobraniaTestu, adresKawalkowTestu, 2),
			kawalkiPliku("admin", idPobraniaTestu, adresKawalkowTestu, 2)...),
			[]string{transfery.WynikOk, transfery.WynikOk}, []int64{32, 32}},
		{"inny plik z tym samym id = osobny transfer", append(
			kawalkiPliku("", idPobraniaTestu, adresKawalkowTestu, 2),
			kawalkiPliku("", idPobraniaTestu, "/api/pobierz?udzial=Wspolne&sciezka=/drugi.bin", 2)...),
			[]string{transfery.WynikOk, transfery.WynikOk}, []int64{32, 32}},
	}
	for _, p := range przypadki {
		t.Run(p.nazwa, func(t *testing.T) {
			sr := noweSrodowisko(t, true)
			nowyZegar().ustawW(sr.s)
			sr.plik("Wspolne", "film.bin", trescKawalkowTestu)
			sr.plik("Wspolne", "drugi.bin", trescKawalkowTestu)
			tokeny := map[string]string{"jan": sr.token("jan"), "admin": sr.token("admin")}
			var wg sync.WaitGroup
			kody := make([]int, len(p.kawalki))
			for i, k := range p.kawalki {
				wg.Go(func() { kody[i] = sr.pobierzKawalekTestu(k, tokeny[k.login]).Code })
			}
			wg.Wait()
			for i, kod := range kody {
				if kod != nethttp.StatusPartialContent {
					t.Fatalf("kawałek %d: kod %d", i, kod)
				}
			}
			sprawdzZakonczonePobrania(t, sr, p.wyniki, p.przeslano)
		})
	}
}

// kawalkiPliku: n kawałków pliku testowego (32 bajty).
func kawalkiPliku(login, id, adres string, n int) []kawalekTestu {
	if login == "" {
		login = "jan"
	}
	z := []kawalekTestu{}
	for _, zakres := range kawalki(n, len(trescKawalkowTestu)) {
		z = append(z, kawalekTestu{login: login, id: id, adres: adres, zakres: zakres})
	}
	return z
}

// sprawdzZakonczonePobrania: wyniki i bajty z callbacku naKoniec (bez kolejności), rozmiar = cały plik
// przy pobraniu kawałkami, brak własnych wpisów dziennika z HTTP i brak aktywnych.
func sprawdzZakonczonePobrania(t *testing.T, sr *srodowisko, wyniki []string, przeslano []int64) {
	t.Helper()
	stany, got := sr.koniec.kopia()
	if len(got) != len(wyniki) {
		t.Fatalf("zakończonych %d (%v), chcę %d", len(got), got, len(wyniki))
	}
	chce := map[string]int{}
	for i := range wyniki {
		chce[fmt.Sprintf("%s/%d", wyniki[i], przeslano[i])]++
	}
	for i, s := range stany {
		chce[fmt.Sprintf("%s/%d", got[i], s.Przeslano)]--
		if s.Kierunek != transfery.KierunekPobranie || s.Udzial != "Wspolne" {
			t.Fatalf("stan %+v", s)
		}
	}
	for k, n := range chce {
		if n != 0 {
			t.Fatalf("wyniki %v %+v, brak zgodności przy %s", got, stany, k)
		}
	}
	for _, w := range sr.dziennik.kopia() {
		if w.Rodzaj == dziennik.RodzajPobranie {
			t.Fatalf("HTTP zapisał własny wpis pobrania: %+v", w)
		}
	}
	if a := sr.rejestr.Aktywne(""); len(a) != 0 {
		t.Fatalf("zostały aktywne: %+v", a)
	}
}

// krokPobrania: kawałek (zakres "" = bez żądania), przesunięcie zegara przed nim, takt sprzątacza po nim.
type krokPobrania struct {
	przed   time.Duration
	zakres  string
	id      string
	kod     int
	aktywne int
	takt    bool
}

func TestPobieranieKawalkamiPorzuconeIZleId(t *testing.T) {
	bezczynnosc := konfiguracja.CzasBezczynnosciPobraniaKawalkami
	przypadki := []struct {
		nazwa     string
		kroki     []krokPobrania
		wyniki    []string
		przeslano []int64
	}{
		{"porzucone, sprzątanie tykaczem", []krokPobrania{
			{zakres: "0-9", kod: 206, aktywne: 1},
			{przed: bezczynnosc, takt: true},
		}, []string{transfery.WynikPrzerwane}, []int64{10}},
		{"porzucone, sprzątanie przy następnym żądaniu", []krokPobrania{
			{zakres: "0-9", kod: 206, aktywne: 1},
			{przed: bezczynnosc, zakres: "0-31", id: "Inne_pobranie_000001", kod: 206},
		}, []string{transfery.WynikPrzerwane, transfery.WynikOk}, []int64{10, 32}},
		{"przerwa krótsza niż bezczynność nie kończy", []krokPobrania{
			{zakres: "0-9", kod: 206, aktywne: 1},
			{przed: bezczynnosc - time.Second, zakres: "10-31", kod: 206},
		}, []string{transfery.WynikOk}, []int64{32}},
		{"kawałek 416 nie zakłada transferu", []krokPobrania{
			{zakres: "100-200", kod: 416},
			{przed: bezczynnosc, takt: false, zakres: "0-31", id: "Inne_pobranie_000001", kod: 206},
		}, []string{transfery.WynikOk}, []int64{32}},
		{"za krótkie id = 400", []krokPobrania{{zakres: "0-9", id: "krotkie", kod: 400}}, nil, nil},
		{"za długie id = 400", []krokPobrania{{zakres: "0-9", id: strings.Repeat("a", 65), kod: 400}}, nil, nil},
		{"niedozwolony znak = 400", []krokPobrania{{zakres: "0-9", id: "abcdefgh.ijklmnop", kod: 400}}, nil, nil},
	}
	for _, p := range przypadki {
		t.Run(p.nazwa, func(t *testing.T) {
			sr := noweSrodowisko(t, true)
			zegar := nowyZegar().ustawW(sr.s)
			sr.plik("Wspolne", "film.bin", trescKawalkowTestu)
			token := sr.token("jan")
			zdarzenia, wypisz := sr.rejestr.Sluchaj("")
			defer wypisz()
			for i, k := range p.kroki {
				zegar.przesun(k.przed)
				if k.takt {
					sr.tykacz.kanal(konfiguracja.OkresSprzataniaPobranKawalkami) <- zegar.teraz()
					czekajNaKoniec(t, zdarzenia)
					continue
				}
				id := k.id
				if id == "" {
					id = idPobraniaTestu
				}
				w := sr.pobierzKawalekTestu(kawalekTestu{id: id, adres: adresKawalkowTestu, zakres: k.zakres}, token)
				if w.Code != k.kod {
					t.Fatalf("krok %d: kod %d: %s", i, w.Code, w.Body)
				}
				if a := sr.rejestr.Aktywne("jan"); len(a) != k.aktywne {
					t.Fatalf("krok %d: aktywne %d, chcę %d", i, len(a), k.aktywne)
				} else if k.aktywne == 1 && a[0].Rozmiar != int64(len(trescKawalkowTestu)) {
					t.Fatalf("krok %d: rozmiar %d, chcę cały plik", i, a[0].Rozmiar)
				}
			}
			sprawdzZakonczonePobrania(t, sr, p.wyniki, p.przeslano)
		})
	}
}

func TestPobieranieKawalkamiLimitNaKonto(t *testing.T) {
	sr := noweSrodowisko(t, true)
	nowyZegar().ustawW(sr.s)
	sr.plik("Wspolne", "film.bin", trescKawalkowTestu)
	jan, admin := sr.token("jan"), sr.token("admin")
	for i := 0; i < konfiguracja.MaksPobranKawalkamiNaUzytkownika; i++ {
		id := fmt.Sprintf("pobranie_%012d", i)
		if w := sr.pobierzKawalekTestu(kawalekTestu{id: id, adres: adresKawalkowTestu, zakres: "0-0"}, jan); w.Code != 206 {
			t.Fatalf("pobranie %d: kod %d", i, w.Code)
		}
	}
	nadmiar := kawalekTestu{id: "pobranie_nadmiarowe", adres: adresKawalkowTestu, zakres: "0-0"}
	if w := sr.pobierzKawalekTestu(nadmiar, jan); w.Code != nethttp.StatusTooManyRequests {
		t.Fatalf("nadmiar: kod %d, chcę 429", w.Code)
	}
	// Kolejny kawałek istniejącego pobrania i inne konto: bez limitu.
	istniejace := kawalekTestu{id: fmt.Sprintf("pobranie_%012d", 0), adres: adresKawalkowTestu, zakres: "1-1"}
	if w := sr.pobierzKawalekTestu(istniejace, jan); w.Code != 206 {
		t.Fatalf("istniejące: kod %d", w.Code)
	}
	if w := sr.pobierzKawalekTestu(nadmiar, admin); w.Code != 206 {
		t.Fatalf("inne konto: kod %d", w.Code)
	}
}

func TestPobieranieKawalkamiBramka(t *testing.T) {
	sr := noweSrodowisko(t, true)
	sr.plik("Tajne", "film.bin", trescKawalkowTestu)
	k := kawalekTestu{id: idPobraniaTestu, adres: "/api/pobierz?udzial=Tajne&sciezka=/film.bin", zakres: "0-9"}
	if w := sr.pobierzKawalekTestu(k, sr.token("jan")); w.Code != nethttp.StatusForbidden {
		t.Fatalf("kod %d, chcę 403", w.Code)
	}
	if n := sr.koniec.ile(); n != 0 || len(sr.rejestr.Aktywne("")) != 0 {
		t.Fatalf("transfer bez prawa: %d", n)
	}
}

// TestPobieranieKawalkamiAdminPrzerywa: kawałki w trakcie wysyłania (prawdziwy serwer, duży plik)
// kończą się błędem, kolejne dostają 409, w dzienniku jeden wynik „przerwane”.
func TestPobieranieKawalkamiAdminPrzerywa(t *testing.T) {
	const rozmiar, n = 64 << 20, 4
	sr := noweSrodowisko(t, true)
	nowyZegar().ustawW(sr.s)
	sr.plik("Wspolne", "film.bin", strings.Repeat("x", rozmiar))
	srv := httptest.NewServer(sr.h)
	token := sr.token("jan")
	zadanieKawalka := func(zakres string) *nethttp.Response {
		r, err := nethttp.NewRequest("GET", srv.URL+adresKawalkowTestu, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Range", "bytes="+zakres)
		r.Header.Set(konfiguracja.NaglowekIdPobrania, idPobraniaTestu)
		r.AddCookie(&nethttp.Cookie{Name: konfiguracja.NazwaCiasteczkaSesji, Value: token})
		odp, err := srv.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return odp
	}
	odpowiedzi := []*nethttp.Response{}
	for _, z := range kawalki(n, rozmiar) {
		odp := zadanieKawalka(z)
		if odp.StatusCode != nethttp.StatusPartialContent {
			t.Fatalf("kod %d", odp.StatusCode)
		}
		odpowiedzi = append(odpowiedzi, odp)
	}
	a := sr.rejestr.Aktywne("jan")
	if len(a) != 1 || !sr.rejestr.Przerwij(a[0].ID) {
		t.Fatalf("aktywne %+v", a)
	}
	for i, odp := range odpowiedzi {
		m, err := io.Copy(io.Discard, odp.Body)
		_ = odp.Body.Close() // celowo: odpowiedź już przeczytana
		if err == nil && m == odp.ContentLength {
			t.Fatalf("kawałek %d wysłany w całości mimo przerwania", i)
		}
	}
	srv.Close() // czeka na zakończenie obsługi wszystkich kawałków
	if odp := zadanieKawalkaPoZamknieciu(sr, token); odp != nethttp.StatusConflict {
		t.Fatalf("kawałek po przerwaniu: kod %d, chcę 409", odp)
	}
	_, wyniki := sr.koniec.kopia()
	if strings.Join(wyniki, ",") != transfery.WynikPrzerwane {
		t.Fatalf("wyniki %v, chcę jeden „przerwane”", wyniki)
	}
}

// zadanieKawalkaPoZamknieciu: kolejny kawałek tego samego pobrania (przez obsługę bez sieci).
func zadanieKawalkaPoZamknieciu(sr *srodowisko, token string) int {
	k := kawalekTestu{id: idPobraniaTestu, adres: adresKawalkowTestu, zakres: "0-9"}
	return sr.pobierzKawalekTestu(k, token).Code
}

func TestPoprawneIdPobrania(t *testing.T) {
	for _, p := range []struct {
		id string
		ok bool
	}{
		{"abcdefghijklmnop", true}, {strings.Repeat("Z", 64), true}, {"a_b-c_d-e_f-0123", true},
		{"abcdefghijklmno", false}, {strings.Repeat("Z", 65), false}, {"abcdefghijklmno!", false},
		{"abcdefgh ijklmnop", false}, {"ąbcdefghijklmnop", false}, {"", false},
	} {
		if got := poprawneIdPobrania(p.id); got != p.ok {
			t.Fatalf("%q: %v", p.id, got)
		}
	}
}
