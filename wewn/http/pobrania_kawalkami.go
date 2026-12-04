package http

import (
	nethttp "net/http"
	"sync"
	"sync/atomic"
	"time"

	"skrytka/wewn/konfiguracja"
	"skrytka/wewn/rdzen"
	"skrytka/wewn/uslugi/transfery"
)

// Pobieranie kawałkami (docs/api.md, „Szybkie pobieranie”): równoległe żądania Range z tym samym
// nagłówkiem X-Pobranie-Id (ten sam login, udział i ścieżka) to jeden transfer na żywo i jeden wpis
// dziennika (callback naKoniec rejestru).

var errZaDuzoPobran = nowyBlad(nethttp.StatusTooManyRequests,
	"Za dużo równoległych pobrań. Poczekaj, aż skończą się poprzednie.")

var errZleIdPobrania = nowyBlad(nethttp.StatusBadRequest, "Nieprawidłowy identyfikator pobrania.")

// aktywnePobranie: jeden transfer na cały plik pobierany kawałkami. Pola poza wyslano pod pobrania.mu.
type aktywnePobranie struct {
	login string
	// t: transfer; nil, dopóki żaden kawałek nie dostał odpowiedzi 200/206.
	t       transfer
	rozmiar int64
	// wyslano: suma bajtów wszystkich kawałków (wiele gorutyn naraz, tylko atomowo).
	wyslano atomic.Int64
	// ostatnio: start albo koniec ostatniego kawałka; od niego liczona bezczynność.
	ostatnio time.Time
	// wTrakcie: ile kawałków właśnie się wysyła (takiego pobrania sprzątanie nie rusza).
	wTrakcie int
	// zakonczone: transfer zamknięty (przerwany przez administratora); wpis zostaje do sprzątania,
	// żeby kolejne kawałki tego pobrania dostały błąd zamiast nowego transferu.
	zakonczone bool
}

// pobraniaKawalkami: aktywne pobrania wg klucza login+id+udział+ścieżka.
type pobraniaKawalkami struct {
	mu      sync.Mutex
	aktywne map[string]*aktywnePobranie
	// sprzatacz: czy działa gorutyna z tykaczem (tylko gdy są aktywne pobrania).
	sprzatacz bool
}

// kawalekPobrania: jedno żądanie Range należące do pobrania kawałkami.
type kawalekPobrania struct {
	klucz string
	a     *aktywnePobranie
	// rozmiarPliku: rozmiar całego pliku (ustawia wyslijPlik po otwarciu).
	rozmiarPliku int64
	// wynik kawałka (ok | przerwane | blad); "" = kawałek nie wysłał treści (304, 416, błąd przed wysłaniem).
	wynik string
	// przerwanyPrzezAdmina: zapis zwrócił transfery.ErrPrzerwany.
	przerwanyPrzezAdmina bool
}

func kluczPobrania(login, id, udzial, sciezka string) string {
	return login + "\x00" + id + "\x00" + udzial + "\x00" + sciezka
}

