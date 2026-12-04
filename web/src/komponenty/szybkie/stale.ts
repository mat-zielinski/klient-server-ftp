// Stałe szybkiego pobierania (wiele połączeń Range) i testu łącza (obszar web-szybkie).

const MB = 1024 * 1024

/** Rozmiar jednego kawałka pobieranego jednym żądaniem Range. */
export const KAWALEK_SZYBKIEGO = 8 * MB
/** Od jakiego rozmiaru pliku menu pokazuje szybkie pobieranie. */
export const PROG_SZYBKIEGO = 20 * MB
/** Domyślna liczba równoległych połączeń i wybór do ustawienia. */
export const DOMYSLNE_POLACZENIA = 6
export const WYBOR_POLACZEN = [4, 6, 8, 12]
/** Klucz pamięci przeglądarki dla liczby połączeń. */
export const KLUCZ_POLACZEN = 'skrytka.szybkie.polaczenia'
/** Ile razy ponawiać kawałek po błędzie sieci i podstawa narastającej przerwy (1 s, 2 s, 3 s, 4 s). */
export const PONOWIENIA_KAWALKA = 4
export const PRZERWA_PONOWIENIA_MS = 1000
/** Okno średniej prędkości i krok próbkowania postępu. */
export const OKNO_PREDKOSCI_MS = 3000
export const KROK_PROBKOWANIA_MS = 1000
/** Długość identyfikatora pobrania (znaki base64url; 18 bajtów losowych = 24 znaki). */
export const BAJTY_ID_POBRANIA = 18
/** Nagłówek łączący kawałki w jeden transfer na serwerze (docs/api.md). */
export const NAGLOWEK_ID_POBRANIA = 'X-Pobranie-Id'

/** Test łącza: rozmiar strumienia, czas fazy, liczba połączeń w fazie „wiele”, rozgrzewka pomijana w wyniku. */
export const BAJTY_TESTU = 512 * MB
export const CZAS_FAZY_MS = 8000
export const POLACZENIA_TESTU = 8
export const ROZGRZEWKA_MS = 2000
/** Krok próbki testu i okno prędkości chwilowej na wykresie. */
export const KROK_TESTU_MS = 250
export const OKNO_WYKRESU_MS = 1000
/** Ile małych żądań do pomiaru opóźnienia (wynik: mediana). */
export const PROBY_OPOZNIENIA = 5
/** Próg oceny: ile razy szybciej wiele połączeń, żeby polecić szybkie pobieranie; poniżej progu podobne = tunel. */
export const PROG_WIELE_LEPIEJ = 2
export const PROG_PODOBNE = 1.3
