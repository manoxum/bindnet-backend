package viewer

import "html/template"

// viewerScriptLive: estado do dispositivo que partilha e lista em dia. Enquanto
// a pagina esta a vista, pergunta de 5 em 5 segundos; e isso que leva a aba dona
// a voltar a percorrer a pasta. Os ficheiros que nao mudaram mantem-se (o mesmo
// objeto), para o que esta aberto nao recomecar.
const viewerScriptLive = template.JS(`
function setOnline(v){var was=online;online=v;banner.hidden=v;if(was!==v)render()}
var loading=false;
function apply(n){
 var old={},sel=cur>=0?F[cur]:null,shown=lb.hidden?null:sel;
 F.forEach(function(f){old[f.p]=f});
 var next=n.files.map(function(f){var o=old[f.p];if(o&&o.n===f.n){o.i=f.i;o.s=f.s;return o}return f});
 D=n;D.files=F=next;build();
 var chips=document.querySelector('.chips');chips.textContent='';D.chips.forEach(function(c){chips.appendChild(el('span','chip',c))});
 var at=0,m=root;while(at<cwd.length&&m.d[cwd[at]]){m=m.d[cwd[at++]]}cwd=cwd.slice(0,at);
 var same=sel?next.indexOf(sel):-1,again=sel&&same<0?next.filter(function(f){return f.p===sel.p})[0]:null;
 cur=same>=0?same:again?again.i:-1;
 var filter=q.value.trim().toLowerCase();
 if(D.folder&&mode==='tree'&&side&&same>=0){order=F.slice().sort(cmp);drawSide(filter)}else render();
 if(shown&&same<0){if(again)openLb(again);else closeLb()}
}
function refresh(){if(loading)return;loading=true;
 fetch('?list=1',{cache:'no-store'}).then(function(r){if(!r.ok)throw 0;return r.json()}).then(apply).catch(function(){}).then(function(){loading=false})}
function poll(){if(document.hidden)return;fetch('?status=1',{cache:'no-store'}).then(function(r){return r.json()}).then(function(s){setOnline(!!s.online);if(s.found&&s.rev!==D.rev)refresh()}).catch(function(){})}
banner.hidden=online;setInterval(poll,5000);setTimeout(poll,1500);document.addEventListener('visibilitychange',poll);
`)
