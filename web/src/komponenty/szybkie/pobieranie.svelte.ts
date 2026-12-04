// Szybkie pobieranie jednego pliku wieloma równoległymi żądaniami Range (docs/api.md, „Szybkie pobieranie”).
// Zapis przez File System Access API (Chrome, Edge, Opera): kawałki 8 MB trafiają na swoje miejsce w pliku
// w dowolnej kolejności; w pamięci najwyżej tyle kawałków, ile połączeń. Rejestr pobrań czyta panel „Moje pobrania”.
import { adresPobrania } from '../../api/klient'
import type { Wpis } from '../../api/typy'
import { powiadom } from '../../stan/powiadomienia.svelte'
import { ZNIKANIE_ZAKONCZONYCH_MS, DLUGOSC_HISTORII } from '../pliki/stale'
import {
  idZBajtow, naglowekRange, podzielNaKawalki, pozostalyCzas, predkoscZOkna, przerwaPonowienia, czyPonowic,
  sprawdzOdpowiedz, type Kawalek, type Probka,
} from './logika'
import {
  BAJTY_ID_POBRANIA, DOMYSLNE_POLACZENIA, KAWALEK_SZYBKIEGO, KLUCZ_POLACZEN, KROK_PROBKOWANIA_MS,
  NAGLOWEK_ID_POBRANIA, OKNO_PREDKOSCI_MS, PONOWIENIA_KAWALKA, PRZERWA_PONOWIENIA_MS, WYBOR_POLACZEN,
} from './stale'

// File System Access API nie ma jeszcze w lib.dom TypeScriptu.
type OknoZapisu = Window & {
  showSaveFilePicker?: (o?: { suggestedName?: string }) => Promise<FileSystemFileHandle>
}
type UchwytZUsunieciem = FileSystemFileHandle & { remove?: () => Promise<void> }

/** Błąd, po którym kawałek warto pobrać jeszcze raz (sieć, chwilowy błąd serwera, ucięta odpowiedź). */
class BladPonawialny extends Error {}

/** Powód, dla którego szybkie pobieranie jest niedostępne w tej przeglądarce; null = dostępne. */
export function powodNiedostepnosci(): string | null {
  if (typeof (window as OknoZapisu).showSaveFilePicker !== 'function') {
    return window.isSecureContext
      ? 'Twoja przeglądarka nie obsługuje. Użyj Chrome lub Edge.'
      : 'Wymaga połączenia HTTPS (adres strony z https://).'
  }
  return null
}

/** Liczba połączeń z pamięci przeglądarki (domyślnie 6). */
export function liczbaPolaczen(): number {
  const n = Number(localStorage.getItem(KLUCZ_POLACZEN))
  return WYBOR_POLACZEN.includes(n) ? n : DOMYSLNE_POLACZENIA
}

export function ustawLiczbePolaczen(n: number): void {
  if (WYBOR_POLACZEN.includes(n)) localStorage.setItem(KLUCZ_POLACZEN, String(n))
}

/** Jedno szybkie pobranie: stan na żywo dla panelu. */
export class PobranieSzybkie {
  readonly id: string
  readonly nazwa: string
  readonly udzial: string
  readonly sciezka: string
  readonly rozmiar: number
  readonly polaczenia: number
  przeslano = $state(0)
  predkosc = $state(0)
  pozostalo = $state(-1)
  aktywne = $state(0)
  historia = $state<number[]>([])
  wynik = $state<'ok' | 'przerwane' | 'blad' | null>(null)
  blad = $state('')
  /** Przerwane przez użytkownika (odróżnia Anuluj od błędu, bo błąd też przerywa pozostałe połączenia). */
  anulowano = false
  readonly kontroler = new AbortController()
  private probki: Probka[] = []
  private zegar: ReturnType<typeof setInterval> | undefined

  constructor(udzial: string, w: Wpis, polaczenia: number) {
    this.id = idZBajtow(crypto.getRandomValues(new Uint8Array(BAJTY_ID_POBRANIA)))
    this.nazwa = w.nazwa
    this.udzial = udzial
    this.sciezka = w.sciezka
    this.rozmiar = w.rozmiar
    this.polaczenia = polaczenia
    this.probki = [{ t: performance.now(), bajty: 0 }]
    this.zegar = setInterval(() => this.probkuj(), KROK_PROBKOWANIA_MS)
  }

