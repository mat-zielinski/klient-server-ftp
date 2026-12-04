<script lang="ts">
  // Test łącza (każdy zalogowany): opóźnienie, prędkość jednego połączenia i 8 połączeń naraz (po 8 s), wykres
  // prędkości na żywo, ocena (czy szybkie pobieranie pomoże, czy ogranicza tunel), Kopiuj wynik, liczba połączeń
  // szybkiego pobierania (pamiętana w przeglądarce). Logika: komponenty/szybkie/test.svelte.ts i logika.ts.
  import { onDestroy } from 'svelte'
  import NaglowekStrony from '../komponenty/NaglowekStrony.svelte'
  import Karta from '../komponenty/wspolne/Karta.svelte'
  import Kafel from '../komponenty/wspolne/Kafel.svelte'
  import Pigulka from '../komponenty/wspolne/Pigulka.svelte'
  import Przycisk from '../komponenty/wspolne/Przycisk.svelte'
  import Pusto from '../komponenty/wspolne/Pusto.svelte'
  import Wybor from '../komponenty/wspolne/Wybor.svelte'
  import WykresLiniowy from '../komponenty/wykresy/WykresLiniowy.svelte'
  import { TestLacza } from '../komponenty/szybkie/test.svelte'
  import { tekstWyniku } from '../komponenty/szybkie/logika'
  import { POLACZENIA_TESTU, WYBOR_POLACZEN, CZAS_FAZY_MS } from '../komponenty/szybkie/stale'
  import { liczbaPolaczen, powodNiedostepnosci, ustawLiczbePolaczen } from '../komponenty/szybkie/pobieranie.svelte'
  import { kopiuj } from '../komponenty/pliki/narzedzia'
  import { predkosc } from '../stan/format'
  import { powiadom } from '../stan/powiadomienia.svelte'

  const test = new TestLacza()
  onDestroy(() => test.przerwij())

  let polaczenia = $state(String(liczbaPolaczen()))
  const powod = powodNiedostepnosci()
  const sekundyFazy = CZAS_FAZY_MS / 1000

  const ETAPY: Record<string, string> = {
    opoznienie: 'Mierzę opóźnienie…',
    jedno: `Jedno połączenie (${sekundyFazy} s)…`,
    wiele: `${POLACZENIA_TESTU} połączeń naraz (${sekundyFazy} s)…`,
  }
  const STAN_OCENY = { wiele: 'ok', troche: 'info', lacze: 'ostrz', brak: 'wyl' } as const

  const ocena = $derived(test.ocena)
  const ms = (v: number) => (v > 0 ? `${Math.round(v)} ms` : '—')
  const mbs = (v: number) => (v > 0 ? predkosc(v) : '—')
  const sekundy = (t: number) => `${Math.max(0, Math.round((t - test.start) / 1000))} s`

  async function kopiujWynik() {
    const tekst = tekstWyniku({
      data: new Date().toLocaleString('pl-PL'),
      adres: location.host,
      opoznienieMs: test.opoznienieMs,
      jedno: mbs(test.jedno),
      wiele: mbs(test.wiele),
      polaczenia: POLACZENIA_TESTU,
      ocena: ocena.tekst,
    })
    const udane = await kopiuj(tekst)
    powiadom(udane ? 'Skopiowano wynik. Wyślij go właścicielowi serwera.' : 'Nie udało się skopiować.', udane ? 'ok' : 'blad')
  }

  function zmienPolaczenia(w: string) {
    ustawLiczbePolaczen(Number(w))
    powiadom(`Szybkie pobieranie użyje ${w} połączeń.`, 'ok')
  }
</script>

