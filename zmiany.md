# Zmiany — Skrytka

Co wnosi i co poprawia każda wersja, od najnowszej. Numer bieżący: `Wersja` w `wewn/konfiguracja/wersja.go`
(stopka interfejsu). Wpis powstaje w tej samej zmianie co podbicie wersji. Piszemy, co widzi użytkownik albo
programista, bez listy plików.

## 0.3 (2026-12-04)

**Nowe**
- Szybkie pobieranie (wiele połączeń): pierwsza pozycja „Pobierz przez…” dla plików od 20 MB w Chrome i Edge.
  Plik ściągany w kawałkach po 8 MB równolegle (4, 6, 8 albo 12 połączeń), z ponawianiem kawałków i Anuluj.
  Na dalekich trasach (np. przez WireGuard za granicę) wielokrotnie szybsze niż jedno połączenie.
- Kawałki jednego pobrania to na Pulpicie i w Dzienniku jedno pobieranie z łączną prędkością.
- Strona „Test łącza”: prędkość jednym i ośmioma połączeniami oraz opóźnienie, z podpowiedzią, co pomoże
  (szybkie pobieranie albo MTU w WireGuard), i wynikiem do skopiowania.
- START.bat sam pobiera Go i Node (z paskiem postępu), buduje i uruchamia program.

**Poprawione**
- Pobieranie jednym połączeniem ok. 12% szybsze (większy bufor wysyłania).
- Vite 8 i wtyczka Svelte 7, nowe akcje GitHub.

## 0.2 (2026-11-28)

**Nowe**
- Ikona aplikacji (sejf ze strzałką pobierania) w `skrytka.exe`, przeglądarce, telefonie i menu Linuksa.
- Ikona w zasobniku przy zegarku: dymek z adresem i prędkością, ikona aktywna przy transferach, menu (Otwórz panel,
  Kopiuj adres dla klientów, Aktywne transfery, Uruchamiaj z Windows, Folder danych, Zakończ).
- Nowe ekrany logowania i kreatora: dwie kolumny jak UniFi, przełącznik Auto / Jasny / Ciemny, hasło z podglądem,
  ostrzeżeniem Caps Lock, siłą hasła i generatorem.
- Kosz: przeglądanie, przywracanie, trwałe usuwanie, opróżnianie; automatyczne usuwanie wpisów starszych niż 30 dni.
- Wgrywanie widoczne w transferach na żywo; link publiczny z hasłem pobiera zwykłym linkiem, z podfolderami i ZIP.
- Instalator i odinstalator dla Linuksa (dane w `/var/lib/skrytka`, ikona i skrót w menu).

**Poprawione**
- FTPS ucinał większe pliki przy zamykaniu kanału danych (klient dostawał kilkadziesiąt KB).
- Pasek narzędzi Plików nie zawija się na drugi rząd; tabele na wąskim ekranie nie gubią nazw.
- Pulpit w trybie VPN nie podaje adresu publicznego jako dostępnego; Dziennik odświeża się sam po pobraniu.
- Logo nie rysowało się (blokada stylów przez CSP).

**Usunięte**
- Logowanie dwuetapowe (2FA), decyzja usera.

## 0.1 (2026-11-27)

**Nowe**
- Serwer plików w jednym pliku (`skrytka.exe`, Linux amd64 i arm64): pobieranie przez przeglądarkę (HTTPS,
  wznawianie, ZIP strumieniem) i FTPS (wymagany TLS, wznawianie), wgrywanie w kawałkach z wznawianiem, kosz, linki
  publiczne (ważność, hasło, limit pobrań, kod QR).
- Menu pod prawym przyciskiem „Pobierz przez…” z wyborem protokołu: przeglądarka, klient FTP (instrukcja, odcisk
  certyfikatu, QR), link bezpośredni, ZIP, link publiczny.
- Transfery na żywo po obu stronach: klient widzi „Moje pobrania” (prędkość, postęp, pozostały czas, mini wykres),
  admin na Pulpicie wszystkie transfery z przerwaniem i wykresem prędkości łącznej.
- Dziennik pobrań z wykresami (godziny/dni, protokoły, najczęściej pobierane, klienci, eksport CSV) i mapą ciepła.
- Monitor serwera: CPU, RAM, dyski, sieć na kartę (w tym WireGuard), połączenia, historia 10 min i 24 h.
- Wygląd jak stacja Programator_Czarek: pasek boczny po lewej, tokeny kolorów stacji, motyw ciemny, jasny i
  automatyczny, paleta poleceń Ctrl+K, skróty, galeria z miniaturami, płynne listy przy dziesiątkach tysięcy plików,
  aplikacja na telefon (PWA).
- Bezpieczeństwo: hasła argon2id, blokada po złych hasłach, lista zalogowanych urządzeń, bramka
  uprawnień przy każdej operacji, ochrona przed wyjściem poza udział (także dowiązania i junction), CSRF, CSP.
- Tryby sieci VPN (WireGuard, LAN) i publiczny (wymuszone HTTPS), certyfikat własny, z pliku albo Let's Encrypt,
  reguła Zapory Windows z Ustawień, kreator pierwszego uruchomienia, usługa Windows i systemd.
- Jakość: strażnik (warstwy, kod Windows/Linux, limity), mutacje blokad, `sprawdz.bat`/`sprawdz.sh`, haki git,
  GitHub Actions (testy Windows i Linux, wydanie z binarkami przy tagu `v*`).
- Plan projektu (Go + Svelte 5, przeglądarka i FTPS, tryb WireGuard albo publiczny, wygląd jak stacja
  Programator_Czarek i UniFi) i podział na sprinty.
- Szkielet warstw `konfiguracja ← rdzen ← magazyn ← uslugi ← http, ftp, siec ← aplikacja ← cmd` z kontraktami
  (`kontrakt.go` w każdym pakiecie), kontrakt API HTTP (`docs/api.md`) i interfejsu (`docs/interfejs.md`).
- Konfiguracja: domyślne porty (HTTP 8080, HTTPS 8443, FTPS 2121, pasywne 50000–50100), tryb VPN domyślnie, zapis
  atomowy plików stanu, stałe obszarów (konta, dziennik, transfery, linki, sieć, rdzeń).
- Go 1.27.4 przenośne w `_go-portable\`, interfejs Svelte 5 + Vite z zaślepką `web/dist/index.html` wkompilowaną
  w `.exe`.
- Dokumenty: `CLAUDE.md`, skill `skrytka`, `README.md`, `INSTALACJA.txt`, instrukcja dla klienta, architektura,
  testy, wydania, lista do zrobienia; `.gitignore` chroniący dane, hasła, certyfikaty i logi przed publicznym repo.
