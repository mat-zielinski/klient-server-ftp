# Obszar web-szybkie: szybkie pobieranie i test łącza (0.3)

Na dalekiej trasie (np. Polska → UK przez WireGuard) jedno połączenie TCP osiąga ułamek łącza. Interfejs pobiera
wtedy jeden plik wieloma równoległymi żądaniami `Range` i pozwala zmierzyć, czy to pomoże. Kontrakt serwera:
[docs/api.md](../api.md), sekcja „Szybkie pobieranie i test łącza (0.3)”.

## Co robi

1. **Szybkie pobieranie** (`komponenty/szybkie/pobieranie.svelte.ts`): pozycja „Szybkie pobieranie (wiele
   połączeń)” jest pierwsza w podmenu „Pobierz przez…” dla plików od 20 MB (foldery i mniejsze pliki: brak pozycji).
   Działa tylko z File System Access API (`window.showSaveFilePicker`: Chrome, Edge, Opera, tylko HTTPS); w Firefoksie
   i Safari pozycja jest wyszarzona z powodem „Twoja przeglądarka nie obsługuje. Użyj Chrome lub Edge.”, bez HTTPS
   z powodem „Wymaga połączenia HTTPS”.
   - Przebieg: okno wyboru miejsca zapisu (wołane prosto z kliknięcia), `createWritable()`, `truncate(rozmiar)`,
     kolejka kawałków po 8 MB, N pracowników (domyślnie 6; 4 / 6 / 8 / 12 do wyboru na stronie Test łącza, pamiętane
     w `localStorage` pod `skrytka.szybkie.polaczenia`).
   - Każdy kawałek: `GET /api/pobierz?udzial&sciezka` z `Range: bytes=a-b` i `X-Pobranie-Id` (24 znaki base64url
     z 18 losowych bajtów, jeden dla całego pliku). Odpowiedź musi być `206` z `Content-Range` równym żądanemu
     kawałkowi i całości równej rozmiarowi pliku; `200` (brak Range), inny kawałek albo inny rozmiar = błąd bez
     ponawiania. Ciało czytane strumieniem (postęp na żywo) do bufora o długości kawałka.
   - Zapis `writable.write({type: 'write', position, data})` w dowolnej kolejności; pracownik bierze następny
     kawałek dopiero po zapisie, więc w pamięci jest najwyżej N kawałków.
   - Ponowienie kawałka do 4 razy z narastającą przerwą (1, 2, 3, 4 s) po błędzie sieci, uciętej odpowiedzi,
     408, 429 i 5xx; bajty nieudanej próby są odejmowane od postępu. 401 i inne 4xx: błąd od razu.
   - Pierwszy błąd przerywa pozostałe połączenia. Błąd i Anuluj (`AbortController`): `writable.abort()` (przeglądarka
     odrzuca plik tymczasowy) i próba usunięcia pustego pliku (`handle.remove()`, gdy jest).
   - Koniec: suma zapisanych bajtów musi równać się rozmiarowi, potem `writable.close()` i sprawdzenie rozmiaru
     zapisanego pliku (`getFile().size`). SHA-256 nie jest liczone (za wolne w przeglądarce).
   - Zamykanie karty w trakcie pobierania: przeglądarka pyta o potwierdzenie (`beforeunload`).
2. **Panel „Moje pobrania”** (`PozycjaSzybkiego.svelte` w `pliki/MojePobrania.svelte`): osobna pozycja z pigułką
   „Szybkie ×N”, paskiem postępu, bajtami, prędkością (średnia z 3 s, próbka co 1 s), pozostałym czasem, liczbą
   aktywnych połączeń, mini wykresem i przyciskiem Anuluj. Zakończone i anulowane znikają po 6 s, błąd zostaje
   z komunikatem do zamknięcia. Transfer tego samego pliku z SSE serwera (suma kawałków) jest wtedy ukryty, żeby nie
   był pokazany dwa razy; łączna prędkość w nagłówku panelu liczy oba rodzaje.
