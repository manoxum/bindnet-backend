// Tres maneiras de ver a mesma pasta. O sitio, o tipo, a procura e a escolha mantem-se ao trocar.
const MODES = [['home', 'Início', 'tiles'], ['gallery', 'Galeria', 'image'], ['list', 'Lista', 'rows']];
const modes = () => `<div class="seg modes" role="group" aria-label="Maneira de ver">${MODES.map(([k, t, i]) => `<button type="button" data-act="mode" data-v="${k}" aria-pressed="${mode() === k}" title="${t}" aria-label="${t}">${ic(i)}<span>${t}</span></button>`).join('')}</div>`;
const tile = (act, extra, name, text, icon, tone, list, n) => { const some = list.filter(f => f.t === 'image' && f.n <= PIC_MAX).slice(0, 4), full = some.length > 3;
  return `<button type="button" class="c-${tone} ${full ? 'photo' : ''}" data-act="${act}" ${extra} style="--i:${n}">${full ? `<span class="four">${some.map(f => pic(f)).join('')}</span>` : ic(icon)}<b>${name}</b><small>${text}</small></button>`; };
const byKind = () => GROUPS.map(([k, name, icon], n) => { const list = files().filter(f => group(f) === k); return !list.length ? '' : list.length === 1 ? tile('look', d(list[0]), name, esc(base(list[0].p)), icon, k, list, n) : tile('type', `data-v="${k}"`, name, count(list), icon, k, list, n); }).join('');
const byFolder = all => all.map(({ p, list }, n) => tile('into', `data-v="${esc(p)}"`, esc(base(p)), count(list), 'dir', 'dir', list, Math.min(n, 12))).join('');
function home() {
  const all = folders(''), tab = all.length ? V.tab : 'kind', loose = tab === 'folder' ? files().filter(f => !up(f.p)).sort(order.name) : [];
  return `<div class="home"><header class="cover">${orb('all', 'Descarregar tudo', '', 'great')}<h1>${esc(SHARE.name)}</h1><p>${count(files())}${SHARE.downloads ? ` · ${plural(SHARE.downloads, 'descarga', 'descargas')}` : ''}</p>${btn('all', 'Descarregar tudo', 'save', 'main tall')}</header>
    ${all.length ? `<div class="seg tabs" role="group" aria-label="Arrumar">${[['kind', 'Por tipo', 'tiles'], ['folder', 'Por pasta', 'dir']].map(([k, t, i]) => `<button type="button" data-act="tab" data-v="${k}" aria-pressed="${tab === k}">${ic(i)}<span>${t}</span></button>`).join('')}</div>` : ''}
    <div class="mosaic">${tab === 'kind' ? byKind() : byFolder(all)}</div>${loose.length ? `<ul class="lines">${loose.slice(0, V.max).map(row).join('')}</ul>${more(loose)}` : ''}</div>`;
}
const where = () => V.q ? 'Procura' : V.type ? GROUPS.find(g => g[0] === V.type)[1] : base(V.path) || SHARE.name;
const head = list => `<header>${V.path || V.type || V.q ? round('leave', 'Voltar ao início', 'back', 'quiet') : ''}<div class="text">${V.path ? trail() : ''}<h1>${esc(where())}</h1><p>${count(list)}</p></div>${sorting()}</header>`;
const WIDE = [1.5, 1, 1.25, 1.7, 1.1, 1.4];
const brick = (f, n) => `<li class="brick ${V.sel.has(f.id) ? 'on' : ''}" style="--w:${f.t === 'image' ? WIDE[n % 6] : 1.15}">${tick(f)}${f.t === 'image' ? `<button type="button" data-act="look" ${d(f)} aria-label="${esc(base(f.p))}">${pic(f)}<span class="cap"><b>${esc(base(f.p))}</b><small>${size(f.n)}</small></span></button>` : `<button type="button" class="card c-${group(f)}" data-act="look" ${d(f)}>${ic(KIND[f.t][1])}<b>${esc(base(f.p))}</b><small>${note(f)}</small></button>`}</li>`;
function gallery() {
  const all = parts(), some = all.flatMap(x => x[1]); if (!some.length) return nothing();
  const cover = !V.path && !V.type && !V.q && some.filter(f => f.t === 'image' && f.n <= PIC_MAX).sort((a, b) => b.n - a.n)[0]; let left = V.max;
  return `<div class="gal">${cover ? `<section class="hero">${pic(cover, 'wide')}<div><span class="text"><h1>${esc(SHARE.name)}</h1><span>${count(some)}</span></span>${pictures().length > 1 ? btn('slides', 'Apresentar', 'play') : ''}</div></section>` : head(some)}
    ${all.length > 1 ? `<nav class="jump" aria-label="Pastas">${all.slice(0, 60).map(([p, list], i) => `<button type="button" data-act="goto" data-v="${i}">${esc(base(p) || 'Principais')}<small>${list.length}</small></button>`).join('')}</nav>` : ''}
    ${all.map(([p, list], i) => { if (left <= 0) return ''; const now = list.slice(0, left); left -= now.length;
      return `<section class="part" id="part${i}">${all.length > 1 ? `<header><h2>${esc(p.replaceAll('/', ' › ') || 'Principais')}</h2><small class="text">${count(list)}</small>${p ? round('folder', `Descarregar a pasta ${base(p)}`, 'save', 'quiet', `data-v="${esc(p)}"`) : ''}</header>` : ''}<ul class="wall ${V.sel.size ? 'picking' : ''}">${now.map(brick).join('')}</ul></section>`; }).join('')}${more(some)}</div>`;
}
function listing() {
  const dirs = V.q || V.type ? [] : folders(V.path), flat = here();
  return `<div class="lane">${head(V.q || V.type ? flat : V.path ? within(V.path) : files())}${dirs.length ? `<div class="shelf">${dirs.map(pile).join('')}</div>` : ''}${flat.length ? `<ul class="lines">${flat.slice(0, V.max).map(row).join('')}</ul>${more(flat)}` : dirs.length ? '' : nothing()}</div>`;
}
function opened(f) {
  const many = wall().length > 1, plain = SEEN.includes(f.t) ? '' : `<div class="plain"><span class="tile">${ic(f.t === 'app' ? 'app' : 'doc')}</span>${f.t === 'app' ? '<b>É um programa</b><p>Abra-o só se confia em quem lhe enviou o link.</p>' : '<p>Descarregue para o abrir.</p>'}</div>`;
  return `<div class="scene" id="scene">${plain}${many ? round('step', 'Anterior (←)', 'back', 'side', 'data-v="-1"') + round('step', 'Seguinte (→)', 'fwd', 'side next', 'data-v="1"') : ''}</div>`
    + dock(`${round('shut', 'Voltar (Esc)', 'back', 'quiet')}<span class="text"><b title="${esc(base(f.p))}">${esc(base(f.p))}</b><small>${note(f)}</small></span>`, orb('bring', `Descarregar ${base(f.p)}`, d(f)), `${showing()}${plain ? '' : `<a class="btn wide" href="${esc(url(f, 'view'))}" target="_blank" rel="noopener">${ic('open')}<span>Noutro separador</span></a>`}${btn('bring', 'Descarregar', '', 'main last', d(f))}`, strip(f), 'up');
}
function page() {
  if (!files().length) return `<div class="room">${nothing()}</div>${dock('<b>Bindnet</b>', '', `<small>${out() ? 'À espera do dono' : 'Nada para descarregar'}</small>`)}`;
  const open = named(V.look), now = mode(); if (open) return opened(open);
  const middle = now === 'home' ? '' : V.type || V.q ? orb('these', 'Descarregar os que se veem') : V.path ? orb('folder', `Descarregar ${base(V.path)}`, `data-v="${esc(V.path)}"`) : orb('all', 'Descarregar tudo');
  return `<div class="room" data-keep>${{ home, gallery, list: listing }[now]()}</div>` + (V.sel.size ? dock(`${round('none', 'Largar a escolha (Esc)', 'close', 'quiet')}${chosenText()}`, orb('some', 'Descarregar os escolhidos'), `${btn('every', 'Todos', '', 'quiet wide')}${btn('some', 'Descarregar', '', 'main')}`, '', 'up') : dock(modes(), middle, `${now === 'home' ? '' : showing()}${seek()}`));
}