  private probkuj() {
    this.probki.push({ t: performance.now(), bajty: this.przeslano })
    if (this.probki.length > OKNO_PREDKOSCI_MS / KROK_PROBKOWANIA_MS + 2) this.probki.shift()
    this.predkosc = predkoscZOkna(this.probki, OKNO_PREDKOSCI_MS)
    this.pozostalo = pozostalyCzas(this.rozmiar, this.przeslano, this.predkosc)
    this.historia = [...this.historia, this.predkosc].slice(-DLUGOSC_HISTORII)
  }

  anuluj() {
    if (this.wynik) return
    this.anulowano = true
    this.kontroler.abort()
  }

  zakoncz(wynik: 'ok' | 'przerwane' | 'blad', blad = '') {
    clearInterval(this.zegar)
    this.wynik = wynik
    this.blad = blad
    this.aktywne = 0
    this.predkosc = 0
  }
}

class RejestrSzybkich {
  lista = $state<PobranieSzybkie[]>([])

  get trwajace(): PobranieSzybkie[] {
    return this.lista.filter((p) => !p.wynik)
  }

  dodaj(p: PobranieSzybkie) {
    this.lista.push(p)
  }

  usun(p: PobranieSzybkie) {
    this.lista = this.lista.filter((x) => x !== p)
  }

  /** Czy transfer z SSE serwera to ten sam plik co szybkie pobranie z listy (żeby nie pokazywać go dwa razy). */
  zakrywa(udzial: string, sciezka: string): boolean {
    const bez = (s: string) => s.replace(/^\/+|\/+$/g, '')
    return this.lista.some((p) => p.udzial === udzial && bez(p.sciezka) === bez(sciezka))
  }
}

export const szybkie = new RejestrSzybkich()

// ostrzeżenie przy zamykaniu karty w trakcie pobierania (zamknięcie przerywa pobieranie)
addEventListener('beforeunload', (e) => {
  if (szybkie.trwajace.length) e.preventDefault()
})

function czekaj(ms: number, sygnal: AbortSignal): Promise<void> {
  return new Promise((ok, nie) => {
    const t = setTimeout(ok, ms)
    sygnal.addEventListener('abort', () => {
      clearTimeout(t)
      nie(sygnal.reason)
    }, { once: true })
  })
}

/** Jedno żądanie kawałka; postęp przez `naBajty` (bajty liczone na żywo). */
async function pobierzRaz(p: PobranieSzybkie, k: Kawalek, naBajty: (n: number) => void): Promise<Uint8Array<ArrayBuffer>> {
  let odp: Response
  try {
    odp = await fetch(adresPobrania(p.udzial, p.sciezka), {
      headers: { Range: naglowekRange(k), [NAGLOWEK_ID_POBRANIA]: p.id },
      signal: p.kontroler.signal,
      cache: 'no-store',
      credentials: 'same-origin',
    })
  } catch (e) {
    if (p.kontroler.signal.aborted) throw e
    throw new BladPonawialny('Brak połączenia z serwerem.')
  }
  if (odp.status === 401) throw new Error('Sesja wygasła. Zaloguj się ponownie.')
  if (!odp.ok && czyPonowic(odp.status)) throw new BladPonawialny(`Chwilowy błąd serwera (${odp.status}).`)
  const blad = sprawdzOdpowiedz(odp.status, odp.headers.get('Content-Range'), k, p.rozmiar)
  if (blad) throw new Error(blad)
  return czytajCialo(p, odp, k.do - k.od + 1, naBajty)
}

async function czytajCialo(p: PobranieSzybkie, odp: Response, dlugosc: number, naBajty: (n: number) => void) {
  const dane: Uint8Array<ArrayBuffer> = new Uint8Array(dlugosc)
  const czytnik = odp.body?.getReader()
  if (!czytnik) throw new BladPonawialny('Pusta odpowiedź serwera.')
  let poz = 0
  try {
    for (;;) {
      const { done, value } = await czytnik.read()
      if (done) break
      if (poz + value.length > dlugosc) throw new Error('Serwer odesłał więcej danych niż żądano.')
      dane.set(value, poz)
      poz += value.length
      naBajty(value.length)
    }
  } catch (e) {
    if (p.kontroler.signal.aborted || !(e instanceof TypeError)) throw e
    throw new BladPonawialny('Połączenie zerwane w trakcie kawałka.')
  }
  if (poz !== dlugosc) throw new BladPonawialny('Kawałek niepełny (połączenie przerwane).')
  return dane
}

