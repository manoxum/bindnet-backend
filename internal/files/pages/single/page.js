'use strict';
// O que vem do servidor entra por textContent e atributos, nunca como HTML.
if (FILE) {
  const $ = id => document.getElementById(id), scene = $('scene'), LIMIT = 262144;
  // O nome vai no fim do caminho (.../r/<token>/<nome>): se um intermediario perder o
  // Content-Disposition, o browser guarda na mesma com o nome e o tipo originais.
  const at = location.pathname.match(/^(.*\/r\/[A-Za-z0-9_-]+)/), link = at ? `${at[1]}/${encodeURIComponent(FILE.name)}` : location.pathname;
  const url = use => `${link}?${use}=1`;
  for (const a of document.querySelectorAll('[data-save]')) { a.href = url('download'); a.download = FILE.name; }
  if ($('tab')) $('tab').href = url('view');

  let shown = null, round = 0, online = !FILE.live || FILE.online, rev = FILE.rev;
  const put = node => { shown?.remove(); shown = node; if (node) scene.append(node); };
  const make = (tag, more = {}) => Object.assign(document.createElement(tag), { className: 'view' }, more);
  /** O aparelho esta ligado e mesmo assim nao se conseguiu mostrar: descarregar continua a servir. */
  const plain = mine => { if (mine !== round) return; put(null); $('plain').hidden = false; };
  function draw() {
    const mine = ++round, src = `${url('view')}&v=${rev}`;
    document.body.classList.toggle('off', !online); $('away').hidden = online; $('plain').hidden = !online || !!FILE.preview;
    put(null); if (!online || !FILE.preview) return;
    const ready = node => { if (mine === round) put(node); };
    if (FILE.preview === 'pdf') return put(make('iframe', { title: FILE.name, src }));
    if (FILE.preview === 'video' || FILE.preview === 'audio') return put(make(FILE.preview, { controls: true, preload: 'metadata', playsInline: true, onerror: () => plain(mine), src }));
    put(Object.assign(document.createElement('span'), { className: 'wait', role: 'status', ariaLabel: 'A abrir' }));
    if (FILE.preview === 'image') { const image = make('img', { alt: FILE.name, onload: () => ready(image), onerror: () => plain(mine) }); image.src = src; return; }
    fetch(src, { headers: { Range: `bytes=0-${LIMIT - 1}` }, signal: AbortSignal.timeout?.(20000) }).then(answer => { if (!answer.ok) throw 0; return answer.text(); }).then(text => {
      const paper = make('div'); paper.classList.add('paper'); paper.append(Object.assign(document.createElement('pre'), { textContent: text, tabIndex: 0 }));
      if (FILE.bytes > LIMIT) paper.append(Object.assign(document.createElement('p'), { textContent: 'Mostra-se só o início (256 KB).' }));
      ready(paper);
    }).catch(() => plain(mine));
  }

  // So o que vem do aparelho de alguem se pode desligar ou mudar. Enquanto a pagina esta a vista, pergunta-se.
  let asking = false;
  async function ask() {
    if (document.hidden || asking) return;
    asking = true;
    try {
      const state = await (await fetch('?status=1', { cache: 'no-store' })).json();
      if (!state.found) return location.reload();
      const back = state.online !== online, other = state.rev !== rev;
      if (!back && !other) return;
      if (other) { const now = await (await fetch('?list=1', { cache: 'no-store' })).json(); const same = now.files[0]?.n === FILE.bytes; rev = state.rev; FILE.bytes = now.files[0]?.n ?? FILE.bytes; $('about').textContent = now.chips.join(' · '); if (same && !back) return; }
      online = state.online; draw();
    } catch { /* volta a tentar daqui a pouco */ } finally { asking = false; }
  }
  if (FILE.live) { setInterval(ask, 5000); document.addEventListener('visibilitychange', ask); }
  $('again').onclick = () => FILE.live ? ask() : draw();
  draw();
}
