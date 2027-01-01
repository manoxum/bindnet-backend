// O que cada botao faz.
function bring(list, name) {
  if (out()) return toast('O dono está desligado', 'info'); if (!list.length) return;
  if (list.length === 1) { save(url(list[0], 'download'), base(list[0].p)); return toast(`A descarregar «${base(list[0].p)}»`); }
  if (list.length === FILES.length) save(`${BASE}/${encodeURIComponent(SHARE.name)}.zip?download=1`, `${SHARE.name}.zip`); else post('p', list.map(f => f.id));
  toast(`A descarregar «${name}.zip» · ${count(list)}`);
}
function save(href, name) { const a = Object.assign(document.createElement('a'), { href, download: name }); document.body.append(a); a.click(); a.remove(); }
/** Os escolhidos vao num formulario: sao demasiados para caberem num endereco. */
function post(field, values) { const form = $('#pick'); form.action = BASE; form.replaceChildren(...values.map(value => Object.assign(document.createElement('input'), { type: 'hidden', name: field, value }))); form.submit(); form.replaceChildren(); }
// Um .zip nao enche a moldura; o que la aparecer e a explicacao de nao ter vindo.
$('[name=save]').onload = e => { if (e.target.contentDocument?.body?.textContent.trim()) { toast('Não foi possível descarregar. Tente outra vez.', 'info'); poll(); } };
let show = 0; const stop = () => { clearInterval(show); V.slides = false; };
function step(n, only) { const list = only ? pictures() : wall(); if (!list.length) return; const at = list.indexOf(named(V.look)); V.look = list[(at + n + list.length) % list.length].id; paint(); }
const go = (more, drop = true) => { stop(); Object.assign(V, { look: '', max: 200 }, more); if (drop) V.sel.clear(); paint(true); };
const ACT = {
  mode: b => go(b.dataset.v === 'home' ? { mode: 'home', path: '', type: '', q: '' } : { mode: b.dataset.v }, false), leave: () => go({ mode: 'home', path: '', type: '', q: '' }), tab: b => { V.tab = b.dataset.v; paint(true); },
  // Um mosaico leva logo a melhor maneira de ver o que tem: imagens na galeria, o resto na lista.
  type: b => go({ type: b.dataset.v, mode: b.dataset.v === 'image' ? 'gallery' : 'list' }), into: b => { const p = b.dataset.v; go({ path: p, type: '', q: '', mode: V.mode !== 'home' ? V.mode : within(p).some(f => f.t === 'image') ? 'gallery' : 'list' }); },
  look: b => { stop(); V.look = b.dataset.p; paint(); }, shut: () => { stop(); const was = V.look; V.look = ''; paint(); $(`[data-act=look][data-p="${CSS.escape(was)}"]`)?.focus(); }, step: b => { stop(); step(+b.dataset.v); },
  slides: () => { if (V.slides) { stop(); return paint(); } const list = pictures(); if (!list.length) return; if (named(V.look)?.t !== 'image') V.look = list[0].id; V.slides = true; show = setInterval(() => { if (!document.hidden && !$('#scene .wait')) step(1, true); }, 3200); paint(); },
  tick: (b, e) => { const id = b.dataset.p, all = wall().map(f => f.id), on = !V.sel.has(id), [x, y] = [all.indexOf(V.from), all.indexOf(id)].sort((m, n) => m - n); for (const one of e.shiftKey && x >= 0 ? all.slice(x, y + 1) : [id]) on ? V.sel.add(one) : V.sel.delete(one); V.from = id; paint(); },
  every: () => { for (const f of wall()) V.sel.add(f.id); paint(); }, none: () => { V.sel.clear(); paint(); }, some: () => { bring(chosen(), SHARE.name); V.sel.clear(); paint(); },
  all: () => bring(files(), SHARE.name), these: () => bring(fits(), SHARE.name), bring: b => bring([named(b.dataset.p)].filter(Boolean)),
  folder: b => { const list = within(b.dataset.v); if (list.length < 2) return bring(list); post('d', [list[0].id.split('/').slice(0, (SHARE.pre + b.dataset.v).split('/').length).join('/')]); toast(`A descarregar «${base(b.dataset.v)}.zip» · ${count(list)}`); },
  goto: b => { const at = +b.dataset.v; if (!$(`#part${at}`)) { V.max = parts().slice(0, at + 1).reduce((n, x) => n + x[1].length, 200); paint(); } $(`#part${at}`)?.scrollIntoView({ behavior: still.matches ? 'auto' : 'smooth' }); }, retry: () => poll() };
addEventListener('click', e => { const b = e.target.closest('[data-act]'); if (b) ACT[b.dataset.act](b, e); });
addEventListener('input', e => { if (e.target.matches('[data-search]')) { V.q = e.target.value; V.max = 200; V.sel.clear(); paint(); } });
addEventListener('change', e => { if (e.target.matches('[data-sort]')) { V.sort = e.target.value; paint(); } });
addEventListener('keydown', e => {
  if (e.altKey) return; const box = $('[data-search]');
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f' && box) { e.preventDefault(); return box.focus(); }
  if (e.ctrlKey || e.metaKey || e.target.matches?.('select, video, audio')) return;
  if (e.target === box) { if (e.key === 'Escape' && V.q) { V.q = ''; paint(); } return; }
  if (e.key === 'Escape') V.look ? ACT.shut() : V.sel.size ? ACT.none() : V.path ? up(V.path) ? go({ path: up(V.path) }) : ACT.leave() : V.type && ACT.leave();
  if (V.look && (e.key === 'ArrowRight' || e.key === 'ArrowLeft')) { stop(); step(e.key === 'ArrowRight' ? 1 : -1); }
});
