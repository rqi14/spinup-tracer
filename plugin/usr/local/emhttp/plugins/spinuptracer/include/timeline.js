/* Shared by the Tools page and the dashboard tile: renders the awake/asleep timeline bars and their details.
 * Plain script, no dependencies. Text taken from the API is only ever inserted with esc() or textContent.
 * Colours come from currentColor and the webGui's own green-text / orange-text / red-text classes, so light and
 * dark themes both work. The styles are injected once so both consumers look the same.
 *
 * Details: hovering a bar, or tapping it on a touch screen, shows a pop-up next to the pointer. Segments and wake
 * ticks are found from the pointer position, not from tiny child elements, so a 1 px segment is still reachable. */
(function(){
var css=
'.stl-row{display:flex;align-items:flex-start;gap:10px;margin:6px 0}'+
'.stl-name{width:70px;flex:none;font-weight:bold;overflow:hidden;text-overflow:ellipsis;line-height:24px}'+
'.stl-wrap{flex:1;min-width:0}'+
'.stl-bar{position:relative;height:22px;border:1px solid rgba(128,128,128,.45);border-radius:3px;overflow:hidden;touch-action:manipulation}'+
'.stl-bar.stl-thin{height:10px}'+
'.stl-seg{position:absolute;top:0;bottom:0;min-width:1px;background:currentColor}'+
'.stl-seg-unknown{color:transparent;background:repeating-linear-gradient(45deg,rgba(128,128,128,.5) 0 3px,transparent 3px 6px)}'+
'.stl-tick{position:absolute;top:0;bottom:0;width:3px;margin-left:-1px;background:currentColor}'+
'.stl-live>*{pointer-events:none}'+
'.stl-cursor{position:absolute;top:0;bottom:0;width:1px;background:currentColor;opacity:.7;pointer-events:none}'+
'.stl-tip{position:fixed;inset:auto;margin:0;z-index:10000;box-sizing:border-box;width:max-content;max-width:min(90vw,420px);padding:8px 12px;border:1px solid #999;border-radius:6px;background:#fff;color:#222;box-shadow:0 4px 16px rgba(0,0,0,.45);font-size:1.2rem;line-height:1.5;word-break:break-word;pointer-events:none}'+
'.stl-tip b{display:block}'+
'.stl-axis{position:relative;height:18px;font-size:.85em}'+
'.stl-axis span{position:absolute;transform:translateX(-50%);white-space:nowrap;opacity:.7}';
if(typeof document!=='undefined'&&document.head&&!document.getElementById('stl-style')){
  var st=document.createElement('style'); st.id='stl-style'; st.textContent=css; document.head.appendChild(st);
}

function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function clip(s,n){s=String(s==null?'':s);return s.length>n?s.slice(0,n-1)+'\u2026':s}
function pad(n){return ('0'+n).slice(-2)}

// Compact duration for labels: 1h05m, 5m07s, 42s.
function dur(s){s=Math.round(s);var h=Math.floor(s/3600),m=Math.floor(s%3600/60);return h?h+'h'+pad(m)+'m':m?m+'m'+pad(s%60)+'s':s+'s'}
// Spoken duration for details: 42s, 5m 07s, 2h 34m 51s, 1d 3h 05m.
function durLong(s){
  s=Math.round(s);
  var d=Math.floor(s/86400),h=Math.floor(s%86400/3600),m=Math.floor(s%3600/60),sec=s%60;
  if(d) return d+'d '+h+'h '+pad(m)+'m';
  if(h) return h+'h '+pad(m)+'m '+pad(sec)+'s';
  if(m) return m+'m '+pad(sec)+'s';
  return sec+'s';
}

var dtf={};
// Unix seconds -> {date:'YYYY-MM-DD', time:'HH:MM:SS'} in the SERVER time zone tz (not the browser's).
function parts(t,tz){
  var f=dtf[tz]||(dtf[tz]=new Intl.DateTimeFormat('en-US',{timeZone:tz,hourCycle:'h23',year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit'}));
  var p={}; f.formatToParts(new Date(t*1000)).forEach(function(x){p[x.type]=x.value});
  return {date:p.year+'-'+p.month+'-'+p.day,time:p.hour+':'+p.minute+':'+p.second};
}
// Short local date and time for lists: MM/DD HH:MM:SS (or HH:MM when short).
function fmt(t,tz,short){
  if(!t) return '-';
  var o={timeZone:tz,hour:'2-digit',minute:'2-digit',hour12:false};
  if(!short){o.month='2-digit';o.day='2-digit';o.second='2-digit'}
  return new Date(t*1000).toLocaleString([],o);
}
// Offset of zone tz from UTC at that moment, in seconds.
function tzOff(sec,tz){
  var p=parts(sec,tz), d=p.date.split('-'), h=p.time.split(':');
  return Date.UTC(+d[0],+d[1]-1,+d[2],+h[0],+h[1],+h[2])/1000-Math.floor(sec);
}
// Unix seconds of the most recent midnight in tz.
function dayStart(now,tz){var off=tzOff(now,tz);return Math.floor((now+off)/86400)*86400-off}

var LABEL={asleep:'Asleep',awake:'Awake',unknown:'Not observed'};
// "2026-12-19 14:05:12 \u2192 16:40:03": the end carries its date only when it is on another day than the start.
function rangeText(t0,t1,tz){
  var a=parts(t0,tz), b=parts(t1,tz);
  return a.date+' '+a.time+' \u2192 '+(b.date!==a.date?b.date+' ':'')+b.time;
}
// Details as lines: the first is the heading of the pop-up.
function segLines(g,tz){return [(LABEL[g.state]||g.state)+' \u00b7 '+durLong(g.t1-g.t0),rangeText(g.t0,g.t1,tz)]}
function tickLines(w,tz){var p=parts(w.t,tz);return ['Wake-up',p.date+' '+p.time].concat(w.summary?[clip(w.summary,160)]:[])}

// How busy the disk was at time t: 0..100, or -1 when that is not known.
function busyAt(b,t){var v=b&&t>=b.from?b.pct[Math.floor((t-b.from)/b.step)]:-1;return v==null?-1:v}
// Whether awake parts are shaded by use; remembered in this browser. The dashboard tile has a setting instead.
function shade(on){
  try{
    if(on!==undefined) localStorage.setItem('spinuptracer.shade',on?'1':'0');
    return localStorage.getItem('spinuptracer.shade')!=='0';
  }catch(e){return on!==false}
}
// The busier, the stronger the colour: a mask over an awake segment, blending from one value to the next.
// Not known = full colour. A bar gets at most about 300 values, more would be narrower than a pixel.
function busyMask(b,g,span){
  if(!b) return '';
  var k=Math.max(1,Math.ceil(span/b.step/300)), w=k*b.step, out=[], last=null, held=null;
  for(var t=Math.floor(g.t0/w)*w;t<g.t1;t+=w){
    var sum=0,n=0;
    for(var j=0;j<k;j++){var v=busyAt(b,t+j*b.step+1); if(v>=0){sum+=v;n++}}
    var a=n?(.25+.75*Math.sqrt(sum/n/100)).toFixed(2):'1.00', p='rgba(0,0,0,'+a+') '+((Math.min(Math.max(t+w/2,g.t0),g.t1)-g.t0)/(g.t1-g.t0)*100).toFixed(2)+'%';
    if(a===last){held=p;continue}
    if(held){out.push(held);held=null}
    out.push(p); last=a;
  }
  if(held) out.push(held);
  if(!out.length) return '';
  if(out.length<2) out.push(out[0]);
  var m='linear-gradient(to right,'+out.join(',')+')';
  return ';-webkit-mask-image:'+m+';mask-image:'+m;
}

// The bar of one disk: segments and wake ticks positioned in percent of [from,to].
// Children keep a native title as a fallback for when attach() was not called.
// shaded = shade awake parts by use; default: what shade() says.
function barHtml(dk,from,to,tz,thin,name,shaded){
  if(shaded===undefined) shaded=shade();
  var span=to-from;
  if(!(span>0)) return '';
  var segs=(dk.segments||[]).map(function(g){
    var cls=g.state==='asleep'?'green-text':g.state==='awake'?'orange-text':'stl-seg-unknown';
    return '<i class="stl-seg '+cls+'" style="left:'+((g.t0-from)/span*100).toFixed(4)+'%;width:'+((g.t1-g.t0)/span*100).toFixed(4)+'%'+(shaded&&g.state==='awake'?busyMask(dk.busy,g,span):'')+'" title="'+esc(segLines(g,tz).join('\n'))+'"></i>';
  }).join('');
  var ticks=(dk.wakes||[]).map(function(w){
    return '<a class="stl-tick red-text" style="left:'+((w.t-from)/span*100).toFixed(4)+'%" title="'+esc(tickLines(w,tz).join('\n'))+'"></a>';
  }).join('');
  // The empty title keeps the browser from showing the title of the dashboard tile on top of the pop-up.
  return '<div class="stl-wrap" title=""><div class="stl-bar'+(thin?' stl-thin':'')+'" data-disk="'+esc(name||'')+'">'+segs+ticks+'</div></div>';
}
// Time axis with labels at round hours of the server time zone; indent = px of the name column to skip.
function axisHtml(from,to,tz,indent){
  var span=to-from, steps=[3600,7200,10800,21600,43200,86400,172800,345600], step=steps[steps.length-1];
  if(!(span>0)) return '';
  for(var i=0;i<steps.length;i++) if(span/steps[i]<=8){step=steps[i];break}
  var off=tzOff(from,tz), h='';
  for(var t=Math.ceil((from+off)/step)*step-off;t<=to;t+=step){
    var d=new Date((t+off)*1000), hh=d.getUTCHours(), mm=pad(d.getUTCMonth()+1)+'/'+pad(d.getUTCDate());
    var lab=(step>=86400||hh===0)?mm:pad(hh)+':00';
    var x=(t-from)/span*100, edge=x<4?';transform:none':x>96?';transform:translateX(-100%)':'';   // not cut off at the ends
    h+='<span style="left:'+x.toFixed(4)+'%'+edge+'">'+esc(lab)+'</span>';
  }
  return '<div class="stl-axis" style="margin-left:'+(indent||0)+'px">'+h+'</div>';
}
// All rows (name + bar) and the axis, for the Tools page.
function rowsHtml(tl,tz){
  return Object.keys(tl.disks||{}).sort().map(function(n){
    return '<div class="stl-row"><span class="stl-name" title="'+esc(n)+'">'+esc(n)+'</span>'+barHtml(tl.disks[n],tl.from,tl.to,tz,false,n)+'</div>';
  }).join('')+axisHtml(tl.from,tl.to,tz,80);
}

// What is under x (px from the bar's left edge, bar width px wide)? A wake tick within 4 px wins; else the
// segment. A segment narrower than 6 px is widened to 6 px around its centre so it can still be hit, and then
// beats its wide neighbours. Returns {kind:'tick',w}, {kind:'seg',g,i} or null.
function hit(dk,from,to,x,width){
  if(!(width>0)||!(to>from)) return null;
  var px=function(t){return (t-from)/(to-from)*width};
  var best=null,bd=1e9;
  (dk.wakes||[]).forEach(function(w){var d=Math.abs(px(w.t)-x); if(d<=4&&d<bd){bd=d;best=w}});
  if(best) return {kind:'tick',w:best};
  var segs=dk.segments||[], thin=null, td=1e9, wide=null;
  for(var i=0;i<segs.length;i++){
    var x0=px(segs[i].t0), x1=px(segs[i].t1);
    if(x1-x0<6){
      var c=(x0+x1)/2, d=Math.abs(x-c);
      if(d<=3&&d<td){td=d;thin={kind:'seg',g:segs[i],i:i}}
    }else if(x>=x0&&(x<x1||(i===segs.length-1&&x<=x1))) wide=wide||{kind:'seg',g:segs[i],i:i};
  }
  return thin||wide;
}
// t = the time under the pointer; optional.
function hitLines(h,tz,t,busy){
  if(h.kind==='tick') return tickLines(h.w,tz);
  var l=segLines(h.g,tz);
  if(t){
    var p=parts(Math.min(Math.max(t,h.g.t0),h.g.t1),tz), awake=h.g.state==='awake', v=awake?busyAt(busy,t):-1;
    l.push('At '+p.date.slice(5)+' '+p.time.slice(0,5)+(v>=0?': busy '+(v?v+'% of the time':'0%, not used'):awake?': use not recorded':''));
  }
  return l;
}

// Who kept the disk awake at time t; u = answer of /api/holders. The ones using it at that moment come first, then the
// ones whose last use is most recent. The system works for the programs, so it is only named when it is the only one.
function holdLine(u,t){
  if(!u) return 'Kept awake by: \u2026';
  if(u.failed) return 'Kept awake by: could not be read';
  if(u.never) return 'This disk is set to never spin down';
  var l=[];
  (u.users||[]).forEach(function(x){
    for(var i=x.spans.length-1;i>=0;i--){
      var s=x.spans[i];
      if(s[0]<=t&&t<s[1]+u.hold){l.push({who:x.who,rank:x.type==='system'?2:x.type==='unknown'?1:0,ago:Math.max(0,t-s[1])});break}
    }
  });
  if(l.some(function(x){return x.rank<2})) l=l.filter(function(x){return x.rank<2});
  l.sort(function(a,b){return a.rank-b.rank||a.ago-b.ago});
  if(!l.length) return 'Kept awake by: '+(t<u.from+u.hold?'not recorded':'nothing seen');
  return 'Kept awake by: '+l.slice(0,2).map(function(x){return clip(x.who,60)}).join(', ')+(l.length>2?' (+'+(l.length-2)+' more)':'');
}

// ---- interaction
var tip=null;
function tipEl(){
  if(!tip){tip=document.createElement('div');tip.className='stl-tip';tip.setAttribute&&tip.setAttribute('role','tooltip');tip.hidden=true;document.body.appendChild(tip)}
  return tip;
}
var last=null;   // the pointer event behind the pop-up, to fill it in when the answer arrives
function hideTip(){last=null; if(tip) tip.hidden=true}
function showTip(lines,cx,cy){
  var t=tipEl(); t.textContent=''; t.hidden=false;
  lines.forEach(function(s,i){var e=document.createElement(i?'div':'b');e.textContent=s;t.appendChild(e)});
  var w=document.documentElement.clientWidth, h=window.innerHeight;   // without the scroll bar
  t.style.left=Math.max(4,Math.min(cx+12,w-t.offsetWidth-4))+'px';
  t.style.top=(cy+18+t.offsetHeight>h?Math.max(4,cy-t.offsetHeight-12):cy+18)+'px';   // above the pointer near the bottom edge
}
function cursorEl(bar){
  var c=bar.querySelector('.stl-cursor');
  if(!c){c=document.createElement('i');c.className='stl-cursor';bar.appendChild(c)}
  return c;
}
function barData(root,ev){
  var bar=ev.target&&ev.target.closest&&ev.target.closest('.stl-bar');
  if(!bar||!root._stl) return null;
  var dk=(root._stl.tl.disks||{})[bar.getAttribute('data-disk')];
  if(!dk) return null;
  var r=bar.getBoundingClientRect(), x=ev.clientX-r.left;
  var tl=root._stl.tl;
  return {bar:bar,x:x,disk:bar.getAttribute('data-disk'),h:hit(dk,tl.from,tl.to,x,r.width),tz:root._stl.tz,t:tl.from+x/r.width*(tl.to-tl.from),busy:dk.busy};
}
function showDetails(root,ev,d){
  var l=hitLines(d.h,d.tz,d.t,d.busy), s=root._stl;
  if(d.h.kind==='seg'&&d.h.g.state==='awake'&&s.opts.holders) l.push(holdLine(holders(root,d.disk),Math.min(Math.max(d.t,d.h.g.t0),d.h.g.t1)));
  showTip(l,ev.clientX,ev.clientY);
  last=ev;
}
// Asked for when a disk is first pointed at, and again after the timeline was refreshed.
function holders(root,disk){
  var s=root._stl, u=s.users[disk];
  if(!u){
    u=s.users[disk]={};
    s.opts.holders(disk).then(function(r){u.r=r},function(){u.r={failed:true}}).then(function(){
      var ev=last, d=ev&&root._stl===s&&barData(root,ev);
      if(d&&d.h&&d.disk===disk) showDetails(root,ev,d);
    });
  }
  return u.r;
}
function onMove(root,ev){
  if(ev.pointerType==='touch') return;   // touch has no hover; taps are handled by click
  var d=barData(root,ev);
  if(!d||!d.h){hideTip();return}
  cursorEl(d.bar).style.left=Math.round(d.x)+'px';
  cursorEl(d.bar).style.display='block';
  showDetails(root,ev,d);
}
function onOut(root,ev){
  var to=ev.relatedTarget;
  if(to&&to.closest&&to.closest('.stl-bar')) return;
  hideTip();
  root.querySelectorAll&&root.querySelectorAll('.stl-cursor').forEach(function(c){c.style.display='none'});
}
function onClick(root,ev){
  var d=barData(root,ev);
  if(!d||!d.h){hideTip();return}
  if(d.h.kind==='tick'&&root._stl.opts.onWake){hideTip();root._stl.opts.onWake(d.h.w.id);return}
  showDetails(root,ev,d);
}
// Bind the interaction to a container whose innerHTML was produced by rowsHtml/barHtml. Call it again after every
// re-render with the fresh data; the listeners are bound only once. opts.onWake(id) is called when a tick is tapped;
// opts.holders(disk) returns a promise of who kept that disk awake.
function attach(root,tl,tz,opts){
  root._stl={tl:tl,tz:tz,opts:opts||{},users:{}};
  hideTip();
  root.querySelectorAll&&root.querySelectorAll('.stl-bar').forEach(function(b){b.classList.add('stl-live')});
  if(root._stlBound) return;
  root._stlBound=true;
  root.addEventListener('pointermove',function(ev){onMove(root,ev)});
  root.addEventListener('pointerout',function(ev){onOut(root,ev)});
  root.addEventListener('click',function(ev){onClick(root,ev)});
  document.addEventListener('click',function(ev){if(!(ev.target.closest&&ev.target.closest('.stl-bar'))) hideTip()});
  window.addEventListener('scroll',hideTip,{passive:true,capture:true});
  document.addEventListener('keydown',function(ev){if(ev.key==='Escape') hideTip()});
  if(typeof window.addEventListener==='function') window.addEventListener('blur',hideTip);
}

window.SpinupTimeline={shade:shade,esc:esc,dur:dur,durLong:durLong,fmt:fmt,parts:parts,tzOff:tzOff,dayStart:dayStart,rangeText:rangeText,segLines:segLines,tickLines:tickLines,
  hit:hit,hitLines:hitLines,holdLine:holdLine,barHtml:barHtml,axisHtml:axisHtml,rowsHtml:rowsHtml,attach:attach};
})();
