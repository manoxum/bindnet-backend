// Mostra um ficheiro: put(no) poe-no a vista, e volta a ser chamado quando acaba de abrir;
// fail() se o browser nao o conseguir mostrar. Serve a pagina de um ficheiro e a de uma pasta.
function sight(file, put, fail) {
  const LIMIT = 262144, make = (tag, more = {}) => Object.assign(document.createElement(tag), { className: 'view' }, more);
  if (file.preview === 'pdf') return put(make('iframe', { title: file.name, src: file.src }));
  if (file.preview === 'video' || file.preview === 'audio') return put(make(file.preview, { controls: true, preload: 'metadata', playsInline: true, onerror: fail, src: file.src }));
  put(Object.assign(document.createElement('span'), { className: 'wait', role: 'status', ariaLabel: 'A abrir' }));
  if (file.preview === 'image') { const image = make('img', { alt: file.name, onload: () => put(image), onerror: fail }); image.src = file.src; return; }
  fetch(file.src, { headers: { Range: `bytes=0-${LIMIT - 1}` }, signal: AbortSignal.timeout?.(20000) }).then(answer => { if (!answer.ok) throw 0; return answer.text(); }).then(text => {
    const paper = make('div'); paper.classList.add('paper'); paper.append(Object.assign(document.createElement('pre'), { textContent: text, tabIndex: 0 }));
    if (file.bytes > LIMIT) paper.append(Object.assign(document.createElement('p'), { textContent: 'Mostra-se só o início (256 KB).' }));
    put(paper);
  }).catch(fail);
}
