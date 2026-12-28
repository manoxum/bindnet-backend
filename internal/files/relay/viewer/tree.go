package viewer

import "html/template"

// viewerScriptTree: modo arvore. A coluna da esquerda redesenha-se sozinha
// quando a pasta muda, sem tocar no ficheiro que esta aberto ao lado; as pastas
// abertas ficam abertas.
const viewerScriptTree = template.JS(`
var rows={},holder=null,side=null,opened={};
function fileRow(f,label,onPick){var r=el('div','frow'),b=el('button',null),a=el('a','dl','⬇');
 b.appendChild(el('span',null,ICON[f.t]));b.appendChild(el('span','nm',label));b.appendChild(el('span','sz',f.s));b.onclick=function(){onPick(f)};
 a.href=url(f,'download');a.title='Descarregar';a.setAttribute('download','');r.appendChild(b);r.appendChild(a);rows[f.i]=r;return r}
function mark(){Object.keys(rows).forEach(function(k){rows[k].classList.toggle('on',+k===cur)})}
function pick(f){cur=f.i;mark();holder.textContent='';var p=pane(f,pick);p.style.flex='1';holder.appendChild(p)}
function drawSide(filter){
 var top=side.scrollTop;side.textContent='';rows={};
 var items=F.filter(function(f){return !filter||rel(f).toLowerCase().indexOf(filter)>=0});
 if(!items.length)side.appendChild(el('div','none','Nenhum ficheiro encontrado.'));
 else if(filter){items.slice().sort(cmp).forEach(function(f){side.appendChild(fileRow(f,rel(f),pick))})}
 else (function draw(n,into,depth,path){
  Object.keys(n.d).sort().forEach(function(k){var d=document.createElement('details'),s=document.createElement('summary'),kids=el('div','kids'),key=path+k+'/';
   s.textContent='📁 '+k+'  ('+count(n.d[k])+')';d.open=key in opened?opened[key]:depth<1;d.ontoggle=function(){opened[key]=d.open};
   d.appendChild(s);d.appendChild(kids);into.appendChild(d);draw(n.d[k],kids,depth+1,key)});
  n.f.slice().sort(cmp).forEach(function(f){into.appendChild(fileRow(f,base(f),pick))});
 })(root,side,0,'');
 mark();side.scrollTop=top}
function renderTree(filter){
 var split=el('div','split');side=el('div','tree');holder=el('div');holder.style.minHeight='0';holder.style.display='flex';holder.style.flexDirection='column';
 var hint=el('div','pane');hint.style.flex='1';var hb=el('div','pbody');var e=el('div','empty');e.appendChild(el('div','big','👈'));e.appendChild(el('div',null,'Escolha um ficheiro para o ver aqui.'));hb.appendChild(e);hint.appendChild(hb);holder.appendChild(hint);
 split.appendChild(side);split.appendChild(holder);view.appendChild(split);
 drawSide(filter);
 if(cur>=0&&rows[cur])pick(F[cur]);
}
`)
