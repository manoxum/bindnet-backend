// O que vem do servidor entra por textContent e atributos, nunca como HTML.
if (FILE) {
  const $ = id => document.getElementById(id), scene = $('scene');
  // O nome vai no fim do caminho (.../r/<token>/<nome>): se um intermediario perder o
  // Content-Disposition, o browser guarda na mesma com o nome e o tipo originais.
  const at = location.pathname.match(/^(.*\/r\/[A-Za-z0-9_-]+)/), link = at ? `${at[1]}/${encodeURIComponent(FILE.name)}` : location.pathname;
  const url = use => `${link}?${use}=1`;
  for (const a of document.querySelectorAll('[data-save]')) { a.href = url('download'); a.download = FILE.name; }
  if ($('tab')) $('tab').href = url('view');

  let shown = null, round = 0, online = !FILE.live || FILE.online, rev = FILE.rev;
  const put = node => { shown?.remove(); shown = node; if (node) scene.append(node); };
  /** O aparelho esta ligado e mesmo assim nao se conseguiu mostrar: descarregar continua a servir. */
  const plain = mine => { if (mine !== round) return; put(null); $('plain').hidden = false; };
  function draw() {
    const mine = ++round, src = `${url('view')}&v=${rev}`;
    document.body.classList.toggle('off', !online); $('away').hidden = online; $('plain').hidden = !online || !!FILE.preview;
    put(null); if (!online || !FILE.preview) return;
    sight({ name: FILE.name, bytes: FILE.bytes, preview: FILE.preview, src }, node => { if (mine === round) put(node); }, () => plain(mine));
  }

  // So o que vem do aparelho de alguem se pode desligar ou mudar. Enquanto a pagina esta a vista, pergunta-se.
  let asking = false;
  async function ask() {
    if (document.hidden || asking) return;
    asking = true;
    try {
      const state = await (await fetch('?status=1', { cache: 'no-store' })).json();
      if (!state.found || state.locked) return location.reload();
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

if (document.getElementById('pass')) document.getElementById('pass').onsubmit = async event => {
  event.preventDefault();
  const word = document.getElementById('word'), wrong = document.getElementById('wrong'), open = event.target.querySelector('button');
  // Nao e nenhuma das que se espera: sem rede ou o Bindnet nao respondeu.
  const WHY = { 403: 'A senha não está certa.', 429: 'Demasiadas tentativas. Espere um minuto.' };
  // O endereco sem o nome do ficheiro: o cookie tem de servir a tudo o que e do link.
  const here = location.pathname.replace(/(\/r\/[A-Za-z0-9_-]+)\/.*$/, '$1');
  open.disabled = true;
  const answer = await fetch(`${here}?unlock=1`, { method: 'POST', body: new URLSearchParams({ password: word.value }) }).catch(() => ({}));
  if (answer.ok) return location.reload();
  open.disabled = false; wrong.textContent = WHY[answer.status] ?? 'Não foi possível abrir. Tente outra vez.'; wrong.hidden = false; word.select();
};
