// As miniaturas. O ficheiro vem do aparelho de quem partilha: so se pedem as imagens a vista, tres de cada vez, e
// ficam reduzidas em memoria, para nao as voltar a pedir quando a pagina se redesenha.
const BASE = location.pathname.replace(/(\/r\/[A-Za-z0-9_-]+).*$/, '$1');
// O nome vai no fim do caminho: se um intermediario perder o Content-Disposition, guarda-se na mesma com o nome certo.
const url = (f, use) => `${BASE}/${encodeURIComponent(base(f.p))}?p=${encodeURIComponent(f.id)}&${use}=1`;
const PIC_MAX = 8 * 1024 * 1024, pics = new Map, waiting = []; let busy = 0;
const pic = (f, big = '') => `<span class="pic ${big}" data-pic="${esc(f.id)}">${ic('image')}</span>`;
const key = at => { const f = named(at.dataset.pic); return f ? `${f.id}\n${f.v}\n${at.matches('.wide') ? 1600 : 480}` : ''; };
const near = new IntersectionObserver(seen => { for (const one of seen) if (one.isIntersecting) { near.unobserve(one.target); ask(one.target); } }, { rootMargin: '300px' });
function put(at, src) { if (!src || at.querySelector('img')) return; const img = new Image; img.alt = ''; img.draggable = false; img.src = src; at.append(img); }
/** Depois de cada desenho: as que ja ca estao entram logo; as outras esperam ate ficarem a vista. */
function dress() { near.disconnect(); for (const at of $$('[data-pic]')) { const k = key(at); if (pics.has(k)) put(at, pics.get(k)); else if (k && named(at.dataset.pic).n <= PIC_MAX) near.observe(at); } }
function ask(at) { const k = key(at); if (!k || pics.has(k)) return put(at, pics.get(k)); if (!waiting.includes(k)) waiting.push(k); pump(); }
function pump() { while (busy < 3 && waiting.length) { busy++; shrink(waiting.pop()).finally(() => { busy--; pump(); }); } }
async function shrink(k) {
  const [id, , wide] = k.split('\n'), f = named(id); if (!f || pics.has(k) || out()) return;
  try {
    const answer = await fetch(url(f, 'view')); if (answer.status === 503) return; if (!answer.ok) throw 0; // desligado: volta a pedir-se depois
    const bitmap = await createImageBitmap(await answer.blob()), part = Math.min(1, wide / Math.max(bitmap.width, bitmap.height)), canvas = document.createElement('canvas');
    canvas.width = Math.max(1, bitmap.width * part); canvas.height = Math.max(1, bitmap.height * part); canvas.getContext('2d').drawImage(bitmap, 0, 0, canvas.width, canvas.height); bitmap.close();
    pics.set(k, URL.createObjectURL(await new Promise((done, no) => canvas.toBlob(blob => blob ? done(blob) : no(), 'image/webp', .82))));
  } catch { pics.set(k, ''); } // fica o desenho do tipo
  for (const at of $$('[data-pic]')) if (key(at) === k) put(at, pics.get(k));
}