3. **Strona „Test łącza”** (`strony/TestLacza.svelte`, logika `komponenty/szybkie/test.svelte.ts`), dla każdego
   zalogowanego, w pasku bocznym po Dzienniku (ikona `siec`). Przycisk Zmierz:
   - opóźnienie: 5 × `GET /api/zdrowie` (czas do nagłówków odpowiedzi), wynik = mediana;
   - krok 1: jedno połączenie `GET /api/test-lacza?bajty=536870912` (512 MB) przez 8 s, strumień czytany i liczony,
     przerwany po 8 s (strumień skończony wcześniej = następne żądanie);
   - krok 2: 8 połączeń naraz przez 8 s;
   - wynik fazy: średnia po pominięciu pierwszych 2 s (rozgrzewka TCP);
   - kafle: jedno połączenie, 8 połączeń, opóźnienie, prędkość chwilowa; wykres prędkości na żywo
     (`wykresy/WykresLiniowy`, próbka co 250 ms, okno 1 s, oś czasu w sekundach od startu);
   - ocena: 8 połączeń ≥ 2× jedno → „Użyj szybkiego pobierania (wiele połączeń): u Ciebie daje ok. X× więcej.”;
     poniżej 1,3× → „Ogranicza łącze lub tunel: sprawdź MTU w WireGuard (np. MTU = 1380).”; pomiędzy → „trochę więcej”;
   - „Kopiuj wynik”: tekst z datą, adresem serwera, opóźnieniem, obiema prędkościami i oceną do wysłania
     właścicielowi; Przerwij w trakcie; wyjście ze strony przerywa pomiar;
   - błędy: 404 = „Serwer nie obsługuje testu łącza”, 429 = za dużo pomiarów naraz, 401 = sesja wygasła.
   - Karta „Szybkie pobieranie”: wybór liczby połączeń (4 / 6 / 8 / 12) i powód, gdy przeglądarka nie obsługuje.

## Pliki

`web/src/komponenty/szybkie/`: `stale.ts` (wszystkie liczby obszaru), `logika.ts` (czyste funkcje: podział na
kawałki, `Range` i `Content-Range`, sprawdzenie odpowiedzi, ponowienia, identyfikator, prędkość z okna, prędkość po
rozgrzewce, pozostały czas, mediana, ocena, tekst wyniku), `pobieranie.svelte.ts` (przebieg i rejestr `szybkie`),
`test.svelte.ts` (klasa `TestLacza`), `PozycjaSzybkiego.svelte`; `web/src/strony/TestLacza.svelte`. Dopisane:
pozycja w `pliki/menu.ts` (`AkcjeMenu.szybkie`), wywołanie w `pliki/AkcjePlikow.svelte`, pozycje w
`pliki/MojePobrania.svelte`, wpis `test-lacza` w rejestrze `STRONY` w `App.svelte`.

## Stałe (`komponenty/szybkie/stale.ts`)

Kawałek 8 MB, próg pozycji w menu 20 MB, połączenia domyślnie 6 (wybór 4 / 6 / 8 / 12), 4 ponowienia z przerwą
1 s × numer próby, średnia prędkości z 3 s (próbka co 1 s), identyfikator 18 bajtów; test: 512 MB na żądanie,
faza 8 s, 8 połączeń, rozgrzewka 2 s, próbka 250 ms, okno wykresu 1 s, 5 prób opóźnienia, progi oceny 2× i 1,3×.

## Sprawdzenie

Bez testów jednostkowych w projekcie (interfejs). Czyste funkcje z `logika.ts` sprawdzone skryptem node
(17 przypadków: podział z krótszym ostatnim kawałkiem, złe nagłówki `Content-Range`, 200 zamiast 206, inny kawałek,
inny rozmiar, długość i alfabet identyfikatora, okno prędkości, rozgrzewka, mediana, progi oceny).
`npm run build`, `npm run straznik`, `svelte-check`: 0 błędów.

## Czego nie zrobiono

1. Nie sprawdzone na żywo: serwer z `X-Pobranie-Id` i `/api/test-lacza` robi równolegle inny agent; przebieg
   pobierania i testu nie był uruchomiony w przeglądarce ani przez WireGuard.
2. Firefox i Safari nie mają `showSaveFilePicker`; zapasowego zapisu przez Blob w pamięci celowo nie ma (pliki
   wielogigabajtowe).
3. Szybkie pobranie trwa także po wyjściu ze strony Pliki (rejestr jest wspólny), ale panel z postępem jest tylko na
   stronie Pliki. Przeładowanie lub zamknięcie karty przerywa pobranie (bez wznawiania).
