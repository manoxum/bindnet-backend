// As pecas da pagina.
const d = f => `data-p="${esc(f.id)}"`, LOGO = $('#logo').innerHTML;
const btn = (act, text, icon = '', look = '', extra = '') => `<button type="button" class="btn ${look}" data-act="${act}" ${extra}>${icon && ic(icon)}<span>${text}</span></button>`;
const round = (act, label, icon, look = '', extra = '') => `<button type="button" class="btn round ${look}" data-act="${act}" aria-label="${esc(label)}" title="${esc(label)}" ${extra}>${ic(icon)}</button>`;
const WAVES = '<i></i><i></i><i></i>';
const orb = (act, label, extra = '', look = '') => `<button type="button" class="orb on ${look}" data-act="${act}" aria-label="${esc(label)}" title="${esc(label)}" ${extra}>${WAVES}<span class="disc">${LOGO}</span><span class="badge">${ic('save')}</span></button>`;
const shut = () => `<span class="orb big">${out() ? `<span class="disc">${ic('power')}</span>` : `${WAVES}<span class="disc">${LOGO}</span>`}</span>`.replace('"orb big"', out() ? '"orb big"' : '"orb big on"');
const note = f => `${KIND[f.t][0]} · ${size(f.n)}`;
const face = f => f.t === 'image' ? pic(f, 'face') : `<span class="face c-${group(f)}">${ic(KIND[f.t][1])}</span>`;
const tick = f => `<button type="button" class="tick" role="checkbox" aria-checked="${V.sel.has(f.id)}" data-act="tick" ${d(f)} aria-label="Escolher ${esc(base(f.p))}"><span>${ic('check')}</span></button>`;
const seek = () => `<label class="seek">${ic('search')}<input type="search" data-search value="${esc(V.q)}" placeholder="Procurar" aria-label="Procurar"></label>`;
const sorting = () => `<select data-sort aria-label="Ordenar">${[['name', 'Por nome'], ['type', 'Por tipo'], ['size', 'Maiores']].map(([k, t]) => `<option value="${k}" ${V.sort === k ? 'selected' : ''}>${t}</option>`).join('')}</select>`;
const trail = () => `<nav class="trail" aria-label="Caminho">${[['', SHARE.name], ...V.path.split('/').map((p, i, a) => [a.slice(0, i + 1).join('/'), p])].map(([p, t], i) => `${i ? ic('right') : ''}<button type="button" data-act="into" data-v="${esc(p)}" ${p === V.path ? 'aria-current="page"' : ''}>${esc(t)}</button>`).join('')}</nav>`;
const row = f => `<li class="line ${V.sel.has(f.id) ? 'on' : ''}">${tick(f)}<button type="button" class="what2" data-act="look" ${d(f)}>${face(f)}<span class="text"><b>${esc(base(f.p))}</b><small>${note(f)}${(V.q || V.type) && up(f.p) ? ' · em ' + esc(up(f.p).replaceAll('/', ' › ')) : ''}</small></span></button>${round('bring', `Descarregar ${base(f.p)}`, 'save', 'quiet', d(f))}</li>`;
const pile = ({ p, list }) => { const first = list.find(f => f.t === 'image' && f.n <= PIC_MAX); return `<button type="button" data-act="into" data-v="${esc(p)}"><span class="stack">${first ? pic(first) : ''}${ic('dir')}</span><span class="text"><b>${esc(base(p))}</b><small>${plural(list.length, 'ficheiro', 'ficheiros')}</small></span></button>`; };
const centre = (title, text, extra = '') => `<div class="centre">${shut()}<h1>${title}</h1><p>${text}</p>${extra}</div>`;
const nothing = () => out() ? centre('O dono está desligado', 'Os ficheiros estão no aparelho dele. Esta página volta sozinha quando ele voltar.', btn('retry', 'Tentar agora', 'retry', 'main'))
  : V.q || V.type || V.path ? `<div class="void">${ic('search')}<b>Nada encontrado</b>${btn('leave', 'Voltar ao início')}</div>` : centre('Ainda não há ficheiros', 'Quando o dono puser aqui algum, aparece sozinho.');
const more = list => list.length > V.max ? '<div class="more" data-more></div>' : '';
const chosen = () => [...V.sel].map(named).filter(Boolean);
const chosenText = () => { const list = chosen(); return `<span class="text"><b>${plural(list.length, 'escolhido', 'escolhidos')}</b><small>${size(total(list))}${list.length > 1 ? ' · num .zip' : ''}</small></span>`; };
const pictures = () => wall().filter(f => f.t === 'image');
const showing = () => pictures().length > 1 ? round('slides', V.slides ? 'Parar a apresentação' : 'Apresentar as imagens', V.slides ? 'pause' : 'play', 'quiet') : '';
const dock = (left, middle, right, over = '', rise = '') => `<div class="foot2 ${rise}">${over}<footer class="dock"><div>${left}</div>${middle || '<span></span>'}<div class="acts">${right}</div></footer></div>`;
/** A tira: so os que estao perto do que esta aberto. */
const strip = f => { const list = wall(), at = list.indexOf(f), from = Math.max(0, Math.min(at - 20, list.length - 41)); return list.length < 2 ? '' : `<div class="strip">${list.slice(from, from + 41).map(x => `<button type="button" data-act="look" ${d(x)} aria-label="${esc(base(x.p))}" ${x === f ? 'aria-current="true"' : ''}>${face(x)}</button>`).join('')}</div>`; };
const toast = (text, icon = 'save') => { const one = document.createElement('div'); one.className = 'toast'; one.setAttribute('role', 'status'); one.innerHTML = `${ic(icon)}<span>${esc(text)}</span>`; $('#toasts').replaceChildren(one); setTimeout(() => one.remove(), 2800); };
