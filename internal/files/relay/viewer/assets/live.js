// Desenhar a pagina, e mante-la em dia com o que o dono tem.
const still = matchMedia('(prefers-reduced-motion: reduce)');
let stage = { id: '', node: null }, walked = '';
/** O ficheiro aberto fica sempre no mesmo sitio da pagina: redesenhar nao pode recomecar um video. */
function seat() {
  const f = named(V.look), scene = $('#scene'); if (!f || !scene) { stage = { id: '', node: null }; return; }
  if (!SEEN.includes(f.t)) return; const id = `${f.id}\n${f.v}`;
  if (stage.id === id && stage.node) return scene.prepend(stage.node);
  const mine = stage = { id, node: null };
  const at = node => { if (stage !== mine) return; mine.node?.remove(); mine.node = node; $('#scene')?.prepend(node); };
  sight({ name: base(f.p), bytes: f.n, preview: f.t, src: url(f, 'view') + `&v=${f.v}` }, at, () => at(Object.assign(document.createElement('div'), { className: 'plain', textContent: 'Não foi possível mostrar este ficheiro. Descarregue-o para o abrir.' })));
}
const rest = new IntersectionObserver(seen => { if (seen.some(x => x.isIntersecting)) { V.max += 200; paint(); } }, { rootMargin: '600px' });
function paint(fresh = false) {
  const was = document.activeElement, hold = !$('#page').contains(was) ? '' : was.matches('[data-search]') ? '[data-search]' : was.dataset.act ? `[data-act="${was.dataset.act}"]${['p', 'v'].filter(k => was.dataset[k] !== undefined).map(k => `[data-${k}="${CSS.escape(was.dataset[k])}"]`).join('')}` : '', at = was?.selectionStart;
  const top = $('[data-keep]')?.scrollTop ?? paint.top ?? 0, from = $('#page .orb')?.getBoundingClientRect(); paint.top = top;
  $('#page').className = fresh ? 'fresh' : ''; $('#page').innerHTML = page(); seat(); dress();
  const room = $('[data-keep]'); if (room) { room.scrollTop = fresh ? 0 : top; if (fresh) paint.top = 0; }
  const strip = $('.strip [aria-current]'); if (strip) strip.parentElement.scrollLeft = strip.offsetLeft - strip.parentElement.clientWidth / 2 + strip.clientWidth / 2;
  const box = hold && $(hold); if (box) { box.focus({ preventScroll: true }); if (box.matches('input') && at != null) box.setSelectionRange(at, at); }
  rest.disconnect(); if ($('[data-more]')) rest.observe($('[data-more]'));
  fly(from); walk();
}
/** O orbe e um so: ao trocar de maneira de ver, voa da capa para a doca e volta. */
function fly(from) {
  const one = $('#page .orb'), to = one?.getBoundingClientRect(); if (!from || !to || still.matches || Math.abs(from.top - to.top) < 40) return;
  one.style.zIndex = 8; one.animate([{ transform: `translate(${from.left + from.width / 2 - to.left - to.width / 2}px, ${from.top + from.height / 2 - to.top - to.height / 2}px) scale(${from.width / to.width})` }, { transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.3, .8, .3, 1)' }).onfinish = () => { one.style.zIndex = ''; };
}
/** O «voltar» do browser (e do telefone) anda dentro da pasta em vez de sair dela. */
function walk() {
  const now = { mode: V.mode, path: V.path, type: V.type, look: V.look }, mark = JSON.stringify(now); if (mark === walked) return;
  const before = walked && JSON.parse(walked); walked = mark; before && !(before.look && now.look) ? history.pushState(now, '') : history.replaceState(now, '');
}
addEventListener('popstate', e => { if (!e.state) return; stop(); Object.assign(V, e.state, { q: '' }); walked = JSON.stringify(e.state); paint(true); });

let asking = false;
/** Enquanto a pagina esta a vista, pergunta de 5 em 5 s; e isso que leva o aparelho do dono a voltar a ver a pasta. */
async function poll() {
  if (document.hidden || asking) return; asking = true;
  try {
    const state = await (await fetch(`${BASE}?status=1`, { cache: 'no-store' })).json(); if (!state.found || state.locked) return location.reload();
    const turned = state.online !== SHARE.online; let other = false;
    if (state.rev !== SHARE.rev) { const answer = await fetch(`${BASE}?list=1`, { cache: 'no-store' }); if (answer.ok) { SHARE = await answer.json(); take(); other = true; } }
    SHARE.online = state.online; if (!turned && !other) return;
    for (const id of V.sel) if (!BY.has(id)) V.sel.delete(id); if (V.look && !named(V.look)) { stop(); V.look = ''; }
    if (V.path && !out() && !within(V.path).length) V.path = '';
    paint();
  } catch { /* volta a tentar daqui a pouco */ } finally { asking = false; }
}
setInterval(poll, 5000); setTimeout(poll, 1500); document.addEventListener('visibilitychange', poll);
take(); paint(true);