<div class="test-lacza">
  <NaglowekStrony tytul="Test łącza" ikona="siec" podtytul="Prędkość pobierania z tego serwera do Ciebie">
    {#snippet akcje()}
      {#if test.trwa}
        <Pigulka stan="info" kropka>{ETAPY[test.etap]}</Pigulka>
        <Przycisk ikona="stop" onclick={() => test.przerwij()}>Przerwij</Przycisk>
      {:else}
        <Przycisk ikona="kopiuj" wylaczony={test.etap !== 'koniec'} onclick={kopiujWynik}>Kopiuj wynik</Przycisk>
        <Przycisk rodzaj="glowny" ikona="predkosc" onclick={() => void test.zmierz()}>Zmierz</Przycisk>
      {/if}
    {/snippet}
  </NaglowekStrony>

  <div class="siatka-kafli">
    <Kafel etykieta="Jedno połączenie" wartosc={mbs(test.jedno)} ikona="pobierz"
      stan={test.jedno > 0 ? 'info' : 'wyl'} opis="Zwykłe pobieranie w przeglądarce" />
    <Kafel etykieta="{POLACZENIA_TESTU} połączeń naraz" wartosc={mbs(test.wiele)} ikona="blyskawica"
      stan={test.wiele > 0 ? 'ok' : 'wyl'} opis="Szybkie pobieranie" />
    <Kafel etykieta="Opóźnienie" wartosc={ms(test.opoznienieMs)} ikona="zegar" opis="Mediana z 5 małych żądań" />
    <Kafel etykieta="Teraz" wartosc={test.trwa ? mbs(test.biezaca) : '—'} ikona="aktywnosc" opis="Prędkość chwilowa" />
  </div>

  {#if test.etap === 'blad'}
    <Karta>
      <Pusto ikona="alert" tytul="Pomiar nie powiódł się" opis={test.blad} />
    </Karta>
  {:else if test.etap === 'koniec'}
    <Karta tytul="Ocena" ikona="zarowka">
      <div class="wiersz ocena">
        <Pigulka stan={STAN_OCENY[ocena.rodzaj]}>{ocena.krotnosc > 0 ? `${ocena.krotnosc.toLocaleString('pl-PL', { maximumFractionDigits: 1 })}×` : '—'}</Pigulka>
        <span>{ocena.tekst}</span>
      </div>
    </Karta>
  {/if}

  <Karta tytul="Prędkość na żywo" ikona="wykres">
    {#if test.punkty.length > 1}
      <WykresLiniowy punkty={test.punkty} formatY={predkosc} formatX={sekundy} formatDymka={sekundy} os="bajty"
        nazwa="Prędkość" barwa="niebieski" />
    {:else}
      <Pusto ikona="wykres" tytul="Brak pomiaru"
        opis="Kliknij Zmierz. Test trwa ok. 20 s: najpierw jedno połączenie, potem {POLACZENIA_TESTU} naraz." />
    {/if}
  </Karta>

  <Karta tytul="Szybkie pobieranie" ikona="blyskawica">
    <div class="ustawienia">
      <Wybor etykieta="Liczba połączeń" bind:value={polaczenia} onchange={zmienPolaczenia}
        opcje={WYBOR_POLACZEN.map((n) => ({ wartosc: String(n), etykieta: `${n} połączeń` }))}
        opis="Pamiętane w tej przeglądarce. Więcej połączeń pomaga na dalekich trasach." />
      <p class="opis">
        Prawy przycisk na pliku od 20 MB, potem „Pobierz przez…” i „Szybkie pobieranie (wiele połączeń)”.
        {#if powod}<strong>{powod}</strong>{/if}
      </p>
    </div>
  </Karta>
</div>

<style>
  .test-lacza {
    display: flex;
    flex-direction: column;
    gap: var(--odstep-l);
  }
  .ocena {
    flex-wrap: wrap;
  }
  .ustawienia {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--odstep-l);
  }
  .ustawienia > :global(.wybor) {
    width: min(var(--uklad-pole-w), 100%);
  }
  .ustawienia .opis {
    flex: 1;
    min-width: min(var(--uklad-pole-w), 100%);
    margin: 0;
  }
</style>