// poprawneIdPobrania: 16–64 znaki [A-Za-z0-9_-].
func poprawneIdPobrania(id string) bool {
	if len(id) < konfiguracja.MinDlugoscIdPobrania || len(id) > konfiguracja.MaksDlugoscIdPobrania {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// czyPrzerwany: transfer oznaczony przez Rejestr.Przerwij (atrapy bez tej metody = nie).
func czyPrzerwany(t transfer) bool {
	p, ok := t.(interface{ Przerwany() bool })
	return ok && p.Przerwany()
}

// zacznijKawalekPobrania zwraca kawałek podpięty pod istniejące pobranie albo nowe (limit na konto).
// Pobranie przerwane przez administratora: błąd transfery.ErrPrzerwany (409) do czasu sprzątania.
func (s *serwer) zacznijKawalekPobrania(login, id, udzial, sciezka string) (*kawalekPobrania, error) {
	teraz := s.teraz()
	s.sprzatajPobrania(teraz, false)
	k := kluczPobrania(login, id, udzial, sciezka)
	s.pobrania.mu.Lock()
	defer s.pobrania.mu.Unlock()
	if s.pobrania.aktywne == nil {
		s.pobrania.aktywne = map[string]*aktywnePobranie{}
	}
	a := s.pobrania.aktywne[k]
	if a != nil && !a.zakonczone && a.t != nil && czyPrzerwany(a.t) {
		a.zakonczone = true
		a.t.Zakoncz(transfery.WynikPrzerwane)
	}
	if a != nil && a.zakonczone {
		a.ostatnio = teraz
		return nil, transfery.ErrPrzerwany
	}
	if a == nil {
		if s.pobraniaKonta(login) >= konfiguracja.MaksPobranKawalkamiNaUzytkownika {
			return nil, errZaDuzoPobran
		}
		a = &aktywnePobranie{login: login}
		s.pobrania.aktywne[k] = a
		s.uruchomSprzataczPobran()
	}
	a.wTrakcie++
	a.ostatnio = teraz
	return &kawalekPobrania{klucz: k, a: a}, nil
}

// pobraniaKonta: liczba aktywnych pobrań kawałkami konta (wołający trzyma s.pobrania.mu).
func (s *serwer) pobraniaKonta(login string) int {
	n := 0
	for _, a := range s.pobrania.aktywne {
		if a.login == login {
			n++
		}
	}
	return n
}

// transferKawalka: wspólny transfer pobrania; pierwszy kawałek z odpowiedzią 200/206 go zakłada
// (rozmiar = cały plik).
func (s *serwer) transferKawalka(kw *kawalekPobrania, r *nethttp.Request, udzial, sciezka string) transfer {
	s.pobrania.mu.Lock()
	defer s.pobrania.mu.Unlock()
	a := kw.a
	if a.t == nil {
		a.rozmiar = kw.rozmiarPliku
		a.t = s.transfery.Rozpocznij(transfery.Stan{
			Kto: a.login, IP: adresIP(r), Protokol: protokol(r), Kierunek: transfery.KierunekPobranie,
			Udzial: udzial, Sciezka: sciezka, Rozmiar: kw.rozmiarPliku,
		})
	}
	return a.t
}

// koniecKawalkaPobrania: błąd odczytu kończy pobranie wynikiem „blad”, przerwanie przez administratora
// wynikiem „przerwane” (od razu, jeden wpis); gdy nic się nie wysyła, a suma ≥ rozmiar: „ok”.
func (s *serwer) koniecKawalkaPobrania(kw *kawalekPobrania) {
	s.pobrania.mu.Lock()
	defer s.pobrania.mu.Unlock()
	a := kw.a
	a.wTrakcie--
	a.ostatnio = s.teraz()
	if a.t == nil || a.zakonczone {
		return
	}
	switch {
	case kw.przerwanyPrzezAdmina || czyPrzerwany(a.t):
		a.zakonczone = true
		a.t.Zakoncz(transfery.WynikPrzerwane)
	case kw.wynik == transfery.WynikBlad:
		s.usunPobranie(kw.klucz, a)
		a.t.Zakoncz(transfery.WynikBlad)
	case a.wTrakcie == 0 && a.wyslano.Load() >= a.rozmiar:
		s.usunPobranie(kw.klucz, a)
		a.t.Zakoncz(transfery.WynikOk)
	}
}

// usunPobranie wyjmuje wpis z rejestru, jeśli to wciąż ten sam (wołający trzyma s.pobrania.mu).
func (s *serwer) usunPobranie(k string, a *aktywnePobranie) {
	if s.pobrania.aktywne[k] == a {
		delete(s.pobrania.aktywne, k)
	}
}

// sprzatajPobrania kończy pobrania bez kawałka od CzasBezczynnosciPobraniaKawalkami (ok, gdy wysłano
// całość, inaczej przerwane); zwraca, ile zostało. zSprzatacza: przy zerze gorutyna kończy pracę.
func (s *serwer) sprzatajPobrania(teraz time.Time, zSprzatacza bool) int {
	s.pobrania.mu.Lock()
	defer s.pobrania.mu.Unlock()
	for k, a := range s.pobrania.aktywne {
		if a.wTrakcie > 0 || teraz.Sub(a.ostatnio) < konfiguracja.CzasBezczynnosciPobraniaKawalkami {
			continue
		}
		delete(s.pobrania.aktywne, k)
		if a.t == nil || a.zakonczone {
			continue
		}
		wynik := transfery.WynikPrzerwane
		if a.wyslano.Load() >= a.rozmiar && !czyPrzerwany(a.t) {
			wynik = transfery.WynikOk
		}
		a.t.Zakoncz(wynik)
	}
	n := len(s.pobrania.aktywne)
	if zSprzatacza && n == 0 {
		s.pobrania.sprzatacz = false
	}
	return n
}

// uruchomSprzataczPobran startuje gorutynę z tykaczem, jeśli nie działa (wołający trzyma s.pobrania.mu).
func (s *serwer) uruchomSprzataczPobran() {
	if s.pobrania.sprzatacz {
		return
	}
	s.pobrania.sprzatacz = true
	takty, stop := s.tykacz(konfiguracja.OkresSprzataniaPobranKawalkami)
	go func() {
		defer stop()
		for range takty {
			if s.sprzatajPobrania(s.teraz(), true) == 0 {
				return
			}
		}
	}()
}

// pobierzKawalek: GET /api/pobierz z nagłówkiem X-Pobranie-Id (bramka sprawdzona przez wołającego).
func (s *serwer) pobierzKawalek(w nethttp.ResponseWriter, r *nethttp.Request, u rdzen.Uzytkownik,
	z zadaniePobrania, id string) {
	if !poprawneIdPobrania(id) {
		s.blad(w, r, errZleIdPobrania)
		return
	}
	kw, err := s.zacznijKawalekPobrania(u.Login, id, z.udzial, z.sciezka)
	if err != nil {
		s.blad(w, r, err)
		return
	}
	defer s.koniecKawalkaPobrania(kw)
	z.kawalek = kw
	s.wyslijPlik(w, r, z)
}
