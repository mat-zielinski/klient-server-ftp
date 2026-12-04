<script lang="ts">
  // Pozycja panelu „Moje pobrania” dla szybkiego pobierania: nazwa, pigułka „Szybkie ×N”, pasek postępu,
  // bajty, średnia prędkość z 3 s, pozostały czas, aktywne połączenia, mini wykres, Anuluj / Zamknij.
  import Ikona from '../wspolne/Ikona.svelte'
  import Pigulka from '../wspolne/Pigulka.svelte'
  import PasekPostepu from '../wspolne/PasekPostepu.svelte'
  import Przycisk from '../wspolne/Przycisk.svelte'
  import MiniWykres from '../pliki/MiniWykres.svelte'
  import { czasTrwania, predkosc, rozmiar } from '../../stan/format'
  import { szybkie, type PobranieSzybkie } from './pobieranie.svelte'

  let { p }: { p: PobranieSzybkie } = $props()

  const WYNIKI = {
    ok: { stan: 'ok', tekst: 'Zakończono' },
    przerwane: { stan: 'ostrz', tekst: 'Anulowano' },
    blad: { stan: 'blad', tekst: 'Błąd' },
  } as const

  const udzial = $derived(p.rozmiar > 0 ? p.przeslano / p.rozmiar : null)
  const stanPaska = $derived(p.wynik ? WYNIKI[p.wynik].stan : 'info')
</script>

<li class="pozycja">
  <div class="wiersz">
    <Ikona nazwa="blyskawica" rozmiar="s" />
    <span class="nazwa skroc" title={p.sciezka}>{p.nazwa}</span>
    <Pigulka stan="info">Szybkie ×{p.polaczenia}</Pigulka>
  </div>
  <PasekPostepu wartosc={p.wynik === 'ok' ? 1 : udzial} stan={stanPaska} etykieta="Postęp szybkiego pobierania" />
  <div class="wiersz dane">
    {#if p.wynik}
      <Pigulka stan={WYNIKI[p.wynik].stan}>{WYNIKI[p.wynik].tekst}</Pigulka>
      <span class="opis skroc" title={p.blad || undefined}>{p.blad || rozmiar(p.przeslano)}</span>
      <span class="odstep"></span>
      {#if p.wynik === 'blad'}
        <Przycisk rodzaj="duch" rozmiar="maly" ikona="zamknij" tytul="Zamknij" onclick={() => szybkie.usun(p)} />
      {/if}
    {:else}
      <span class="opis">{rozmiar(p.przeslano)} z {rozmiar(p.rozmiar)}</span>
      <span class="odstep"></span>
      <span class="mono">{predkosc(p.predkosc)}</span>
      <span class="opis">{p.pozostalo >= 0 ? `zostało ${czasTrwania(p.pozostalo)}` : ''}</span>
    {/if}
  </div>
  {#if !p.wynik}
    <div class="wiersz dane">
      <span class="opis">Połączenia: {p.aktywne} z {p.polaczenia}</span>
      <span class="odstep"></span>
      <Przycisk rodzaj="duch" rozmiar="maly" ikona="zamknij" onclick={() => p.anuluj()}>Anuluj</Przycisk>
    </div>
  {/if}
  <MiniWykres probki={p.historia} />
</li>

<style>
  .pozycja {
    display: flex;
    flex-direction: column;
    gap: var(--odstep-xs);
    padding: var(--odstep-m);
    background: var(--kolor-karta);
    border-radius: var(--promien-kafel);
  }
  .nazwa {
    flex: 1;
    font-weight: var(--czcionka-polgruby);
  }
  .dane {
    font-size: var(--czcionka-maly);
    gap: var(--odstep-s);
  }
  .odstep {
    flex: 1;
  }
</style>
