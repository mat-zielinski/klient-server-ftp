// Czyste funkcje szybkiego pobierania i testu łącza: podział na kawałki, Content-Range, prędkość, ocena wyniku.
// Bez fetch, DOM i zegara (czas jako argument), żeby dało się je sprawdzić skryptem node.

/** Kawałek pliku: bajty od `od` do `do` włącznie (jak w nagłówku Range). */
export interface Kawalek { od: number; do: number }

/** Próbka postępu: czas w ms i łączna liczba bajtów do tej chwili. */
export interface Probka { t: number; bajty: number }

/** Dzieli plik na kawałki po `kawalek` bajtów (ostatni krótszy); pusty plik = brak kawałków. */
export function podzielNaKawalki(rozmiar: number, kawalek: number): Kawalek[] {
  if (!(rozmiar > 0) || !(kawalek > 0)) return []
  const wynik: Kawalek[] = []
  for (let od = 0; od < rozmiar; od += kawalek) wynik.push({ od, do: Math.min(od + kawalek, rozmiar) - 1 })
  return wynik
}

/** Nagłówek Range dla kawałka. */
export function naglowekRange(k: Kawalek): string {
  return `bytes=${k.od}-${k.do}`
}

/** Parsuje `Content-Range: bytes a-b/calosc`; `calosc` = -1 przy „*”; zły format = null. */
export function parsujContentRange(naglowek: string | null): { od: number; do: number; calosc: number } | null {
  const m = /^\s*bytes\s+(\d+)-(\d+)\/(\d+|\*)\s*$/i.exec(naglowek ?? '')
  if (!m) return null
  const od = Number(m[1])
  const doB = Number(m[2])
  const calosc = m[3] === '*' ? -1 : Number(m[3])
  if (doB < od || (calosc >= 0 && doB >= calosc)) return null
  return { od, do: doB, calosc }
}

/** Sprawdza odpowiedź na żądanie kawałka; null = poprawna, inaczej komunikat błędu. */
export function sprawdzOdpowiedz(status: number, contentRange: string | null, k: Kawalek, rozmiar: number): string | null {
  if (status === 200) return 'Serwer odesłał cały plik zamiast kawałka (brak obsługi Range).'
  if (status !== 206) return `Nieoczekiwana odpowiedź serwera (${status}).`
  const z = parsujContentRange(contentRange)
  if (!z) return 'Serwer odesłał kawałek bez poprawnego Content-Range.'
  if (z.od !== k.od || z.do !== k.do) return 'Serwer odesłał inny kawałek niż żądany.'
  if (z.calosc !== rozmiar) return 'Plik zmienił rozmiar na serwerze. Pobierz go ponownie.'
  return null
}

/** Czy błąd HTTP warto ponowić (przeciążenie, chwilowy błąd serwera). */
export function czyPonowic(status: number): boolean {
  return status === 408 || status === 429 || status >= 500
}

/** Narastająca przerwa przed ponowieniem `proba` (od 0): podstawa × (proba + 1). */
export function przerwaPonowienia(proba: number, podstawaMs: number): number {
  return podstawaMs * (Math.max(0, proba) + 1)
}

/** Identyfikator pobrania z losowych bajtów: base64url bez dopełnienia (18 bajtów = 24 znaki). */
export function idZBajtow(bajty: Uint8Array): string {
  let s = ''
  for (const b of bajty) s += String.fromCharCode(b)
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/** Średnia prędkość (B/s) z próbek w oknie `oknoMs` przed ostatnią próbką. */
export function predkoscZOkna(probki: Probka[], oknoMs: number): number {
  if (probki.length < 2) return 0
  const ost = probki[probki.length - 1]
  let pocz = probki[0]
  for (const p of probki) {
    if (ost.t - p.t <= oknoMs) {
      pocz = p
      break
    }
  }
  if (pocz === ost) pocz = probki[probki.length - 2]
  const dt = ost.t - pocz.t
  return dt > 0 ? Math.max(0, ost.bajty - pocz.bajty) / (dt / 1000) : 0
}

/** Pozostały czas w sekundach; nieznany (brak prędkości) = -1. */
export function pozostalyCzas(rozmiar: number, przeslano: number, bps: number): number {
  if (!(bps > 0)) return -1
  return Math.max(0, rozmiar - przeslano) / bps
}

/** Prędkość fazy testu (B/s) z pominięciem rozgrzewki (TCP rozpędza się na dalekiej trasie). */
export function predkoscPoRozgrzewce(probki: Probka[], rozgrzewkaMs: number): number {
  if (probki.length < 2) return 0
  const start = probki[0].t
  const ost = probki[probki.length - 1]
  const pocz = probki.find((p) => p.t - start >= rozgrzewkaMs && p !== ost) ?? probki[0]
  const dt = ost.t - pocz.t
  return dt > 0 ? Math.max(0, ost.bajty - pocz.bajty) / (dt / 1000) : 0
}

/** Mediana liczb; pusta lista = 0. */
export function mediana(liczby: number[]): number {
  if (!liczby.length) return 0
  const s = [...liczby].sort((a, b) => a - b)
  const i = Math.floor(s.length / 2)
  return s.length % 2 ? s[i] : (s[i - 1] + s[i]) / 2
}

export type RodzajOceny = 'wiele' | 'troche' | 'lacze' | 'brak'

/** Ocena testu: czy wiele połączeń pomaga i co poradzić. */
export function ocenWynik(
  jedno: number,
  wiele: number,
  progi: { wieleLepiej: number; podobne: number },
): { rodzaj: RodzajOceny; krotnosc: number; tekst: string } {
  if (!(jedno > 0) || !(wiele > 0)) {
    return { rodzaj: 'brak', krotnosc: 0, tekst: 'Za mało danych do oceny. Powtórz pomiar.' }
  }
  const krotnosc = wiele / jedno
  const x = krotnosc.toLocaleString('pl-PL', { maximumFractionDigits: 1 })
  if (krotnosc >= progi.wieleLepiej) {
    return { rodzaj: 'wiele', krotnosc, tekst: `Użyj szybkiego pobierania (wiele połączeń): u Ciebie daje ok. ${x}× więcej.` }
  }
  if (krotnosc < progi.podobne) {
    return { rodzaj: 'lacze', krotnosc, tekst: 'Ogranicza łącze lub tunel: sprawdź MTU w WireGuard (np. MTU = 1380).' }
  }
  return { rodzaj: 'troche', krotnosc, tekst: `Wiele połączeń daje trochę więcej (ok. ${x}×). Szybkie pobieranie pomoże, ale niewiele.` }
}

/** Tekst wyniku testu do wysłania właścicielowi serwera (prędkości już sformatowane). */
export function tekstWyniku(w: {
  data: string; adres: string; opoznienieMs: number; jedno: string; wiele: string; polaczenia: number; ocena: string
}): string {
  return [
    `Test łącza Skrytki, ${w.data}`,
    `Serwer: ${w.adres}`,
    `Opóźnienie (mediana): ${Math.round(w.opoznienieMs)} ms`,
    `Jedno połączenie: ${w.jedno}`,
    `${w.polaczenia} połączeń naraz: ${w.wiele}`,
    `Ocena: ${w.ocena}`,
  ].join('\n')
}
