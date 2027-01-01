// O que ha na partilha e o que se esta a ver. Os nomes vem de quem partilha: entram na pagina sempre por esc().
const $ = (q, at = document) => at.querySelector(q), $$ = (q, at = document) => [...at.querySelectorAll(q)];
const esc = text => String(text).replace(/[&<>"'`]/g, c => `&#${c.charCodeAt(0)};`);
const ICONS = { save: '<path d="M12 3v12M7 10l5 5 5-5M4 17v3h16v-3"/>', open: '<path d="M14 4h6v6M20 4l-9 9M18 14v6H4V6h6"/>', power: '<path d="M12 3v9M6.3 6.8a8 8 0 1 0 11.4 0"/>', search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>', back: '<path d="M19 12H5M12 5l-7 7 7 7"/>', fwd: '<path d="M5 12h14M12 5l7 7-7 7"/>', right: '<path d="m9 5 7 7-7 7"/>', close: '<path d="M6 6l12 12M18 6 6 18"/>', check: '<path d="m5 12 5 5 9-10"/>', play: '<path d="m7 4 12 8-12 8z"/>', pause: '<path d="M8 5v14M16 5v14"/>', retry: '<path d="M3 12a9 9 0 1 0 3-6.7M3 4v5h5"/>', info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7h.01"/>',
  rows: '<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>', tiles: '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>', dir: '<path d="M3 19V5h6l2 2h10v12z"/>', image: '<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-4-4L6 21"/>', video: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m10 9 5 3-5 3z"/>', audio: '<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>', doc: '<path d="M14 3H6v18h12V7zM14 3v4h4M9 12h6M9 16h6"/>', app: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M8 14h8"/>' };
const ic = name => `<svg class="ic" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]}</svg>`;

// O tipo de cada ficheiro: o que se diz dele, o desenho e em que mosaico entra. Vem decidido do servidor.
const KIND = { image: ['Imagem', 'image', 'image'], rawimage: ['Imagem', 'image', 'rest'], video: ['Vídeo', 'video', 'video'], rawvideo: ['Vídeo', 'video', 'video'], audio: ['Som', 'audio', 'audio'], rawaudio: ['Som', 'audio', 'audio'], pdf: ['PDF', 'doc', 'doc'], text: ['Texto', 'doc', 'doc'], office: ['Documento', 'doc', 'doc'], zip: ['Arquivo', 'app', 'rest'], app: ['Programa', 'app', 'rest'], '': ['Ficheiro', 'doc', 'rest'] };
const GROUPS = [['image', 'Imagens', 'image'], ['video', 'Vídeos', 'video'], ['audio', 'Sons', 'audio'], ['doc', 'Documentos', 'doc'], ['rest', 'Outros', 'app']];
const SEEN = ['image', 'video', 'audio', 'pdf', 'text'];
const group = f => KIND[f.t][2], base = p => p.slice(p.lastIndexOf('/') + 1), up = p => p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '';
const clean = text => text.replace(/[\u200e\u200f\u202a-\u202e\u2066-\u2069]/g, ''); // nao deixam disfarcar a extensao
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const size = n => { const units = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0; while (n >= 1000 && i < 4) { n /= 1024; i++; } return `${n.toLocaleString('pt', { maximumFractionDigits: i && n < 100 ? 1 : 0 })} ${units[i]}`; };
const total = list => list.reduce((sum, f) => sum + f.n, 0);
const count = list => `${plural(list.length, 'ficheiro', 'ficheiros')}${list.length ? ' · ' + size(total(list)) : ''}`;

// p e o caminho dentro da pasta, para se ver; id e o do servidor, para se pedir.
let FILES = [], BY = new Map();
const PRE = () => SHARE.files.length && SHARE.files.every(f => f.p.startsWith(SHARE.name + '/')) ? SHARE.name + '/' : '';
function take() {
  const old = BY, pre = PRE(); SHARE.pre = pre;
  FILES = SHARE.files.map(f => { const was = old.get(f.p); return was && was.n === f.n ? was : { id: f.p, p: clean(f.p.slice(pre.length)), n: f.n, t: f.t in KIND ? f.t : '', v: SHARE.rev }; });
  BY = new Map(FILES.map(f => [f.id, f]));
}
const V = { mode: 'home', tab: 'kind', path: '', type: '', q: '', sort: 'name', look: '', slides: false, sel: new Set(), from: '', max: 200 };
const out = () => !SHARE.online, files = () => out() ? [] : FILES, named = id => BY.get(id);
const within = path => files().filter(f => f.p.startsWith(path + '/'));
const order = { name: (a, b) => base(a.p).localeCompare(base(b.p), 'pt', { numeric: true }), size: (a, b) => b.n - a.n, type: (a, b) => KIND[a.t][0].localeCompare(KIND[b.t][0], 'pt') || order.name(a, b) };
/** As pastas que estao logo dentro de uma, com o que cada uma tem. */
function folders(path) {
  const found = new Map, from = path ? path.length + 1 : 0;
  for (const f of path ? within(path) : files()) { const cut = f.p.indexOf('/', from); if (cut < 0) continue; const p = f.p.slice(0, cut); if (!found.has(p)) found.set(p, []); found.get(p).push(f); }
  return [...found].map(([p, list]) => ({ p, list })).sort((a, b) => order.name(a, b));
}
const word = () => V.q.trim().toLocaleLowerCase('pt');
/** Os ficheiros que cabem no sitio, no tipo e na procura, tambem dentro das pastas. */
const fits = () => { const q = word(); return files().filter(f => (!V.path || f.p.startsWith(V.path + '/')) && (!V.type || group(f) === V.type) && (!q || base(f.p).toLocaleLowerCase('pt').includes(q))); };
const here = () => (V.q || V.type ? fits() : files().filter(f => up(f.p) === V.path)).sort(order[V.sort]);
/** Os da galeria, pasta a pasta. */
const parts = () => { const by = new Map; for (const f of fits()) { const p = up(f.p); if (!by.has(p)) by.set(p, []); by.get(p).push(f); } return [...by].sort((a, b) => a[0].localeCompare(b[0], 'pt', { numeric: true })).map(([p, list]) => [p, list.sort(order[V.sort])]); };
const mode = () => V.mode === 'home' && V.q ? 'list' : V.mode;
/** Os ficheiros pela ordem em que se veem: e por ela que se anda com as setas. */
const wall = () => mode() === 'gallery' ? parts().flatMap(x => x[1]) : mode() === 'home' ? files() : here();
