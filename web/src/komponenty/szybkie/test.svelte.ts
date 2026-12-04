// Test łącza (strona „Test łącza”): opóźnienie (mediana czasu do odpowiedzi GET /api/zdrowie), potem prędkość
// jednego połączenia i 8 połączeń naraz, każda faza 8 s strumieniem GET /api/test-lacza (docs/api.md).
import { adresApi } from '../../api/klient'
import type { PunktCzasu } from '../wykresy/skala'
import { mediana, ocenWynik, predkoscPoRozgrzewce, predkoscZOkna, type Probka, type RodzajOceny } from './logika'
import {
  BAJTY_TESTU, CZAS_FAZY_MS, KROK_TESTU_MS, OKNO_WYKRESU_MS, POLACZENIA_TESTU, PROBY_OPOZNIENIA, PROG_PODOBNE,
  PROG_WIELE_LEPIEJ, ROZGRZEWKA_MS,
} from './stale'

export type EtapTestu = 'gotowy' | 'opoznienie' | 'jedno' | 'wiele' | 'koniec' | 'blad'

/** Komunikat dla odpowiedzi testu, która nie jest strumieniem danych. */
function bladOdpowiedzi(status: number): string {
  if (status === 404) return 'Serwer nie obsługuje testu łącza. Potrzebna nowsza wersja Skrytki.'
  if (status === 401) return 'Sesja wygasła. Zaloguj się ponownie.'
  if (status === 429) return 'Za dużo pomiarów naraz. Spróbuj za chwilę.'
  return `Błąd serwera (${status}).`
}

export class TestLacza {
  etap = $state<EtapTestu>('gotowy')
  opoznienieMs = $state(0)
  jedno = $state(0)
  wiele = $state(0)
  /** Prędkość chwilowa obu faz (B/s) do wykresu na żywo. */
  punkty = $state<PunktCzasu[]>([])
  biezaca = $state(0)
  blad = $state('')
  start = $state(0)
  private kontroler: AbortController | null = null

  get trwa(): boolean {
    return this.etap === 'opoznienie' || this.etap === 'jedno' || this.etap === 'wiele'
  }

  get ocena(): { rodzaj: RodzajOceny; krotnosc: number; tekst: string } {
    return ocenWynik(this.jedno, this.wiele, { wieleLepiej: PROG_WIELE_LEPIEJ, podobne: PROG_PODOBNE })
  }

  przerwij() {
    this.kontroler?.abort()
  }

  async zmierz() {
    if (this.trwa) return
    this.kontroler = new AbortController()
    const sygnal = this.kontroler.signal
    Object.assign(this, { opoznienieMs: 0, jedno: 0, wiele: 0, punkty: [], biezaca: 0, blad: '', start: Date.now() })
    try {
      this.etap = 'opoznienie'
      this.opoznienieMs = await zmierzOpoznienie(sygnal)
      this.etap = 'jedno'
      this.jedno = await this.faza(1, sygnal)
      this.etap = 'wiele'
      this.wiele = await this.faza(POLACZENIA_TESTU, sygnal)
      this.etap = 'koniec'
    } catch (e) {
      this.blad = sygnal.aborted ? 'Pomiar przerwany.' : e instanceof Error ? e.message : 'Nieznany błąd.'
      this.etap = 'blad'
    } finally {
      this.biezaca = 0
      this.kontroler = null
    }
  }

  /** Jedna faza: `n` połączeń przez CZAS_FAZY_MS; wynik B/s bez rozgrzewki. */
  private async faza(n: number, sygnalTestu: AbortSignal): Promise<number> {
    const kontroler = new AbortController()
    const przerwij = () => kontroler.abort()
    sygnalTestu.addEventListener('abort', przerwij, { once: true })
    const licznik = { bajty: 0 }
    const probki: Probka[] = [{ t: performance.now(), bajty: 0 }]
    const zegar = setInterval(() => {
      probki.push({ t: performance.now(), bajty: licznik.bajty })
      this.biezaca = predkoscZOkna(probki, OKNO_WYKRESU_MS)
      this.punkty = [...this.punkty, { t: Date.now(), v: this.biezaca }]
    }, KROK_TESTU_MS)
    const koniec = setTimeout(przerwij, CZAS_FAZY_MS)
    let blad: unknown = null
    const polaczenie = async () => {
      try {
        while (!kontroler.signal.aborted) await strumien(kontroler.signal, licznik)
      } catch (e) {
        if (!kontroler.signal.aborted) {
          blad = e
          kontroler.abort()
        }
      }
    }
    try {
      await Promise.all(Array.from({ length: n }, polaczenie))
    } finally {
      clearInterval(zegar)
      clearTimeout(koniec)
      sygnalTestu.removeEventListener('abort', przerwij)
    }
    if (blad) throw blad
    if (sygnalTestu.aborted) throw new Error('Pomiar przerwany.')
    probki.push({ t: performance.now(), bajty: licznik.bajty })
    return predkoscPoRozgrzewce(probki, ROZGRZEWKA_MS)
  }
}

/** Czyta jeden strumień testu do końca albo do przerwania; bajty dolicza na żywo. */
async function strumien(sygnal: AbortSignal, licznik: { bajty: number }): Promise<void> {
  let odp: Response
  try {
    odp = await fetch(adresApi('/test-lacza', { bajty: BAJTY_TESTU }), { signal: sygnal, cache: 'no-store', credentials: 'same-origin' })
  } catch (e) {
    if (sygnal.aborted) throw e
    throw new Error('Brak połączenia z serwerem.')
  }
  if (!odp.ok) throw new Error(bladOdpowiedzi(odp.status))
  const czytnik = odp.body?.getReader()
  if (!czytnik) throw new Error('Pusta odpowiedź serwera.')
  for (;;) {
    const { done, value } = await czytnik.read()
    if (done) return
    licznik.bajty += value.length
  }
}

/** Mediana czasu do odpowiedzi małego żądania (ms). */
async function zmierzOpoznienie(sygnal: AbortSignal): Promise<number> {
  const czasy: number[] = []
  for (let i = 0; i < PROBY_OPOZNIENIA; i++) {
    const t0 = performance.now()
    try {
      const odp = await fetch(adresApi('/zdrowie'), { signal: sygnal, cache: 'no-store', credentials: 'same-origin' })
      czasy.push(performance.now() - t0)
      await odp.arrayBuffer()
    } catch (e) {
      if (sygnal.aborted) throw e
      throw new Error('Brak połączenia z serwerem.')
    }
  }
  return mediana(czasy)
}