/** Kawałek z ponowieniami (do 4 razy, narastająca przerwa); bajty nieudanej próby odejmowane od postępu. */
async function pobierzKawalek(p: PobranieSzybkie, k: Kawalek): Promise<Uint8Array<ArrayBuffer>> {
  for (let proba = 0; ; proba++) {
    let odebrane = 0
    try {
      return await pobierzRaz(p, k, (n) => {
        odebrane += n
        p.przeslano += n
      })
    } catch (e) {
      p.przeslano -= odebrane
      if (p.kontroler.signal.aborted || !(e instanceof BladPonawialny) || proba >= PONOWIENIA_KAWALKA) throw e
      await czekaj(przerwaPonowienia(proba, PRZERWA_PONOWIENIA_MS), p.kontroler.signal)
    }
  }
}

/** Pracownicy biorą kolejne kawałki z kolejki; pierwszy błąd przerywa pozostałych. */
async function przebieg(p: PobranieSzybkie, zapis: FileSystemWritableFileStream): Promise<number> {
  const kawalki = podzielNaKawalki(p.rozmiar, KAWALEK_SZYBKIEGO)
  let nastepny = 0
  let zapisano = 0
  let pierwszyBlad: unknown = null
  const pracownik = async () => {
    p.aktywne++
    try {
      while (nastepny < kawalki.length && !p.kontroler.signal.aborted) {
        const k = kawalki[nastepny++]
        const dane = await pobierzKawalek(p, k)
        await zapis.write({ type: 'write', position: k.od, data: dane })
        zapisano += dane.length
      }
    } catch (e) {
      if (!pierwszyBlad) pierwszyBlad = e
      p.kontroler.abort()
    } finally {
      p.aktywne--
    }
  }
  const ile = Math.min(p.polaczenia, kawalki.length)
  await Promise.allSettled(Array.from({ length: ile }, pracownik))
  if (pierwszyBlad) throw pierwszyBlad
  return zapisano
}

async function sprzataj(uchwyt: UchwytZUsunieciem, zapis: FileSystemWritableFileStream) {
  try {
    await zapis.abort()
  } catch {
    // celowo: strumień mógł być już zamknięty
  }
  try {
    await uchwyt.remove?.()
  } catch {
    // celowo: pusty plik zostaje, gdy przeglądarka nie pozwala go usunąć
  }
}

async function wybierzPlik(nazwa: string): Promise<FileSystemFileHandle | null> {
  try {
    return (await (window as OknoZapisu).showSaveFilePicker!({ suggestedName: nazwa })) ?? null
  } catch (e) {
    if (!(e instanceof DOMException && e.name === 'AbortError')) powiadom('Nie udało się wybrać miejsca zapisu.', 'blad')
    return null
  }
}

/** Komunikat błędu po polsku (błędy zapisu przeglądarki mają opisy po angielsku). */
function komunikatBledu(e: unknown): string {
  if (e instanceof DOMException) {
    if (e.name === 'QuotaExceededError') return 'Brak miejsca na dysku.'
    return 'Błąd zapisu pliku na dysku.'
  }
  return e instanceof Error ? e.message : 'Nieznany błąd.'
}

/** Szybkie pobranie pliku: wybór miejsca zapisu, potem równoległe kawałki. Wołać prosto z kliknięcia. */
export async function szybkiePobierz(udzial: string, w: Wpis): Promise<void> {
  const powod = powodNiedostepnosci()
  if (powod) {
    powiadom(powod, 'ostrz')
    return
  }
  const uchwyt = await wybierzPlik(w.nazwa)
  if (!uchwyt) return
  let zapis: FileSystemWritableFileStream
  try {
    zapis = await uchwyt.createWritable()
    await zapis.truncate(w.rozmiar)
  } catch {
    powiadom('Nie udało się otworzyć pliku do zapisu.', 'blad')
    return
  }
  const p = new PobranieSzybkie(udzial, w, liczbaPolaczen())
  szybkie.dodaj(p)
  try {
    const zapisano = await przebieg(p, zapis)
    if (zapisano !== p.rozmiar) throw new Error('Pobrano inną liczbę bajtów niż rozmiar pliku.')
    await zapis.close()
    const plik = await uchwyt.getFile().catch(() => null)
    if (plik && plik.size !== p.rozmiar) throw new Error('Zapisany plik ma inny rozmiar niż na serwerze.')
    p.zakoncz('ok')
    setTimeout(() => szybkie.usun(p), ZNIKANIE_ZAKONCZONYCH_MS)
  } catch (e) {
    await sprzataj(uchwyt, zapis)
    if (p.anulowano) {
      p.zakoncz('przerwane')
      setTimeout(() => szybkie.usun(p), ZNIKANIE_ZAKONCZONYCH_MS)
    } else {
      p.zakoncz('blad', komunikatBledu(e))
    }
  }
}
