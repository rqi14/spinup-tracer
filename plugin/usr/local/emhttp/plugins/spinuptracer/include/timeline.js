/* Shared by the Tools page and the dashboard tile: renders the awake/asleep timeline bars and their details.
 * Plain script, no dependencies. Text taken from the API is only ever inserted with esc() or textContent.
 * Colours come from currentColor and the webGui's own green-text / orange-text / red-text classes, so light and
 * dark themes both work. The styles are injected once so both consumers look the same.
 *
 * Details: hovering a bar, or tapping it on a touch screen, shows a pop-up next to the pointer. A click on an
 * awake part lists below the bars what kept the disk awake at that moment. Segments and wake
 * ticks are found from the pointer position, not from tiny child elements, so a 1 px segment is still reachable. */
(function(){
var css=
'.stl-row{display:flex;align-items:flex-start;gap:10px;margin:6px 0}'+
'.stl-name{width:var(--stl-n,70px);flex:none;font-weight:bold;overflow:hidden;text-overflow:ellipsis;line-height:24px}'+
'.stl-wrap{flex:1;min-width:0}'+
'.stl-bar{position:relative;height:var(--stl-h,22px);border:1px solid rgba(128,128,128,.45);border-radius:3px;overflow:hidden;touch-action:manipulation}'+
'.stl-bar.stl-thin{height:var(--stl-h,10px)}'+
'.stl-seg{position:absolute;top:0;bottom:0;min-width:1px;background:currentColor}'+
'.stl-seg-unknown{color:transparent;background:repeating-linear-gradient(45deg,rgba(128,128,128,.5) 0 3px,transparent 3px 6px)}'+
'.stl-tick{position:absolute;top:0;bottom:0;width:3px;margin-left:-1px;background:currentColor}'+
'.stl-long .stl-tick{width:1px;margin-left:0}'+
/* Small text: mixed with the colour of the text around it, so that it is lighter on dark themes and darker on light ones. */
'.stl-asleep{color:color-mix(in srgb,var(--green-800,#4f8a10) 65%,currentColor)}'+
'.stl-awake{color:color-mix(in srgb,var(--orange-300,#e68a00) 65%,currentColor)}'+
'.stl-nouse.stl-nouse{background:repeating-linear-gradient(135deg,color-mix(in srgb,currentColor 75%,transparent) 0 5px,color-mix(in srgb,currentColor 45%,transparent) 5px 8px)}'+
'.stl-mark{position:absolute;top:0;bottom:0;width:3px;margin-left:-1px;background:#222;border:solid #fff;border-width:0 1px;box-sizing:content-box}'+
'.stl-bar:focus-visible{outline:2px solid currentColor;outline-offset:1px}'+
'.stl-live>*{pointer-events:none}'+
'.stl-cursor{position:absolute;top:0;bottom:0;width:1px;background:currentColor;opacity:.7;pointer-events:none}'+
'.stl-tip{position:fixed;inset:auto;margin:0;z-index:10000;box-sizing:border-box;width:max-content;max-width:min(90vw,420px);padding:8px 12px;border:1px solid #999;border-radius:6px;background:#fff;color:#222;box-shadow:0 4px 16px rgba(0,0,0,.45);font-size:1.2rem;line-height:1.5;word-break:break-word;pointer-events:none}'+
'.stl-tip b{display:block}'+
'.stl-panel{padding:4px 0 10px;white-space:normal;text-align:left;font-size:1.2rem;line-height:1.5}'+
'.stl-who{display:flex;justify-content:space-between;gap:10px;margin-top:10px}'+
'.stl-who span:first-child{font-weight:bold;min-width:0;word-break:break-word}'+
'.stl-when{flex:none;opacity:.7}'+
'.stl-note{opacity:.7;word-break:break-word}'+
'.stl-track{position:relative;height:6px;margin-left:var(--stl-x,0);background:rgba(128,128,128,.15);overflow:hidden}'+
'.stl-track i{position:absolute;top:0;bottom:0;min-width:2px;background:currentColor}'+
'.stl-track i.stl-at{width:1px;min-width:1px;background:#888}'+
'button.stl-x.stl-x.stl-x{all:unset;float:right;cursor:pointer;padding:8px 14px;font-size:1.4rem}'+
'button.stl-x.stl-x.stl-x:focus-visible{outline:2px solid currentColor}'+
'@container (max-width:380px){.stl-axis span:nth-child(even):not(.stl-now){display:none}}'+
'.stl-axis{container-type:inline-size;position:relative;height:18px;font-size:.85em}'+
'.stl-axis span{position:absolute;transform:translateX(-50%);white-space:nowrap;opacity:.7}';
if(typeof document!=='undefined'&&document.head&&!document.getElementById('stl-style')){
  var st=document.createElement('style'); st.id='stl-style'; st.textContent=css; document.head.appendChild(st);
}

function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function clip(s,n){s=String(s==null?'':s);return s.length>n?s.slice(0,n-1)+'\u2026':s}
function pad(n){return ('0'+n).slice(-2)}

// "1 wake-up", "3 wake-ups".
function count(n,what){return n+' '+what+(n===1?'':'s')}
// The names in an object of disks, disk2 before disk10.
function names(o){return Object.keys(o||{}).sort(function(a,b){return a.localeCompare(b,'en',{numeric:true})})}
// How the state of a disk is shown.
var STATE={asleep:'green-text',awake:'orange-text'};
function stateHtml(s){return STATE[s]?'<span class="stl-'+s+'">'+s+'</span>':'<span>unknown</span>'}
// Asks the daemon, by way of api.php. as: 'text' for the plain-text form. The error of an HTTP status has it in .status;
// one without means that there was no usable answer.
function call(path,params,method,as){
  var q=new URLSearchParams(params||{}); q.set('path',path); if(as) q.set('format',as);
  // The token goes in a field: Unraid 7.1 and 7.2 do not read the header.
  var body=method==='POST'?new URLSearchParams({csrf_token:typeof csrf_token!=='undefined'?csrf_token:''}):undefined;
  return fetch('/plugins/spinuptracer/api.php?'+q,{method:method||'GET',body:body,credentials:'same-origin',cache:'no-store'}).then(function(r){
    if(r.ok&&as) return r.text();
    return r.json().catch(function(){if(r.ok) throw new Error('the server did not answer as expected. You may have been logged out: reload the page.'); return {}}).then(function(j){
      if(r.ok) return j;
      var x=new Error(j.error||'HTTP '+r.status); x.status=r.status; throw x});
  });
}

// A duration: 42 s, 5 min, 18 h 16 min, 5 d 3 h.
function span(s){
  if(s<59.5) return Math.round(s)+' s';
  var m=Math.round(s/60), h=Math.floor(m/60);
  return h>=48?Math.floor(h/24)+' d '+h%24+' h':(h?h+' h ':'')+m%60+' min';
}

var dtf={};
// Unix seconds -> {date:'YYYY-MM-DD', time:'HH:MM:SS'} in the SERVER time zone tz (not the browser's).
function parts(t,tz){
  var f=dtf[tz]||(dtf[tz]=new Intl.DateTimeFormat('en-US',{timeZone:tz,hourCycle:'h23',year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit'}));
  var p={}; f.formatToParts(new Date(t*1000)).forEach(function(x){p[x.type]=x.value});
  return {date:p.year+'-'+p.month+'-'+p.day,time:p.hour+':'+p.minute+':'+p.second};
}
// Date and time for lists: 12-30 14:05:12, or 14:05 when short.
function fmt(t,tz,short){
  if(!t) return '-';
  var p=parts(t,tz); return short?p.time.slice(0,5):p.date.slice(5)+' '+p.time;
}
// For "latest": 14:05 today, else 12-30 14:05.
function when(t,now,tz){return parts(t,tz).date===parts(now,tz).date?fmt(t,tz,true):fmt(t,tz).slice(0,-3)}
// Offset of zone tz from UTC at that moment, in seconds.
function tzOff(sec,tz){
  var p=parts(sec,tz), d=p.date.split('-'), h=p.time.split(':');
  return Date.UTC(+d[0],+d[1]-1,+d[2],+h[0],+h[1],+h[2])/1000-Math.floor(sec);
}
// The moment when the clocks of tz show this local time, given as if it were UTC; near = a moment close to it. The clocks may
// change in between.
function atLocal(local,near,tz){return local-tzOff(local-tzOff(near,tz),tz)}
// Unix seconds of the most recent midnight in tz.
function dayStart(now,tz){
  var l=Math.floor((now+tzOff(now,tz))/86400)*86400, t=atLocal(l,now,tz), x=t-3600;
  return x+tzOff(x,tz)===l?x:t;   // midnight comes twice where the clocks go back at 01:00: the first one
}

var LABEL={asleep:'Asleep',awake:'Awake',unknown:'Not observed'};
// "2026-12-19 14:05:12 \u2192 16:40:03": the end carries its date only when it is on another day than the start.
function rangeText(t0,t1,tz){
  var a=parts(t0,tz), b=parts(t1,tz);
  return a.date+' '+a.time+' \u2192 '+(b.date!==a.date?b.date+' ':'')+b.time;
}
// Details as lines: the first is the heading of the pop-up. A part that touches the start of the range [from,to] began
// earlier, one that touches the end still goes on.
function segLines(g,tz,from,to){
  var a=parts(g.t0,tz), early=g.t0<=from+1, now=g.t1>=to-1;
  return [(LABEL[g.state]||g.state)+' \u00b7 '+(early?'more than ':'')+span(g.t1-g.t0),
    early||now?(early?'since before ':'since ')+a.date+' '+a.time+(now?'':', until '+rangeText(g.t0,g.t1,tz).split(' \u2192 ')[1]):rangeText(g.t0,g.t1,tz)];
}
// The page in Advanced: with the technical sentences.
function technical(){var d=document; return !!(d.getElementById&&d.getElementById('dw-mode'))&&!d.documentElement.classList.contains('dw-simple')}
// Who it was, or in Advanced the sentence about it; the API for other dashboards gives neither.
function wakeText(w){return technical()?w.summary||'':w.who||(w.summary?noCause(w.summary):'')}
// In plain words, why there is no cause; from the sentences of summaryOf() in culprits.go.
function noCause(s){
  return /^just woke up/.test(s)?'Just woke up, the cause follows in a moment':'Cause unknown'+(/^tracing was paused/.test(s)?' (recording was paused)':/^imported/.test(s)?' (older record)':/^not captured/.test(s)?' (not recorded)':/tracing was not working/.test(s)?' (recording did not work)':/^(the disk|a program) (was )?used/.test(s)?' (the disk was used, but the program was not seen)':/^(no I\/O seen|nothing identified)/.test(s)?' (nothing was read or written)':'');
}
function tickLines(w,tz){var p=parts(w.t,tz), s=wakeText(w);return ['Wake-up',p.date+' '+p.time].concat(s?[clip(s,160)]:[])}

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
    var a=n?(.3+.7*Math.sqrt(sum/n/100)).toFixed(2):'1.00', p='rgba(0,0,0,'+a+') '+((Math.min(Math.max(t+w/2,g.t0),g.t1)-g.t0)/(g.t1-g.t0)*100).toFixed(2)+'%';
    if(a===last){held=p;continue}
    if(held){out.push(held);held=null}
    out.push(p); last=a;
  }
  if(held) out.push(held);
  if(!out.length) return '';
  if(out.length<2) out.push(out[0]);
  var m='linear-gradient(to right,'+out.join(',')+')';
  return ';-webkit-mask-image:'+m+';mask-image:'+m;   // the first for Safari before 15.4 and Chrome before 120
}
// How much of the time from t0 to t1 the disk was awake, 0..1; -1 = not observed at all.
function awakeShare(d,t0,t1){
  var on=0, seen=0;
  (d.segments||[]).forEach(function(g){var l=Math.min(g.t1,t1)-Math.max(g.t0,t0); if(l>0&&g.state!=='unknown'){seen+=l; if(g.state==='awake') on+=l}});
  return seen?on/seen:-1;
}

// The bar of one disk: segments and wake ticks positioned in percent of [from,to].
// What is under the pointer is told by attach(): a title on each part would make long ranges slow.
// shaded = shade awake parts by use; default: what shade() says.
function barHtml(dk,from,to,tz,thin,name,shaded){
  if(shaded===undefined) shaded=shade();
  var span=to-from;
  if(!(span>0)) return '';
  var list=[];
  (dk.segments||[]).forEach(function(g){   // the part of which the use was not recorded looks different from a busy one
    var t=g.t0;
    if(shaded&&g.state==='awake'){while(t<g.t1&&busyAt(dk.busy,t)<0) t+=300; t=Math.min(t,g.t1)}
    if(t-g.t0<900){list.push(g);return}
    list.push({t0:g.t0,t1:t,state:g.state,nouse:true});
    if(t<g.t1) list.push({t0:t,t1:g.t1,state:g.state});
  });
  var segs=list.map(function(g){
    var cls=STATE[g.state]?STATE[g.state]+(g.nouse?' stl-nouse':''):'stl-seg-unknown';
    return '<i class="stl-seg '+cls+'" style="left:'+((g.t0-from)/span*100).toFixed(4)+'%;width:'+((g.t1-g.t0)/span*100).toFixed(4)+'%'+(shaded&&g.state==='awake'&&!g.nouse?busyMask(dk.busy,g,span):'')+'"></i>';
  }).join('');
  var ticks=(dk.wakes||[]).map(function(w){
    return '<i class="stl-tick red-text" style="left:'+((w.t-from)/span*100).toFixed(4)+'%"></i>';
  }).join('');
  // The empty title keeps the browser from showing the title of the dashboard tile on top of the pop-up.
  return '<div class="stl-wrap" title=""><div class="stl-bar'+(thin?' stl-thin':'')+(span>172800?' stl-long':'')+'" data-disk="'+esc(name||'')+'">'+segs+ticks+'</div></div>';
}
var WD=['Sun','Mon','Tue','Wed','Thu','Fri','Sat'];
// Where the axis has its labels: round hours of the server time zone. [{x: percent, text, day: it is midnight}]
var lastMarks={};   // the same for every bar
function marks(from,to,tz){
  var key=from+' '+to+' '+tz; if(lastMarks.key===key) return lastMarks.list;
  var span=to-from, steps=[3600,7200,10800,21600,43200,86400,172800,345600], step=steps[steps.length-1], list=[];
  for(var i=0;i<steps.length;i++) if(span/steps[i]<=8){step=steps[i];break}
  for(var l=Math.ceil((from+tzOff(from,tz))/step)*step, t;(t=atLocal(l,from,tz))<=to;l+=step){
    if(t<from) continue;
    if(t+tzOff(t,tz)!==l){if(step<86400) continue; t+=t+tzOff(t,tz)<l?3600:0}   // an hour that the clocks skip; a day begins after it
    var d=new Date(l*1000), hh=d.getUTCHours(), mm=pad(d.getUTCMonth()+1)+'-'+pad(d.getUTCDate());
    list.push({x:(t-from)/span*100,day:hh===0,text:step===86400?WD[d.getUTCDay()]+' '+d.getUTCDate():hh===0?mm:pad(hh)+':00'});
  }
  lastMarks={key:key,list:list};
  return list;
}
// The labels below the bars; indent = the CSS length of the name column to skip.
function axisHtml(from,to,tz,indent){
  if(!(to>from)) return '';
  var now=true, h='';
  marks(from,to,tz).forEach(function(m){
    if(m.x>88){if(m.day) now=false; else return}   // no room for it next to "now"; a date says more than that
    h+='<span style="left:'+m.x.toFixed(4)+'%'+(m.x<4?';transform:none':m.x>96?';transform:translateX(-100%)':'')+'">'+esc(m.text)+'</span>';   // not cut off at the ends
  });
  return '<div class="stl-axis" style="margin-left:'+(indent||0)+'">'+h+(now?'<span class="stl-now" style="right:0;transform:none">now</span>':'')+'</div>';
}
// As wide as the longest name, within limits.
function nameCol(list){return '--stl-n:max(70px,'+Math.min(14,Math.max.apply(null,[0].concat(list.map(function(n){return n.length})))+1)+'ch)'}
// All rows (name + bar) and the axis, for the Tools page.
function rowsHtml(tl,tz){
  return '<div style="'+nameCol(names(tl.disks))+'">'+names(tl.disks).map(function(n){
    return '<div class="stl-row"><span class="stl-name" title="'+esc(n)+'">'+esc(n)+'</span>'+barHtml(tl.disks[n],tl.from,tl.to,tz,false,n)+'</div>';
  }).join('')+axisHtml(tl.from,tl.to,tz,'calc(var(--stl-n) + 10px)')+'</div>';
}

// What is under x (px from the bar's left edge, bar width px wide)? A wake tick within 4 px (2 px in long ranges, which have many) wins; else the
// segment. A segment narrower than 6 px is widened to 6 px around its centre so it can still be hit, and then
// beats its wide neighbours. Returns {kind:'tick',w}, {kind:'seg',g,i} or null.
function hit(dk,from,to,x,width){
  if(!(width>0)||!(to>from)) return null;
  var px=function(t){return (t-from)/(to-from)*width};
  var best=null,bd=1e9;
  (dk.wakes||[]).forEach(function(w){var d=Math.abs(px(w.t)-x); if(d<=(to-from>172800?2:4)&&d<bd){bd=d;best=w}});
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
function hitLines(h,tz,t,busy,from,to){
  if(h.kind==='tick') return tickLines(h.w,tz);
  var l=segLines(h.g,tz,from,to);
  if(t){
    var awake=h.g.state==='awake', v=awake?busyAt(busy,t):-1;
    l.push('At '+fmt(Math.min(Math.max(t,h.g.t0),h.g.t1),tz).slice(0,-3)+(v>=0?(v?': used '+v+'% of the time in these 5 minutes':': no use seen'):awake?': use not recorded':''));
  }
  return l;
}

// What is known about a program, below its name. The same lines in the timeline and in Top causes.
function about(x,bare){   // bare: without the plain words
  var note=function(k,v){return v?'<div class="stl-note">'+k+esc(v)+'</div>':''}, r=x.remotes||[];
  return (!bare&&window.SpinupWords?window.SpinupWords.plainHtml(x):'')+note('last command: ',x.cmd!==(x.programs||[]).join()&&x.cmd!==x.name?x.cmd:'')+note('ran: ',x.runs)+note('started by: ',x.by)
    +note('from: ',r.map(function(f){return f.replace(/^ssh (?:from )?/,'').replace(' from ',' at ')}).join(', '))+note('last file: ',x.file);
}

// How long the use s kept the disk awake: the spin-down delay of that time.
function holdOf(u,s){return s[1]<u.hold_since?u.hold_was:u.hold}
// What ran, behind a title. With the word: "Container backup cat" would read as a name.
function ran(l){return (l||[]).length?'(program'+(l.length>1?'s':'')+': '+l.join(', ')+')':''}
// Who kept the disk awake at time t; u = answer of /api/holders. The ones using it at that moment come first, then the
// ones whose last use is most recent. The system works for the programs, so it is only named when it is the only one.
// Returns [{who, type, programs, cmd, runs, by, file, spans, s: the period of use at t}].
function heldAt(u,t){
  var l=[];
  (u.users||[]).forEach(function(x){
    for(var i=x.spans.length-1;i>=0;i--){
      var s=x.spans[i];
      if(s[0]<=t&&t<s[1]+holdOf(u,s)){l.push({who:x.who,type:x.type,programs:x.programs,cmd:x.cmd,runs:x.runs,by:x.by,remotes:x.remotes,file:x.file,spans:x.spans,s:s,rank:x.type==='system'?2:x.type==='unknown'?1:0,ago:Math.max(0,t-s[1])});break}
    }
  });
  if(l.some(function(x){return x.rank<2})) l=l.filter(function(x){return x.rank<2});
  l.sort(function(a,b){return a.rank-b.rank||a.ago-b.ago});
  // Two of the same name, such as commands from one computer: the programs tell one from the other.
  var twice=l.filter(function(x){return l.some(function(y){return y!==x&&y.who===x.who})});
  twice.forEach(function(x){if((x.programs||[]).length) x.who+=' '+ran(x.programs)});
  return l;
}
function holdLine(u,t){
  if(!u) return 'Kept awake by: loading\u2026';
  if(u.failed) return 'Kept awake by: could not be read';
  if(u.never) return 'This disk is set to never spin down';
  var l=heldAt(u,t);
  if(!l.length) return 'Kept awake by: '+(t<u.from+u.hold?'not recorded':'nothing seen');
  return 'Kept awake by: '+l.slice(0,2).map(function(x){return clip(x.who,60)}).join(', ')+(l.length>2?' (+'+(l.length-2)+' more)':'');
}
// The list under the bars after a click: everything that kept the disk awake at time o.t, each with a line that is aligned
// with the bars. o = {disk, t, g: the part of the bar at t, busy, wake: the wake-up that was clicked, if any}.
function panelHtml(u,o,from,to,tz){
  var t=o.t, span=to-from, pos=function(a,b){a=Math.max(a,from);b=Math.min(b,to);return 'left:'+((a-from)/span*100).toFixed(3)+'%;width:'+((b-a)/span*100).toFixed(3)+'%'};
  var today=parts(to,tz).date, at=function(x){return parts(x,tz).date===today?fmt(x,tz,true):fmt(x,tz).slice(0,-3)};
  var lines=hitLines({kind:'seg',g:o.g},tz,t,o.busy,from,to), awake=o.g.state==='awake', l=awake&&u&&!u.failed&&!u.never?heldAt(u,t):[];
  var h='<button type="button" class="stl-x" title="Close (Esc)" aria-label="Close">\u2715</button><b>'+esc(o.disk+' at '+at(t))+'</b><div>'+esc(lines[0]+', '+lines[1])+(awake?'<br>'+esc(lines[2].replace(/^At [^:]*:\d\d(: )?/,'').replace(/^./,function(c){return c.toUpperCase()})):'')+'</div>';
  if(o.wake) h+='<div><b style="display:inline">Wake-up</b> at '+esc(at(o.wake.t))+(wakeText(o.wake)?': '+esc(wakeText(o.wake)):'')+'</div>';
  if(!awake) return h;
  if(!l.length) return h+'<div>'+esc(holdLine(u,t))+'</div>';
  h+='<div>Kept awake by '+count(l.length,'cause')+' <span class="stl-note">(strong line: from its first use to the last, faint line: the '+Math.round((t<u.hold_since?u.hold_was:u.hold)/60)+' min after that, until the disk may sleep)</span></div>';
  return h+l.map(function(x){
    return '<div class="stl-who"><span>'+esc(x.who)+'</span><span class="stl-when">'+esc(at(x.s[0])+(x.s[1]-x.s[0]<60?'':' \u2192 '+at(x.s[1])))+'</span></div>'+
      (technical()?about(x):window.SpinupWords?window.SpinupWords.plainHtml(x):'')+'<div class="stl-track orange-text">'+
      x.spans.filter(function(s){return s[1]+holdOf(u,s)>from&&s[0]<to}).map(function(s){
        return '<i style="opacity:.45;'+pos(s[0],s[1]+holdOf(u,s))+'"></i>'+(s[1]>=from?'<i style="'+pos(s[0],s[1])+'"></i>':'');
      }).join('')+'<i class="stl-at" style="left:'+((t-from)/span*100).toFixed(3)+'%"></i></div>';
  }).join('');
}

// ---- interaction
var tip=null;
function tipEl(){
  if(!tip){tip=document.createElement('div');tip.className='stl-tip';tip.setAttribute&&tip.setAttribute('role','tooltip');tip.hidden=true;document.body.appendChild(tip)}
  return tip;
}
var last=null;   // where the pop-up is: {root, clientX, clientY, target}; to fill it in when an answer arrives, and after a refresh
function hideTip(){last=null; if(tip) tip.hidden=true}
function showTip(lines,cx,cy){
  var t=tipEl(); t.textContent=''; t.hidden=false;
  lines.forEach(function(s,i){if(!s) return; var e=document.createElement(i?'div':'b');e.textContent=s;t.appendChild(e)});
  var w=document.documentElement.clientWidth, h=window.innerHeight;   // without the scroll bar
  t.style.left=Math.max(4,Math.min(cx+12,w-t.offsetWidth-4))+'px';
  t.style.top=(cy-t.offsetHeight-16<4?Math.min(h-t.offsetHeight-4,cy+20):cy-t.offsetHeight-16)+'px';   // above the pointer: below it are the other disks
}
// The pop-up of the timeline for other small things: at once, a title= comes only after a moment.
function tips(root){
  var at=null, show=function(ev){
    var e=ev.target.closest&&ev.target.closest('[data-tip]');
    if(e) showTip(['',e.getAttribute('data-tip')],ev.clientX,ev.clientY); else if(at) hideTip();
    at=e;
  };
  root.addEventListener('pointermove',show); root.addEventListener('pointerdown',show);
  root.addEventListener('pointerleave',function(ev){if(ev.pointerType==='touch') return; if(at) hideTip(); at=null});
}
function cursorEl(bar){
  var c=bar.querySelector('.stl-cursor');
  if(!c){c=document.createElement('i');c.className='stl-cursor';bar.appendChild(c)}
  return c;
}
function barOf(root,disk){return [].filter.call(root.querySelectorAll('.stl-bar'),function(b){return b.getAttribute('data-disk')===disk})[0]}
function barData(root,ev){
  var bar=ev.target&&ev.target.closest&&ev.target.closest('.stl-bar');
  if(!bar||!root._stl) return null;
  var tl=root._stl.tl, dk=(tl.disks||{})[bar.getAttribute('data-disk')];
  if(!dk) return null;
  var r=bar.getBoundingClientRect(), x=ev.clientX-r.left;
  return {bar:bar,x:x,disk:bar.getAttribute('data-disk'),h:hit(dk,tl.from,tl.to,x,r.width),t:tl.from+x/r.width*(tl.to-tl.from),busy:dk.busy};
}
function inSeg(d){return Math.min(Math.max(d.t,d.h.g.t0),d.h.g.t1)}
// Whether a click does more than show the pop-up.
function opens(root,d){return d.h.kind==='tick'?root._stl.opts.onWake||root._stl.opts.holders:d.h.g.state==='awake'&&root._stl.opts.holders}
function showDetails(root,ev,d){
  var s=root._stl, l=hitLines(d.h,s.tz,d.t,d.busy,s.tl.from,s.tl.to), more=opens(root,d);
  if(more&&d.h.kind==='seg') l.splice(1,0,holdLine(holders(root,d.disk),inSeg(d)));   // what one looks for comes first
  if(more) l.push('Click for details');
  showTip(l,ev.clientX,ev.clientY);
  last={root:root,clientX:ev.clientX,clientY:ev.clientY,target:ev.target};
}
// Asked for when a disk is first pointed at, and again after the timeline was refreshed. Until the new answer is there,
// or when there is none, the one before is used.
function holders(root,disk){
  var s=root._stl, u=s.users[disk];
  if(!u){
    u=s.users[disk]={r:s.old[disk]};
    s.opts.holders(disk).then(function(r){u.r=r},function(){if(!u.r) u.r={failed:true}}).then(function(){
      if(root._stl!==s) return;
      drawPanel(root);
      var d=last&&last.root===root&&barData(root,last);
      if(d&&d.h&&d.disk===disk) showDetails(root,last,d);
    });
  }
  return u.r;
}
// The open list: root._stlOpen = {disk, t, g, busy}. It is not inside root, so a refresh of the bars leaves it alone.
function openAt(root,disk,t,wake){
  var s=root._stl, dk=(s.tl.disks||{})[disk], g=dk&&(dk.segments||[]).filter(function(g){return g.t0<=t&&t<=g.t1}).pop();
  if(!g) return;
  if(s.users[disk]&&s.users[disk].r&&s.users[disk].r.failed) delete s.users[disk];   // try again
  root._stlOpen={disk:disk,t:t,g:g,busy:dk.busy,wake:wake};
  drawPanel(root);
}
function closePanel(root){
  var o=root._stlOpen; if(!o) return;
  var focus=root._stlPanel&&root._stlPanel.contains(document.activeElement), bar=barOf(root,o.disk);
  root._stlOpen=null; drawPanel(root);
  if(focus&&bar) bar.focus({preventScroll:true});
}
function drawPanel(root){
  var o=root._stlOpen, s=root._stl, p=root._stlPanel;
  root.querySelectorAll('.stl-mark').forEach(function(m){m.remove()});
  var bar=o&&barOf(root,o.disk);
  if(!bar||o.t<s.tl.from){if(p) p.hidden=true; return}   // it comes back with a longer range
  var m=document.createElement('i'); m.className='stl-mark'; m.style.left=((o.t-s.tl.from)/(s.tl.to-s.tl.from)*100)+'%'; bar.appendChild(m);
  if(!p){
    p=root._stlPanel=document.createElement('div'); p.className='stl-panel'; p.setAttribute('role','region'); p.setAttribute('aria-label','What kept the disk awake');
    p.addEventListener('click',function(ev){if(ev.target.closest('.stl-x')) closePanel(root)});
    root.parentNode.insertBefore(p,root.nextSibling);
  }
  if(o.wake) o.wake=((s.tl.disks[o.disk]||{}).wakes||[]).filter(function(w){return w.id===o.wake.id})[0]||o.wake;   // its cause may be known by now
  var now=openPart(s.tl,o);
  var h=panelHtml(now.state==='awake'?holders(root,o.disk):null,{disk:o.disk,t:o.t,g:now,busy:(s.tl.disks[o.disk]||{}).busy,wake:o.wake},s.tl.from,s.tl.to,s.tz), sel=window.getSelection&&getSelection();
  if(!p.hidden&&(p._html===h||p._disk===o.disk&&p._t===o.t&&sel&&!sel.isCollapsed&&p.contains(sel.anchorNode))) return;   // do not take a selection away
  var focus=p.contains(document.activeElement);
  p._html=h; p._disk=o.disk; p._t=o.t; p.hidden=false; p.innerHTML=h;
  p.style.margin='0';   // as wide as the rows, and the lines start where the bars do
  var b=bar.getBoundingClientRect(), row=(bar.closest('.stl-row')||bar).getBoundingClientRect(), box=p.getBoundingClientRect();
  p.style.margin='0 '+(box.right-row.right)+'px 0 '+(row.left-box.left)+'px';
  p.style.setProperty('--stl-x',(b.left-row.left)+'px');
  if(focus) p.querySelector('.stl-x').focus({preventScroll:true});
}
// The part of the bar at the time of the open list, as it is in the latest data.
function openPart(tl,o){
  return ((tl.disks[o.disk]||{}).segments||[]).filter(function(g){return g.t0<=o.t&&o.t<=g.t1}).pop()||o.g;
}
function onMove(root,ev){
  if(ev.pointerType==='touch') return;   // touch has no hover; taps are handled by click
  var d=barData(root,ev);
  if(!d||!d.h){hideTip();return}
  cursorEl(d.bar).style.left=Math.round(d.x)+'px';
  cursorEl(d.bar).style.display='block';
  d.bar.style.cursor=opens(root,d)?'pointer':'';
  showDetails(root,ev,d);
}
function onOut(root,ev){
  var to=ev.relatedTarget;
  if(to&&to.closest&&to.closest('.stl-bar')) return;
  hideTip();
  root.querySelectorAll&&root.querySelectorAll('.stl-cursor').forEach(function(c){c.style.display='none'});
}
// A tick opens the wake-up on the page that lists them, elsewhere what the disk was doing right after it.
function onTick(root,d){
  var w=d.h.w, s=root._stl;
  var g=((s.tl.disks[d.disk]||{}).segments||[]).filter(function(g){return g.state==='awake'&&g.t1>=w.t})[0];
  function open(){openAt(root,d.disk,g?Math.max(w.t,g.t0):w.t,w)}
  if(s.opts.onWake) s.opts.onWake(w.id,open); else open();
}
function onClick(root,ev){
  var d=barData(root,ev);
  if(!d||!d.h){hideTip();return}
  if(!opens(root,d)){showDetails(root,ev,d);return}
  hideTip();
  if(d.h.kind==='tick') onTick(root,d); else openAt(root,d.disk,inSeg(d));
}
// Enter opens the list at the last time the disk was awake; the arrow keys move the time.
function onKey(root,ev){
  var bar=ev.target.closest&&ev.target.closest('.stl-bar'); if(!bar||!root._stl.opts.holders) return;
  var disk=bar.getAttribute('data-disk'), tl=root._stl.tl, o=root._stlOpen, step={ArrowLeft:-1,ArrowRight:1}[ev.key];
  if(ev.key==='Enter'||ev.key===' '){
    var g=((tl.disks[disk]||{}).segments||[]).filter(function(g){return g.state==='awake'}).pop();
    if(g) openAt(root,disk,Math.max((g.t0+g.t1)/2,g.t1-1));   // at its very end the next part has begun
  }else if(step&&o&&o.disk===disk) openAt(root,disk,Math.min(Math.max(o.t+step*(tl.to-tl.from)/100,tl.from),tl.to));
  else return;
  ev.preventDefault();
}
// Bind the interaction to a container whose innerHTML was produced by rowsHtml/barHtml. Call it again after every
// re-render with the fresh data; the listeners are bound only once. opts.onWake(id,open) is called when a tick is tapped, open() shows it below the bars;
// opts.holders(disk) returns a promise of who kept that disk awake.
function attach(root,tl,tz,opts){
  var old={}, was=root._stl, at=last&&last.root===root?last:null, range=tl.to-tl.from;
  if(was&&Math.abs(was.tl.to-was.tl.from-range)<60) Object.keys(was.users).forEach(function(d){var r=was.users[d].r; if(r&&!r.failed) old[d]=r});
  root._stl={tl:tl,tz:tz,opts:opts||{},users:{},old:old};
  if(at) hideTip();   // not a pop-up of something else
  root.querySelectorAll&&root.querySelectorAll('.stl-bar').forEach(function(b){
    b.classList.add('stl-live');
    if(!root._stl.opts.holders) return;
    var n=b.getAttribute('data-disk'), dk=(tl.disks||{})[n]||{}, g=(dk.segments||[]).slice(-1)[0];
    b.tabIndex=0; b.setAttribute('role','button');
    b.setAttribute('aria-label',n+': '+(g?(LABEL[g.state]||g.state)+' now, ':'')+count((dk.wakes||[]).length,'wake-up')+' in this time. Lists what kept it awake.');
    if(root._stlKey===n&&document.activeElement===document.body) b.focus({preventScroll:true});
  });
  if(root._stlOpen) drawPanel(root);
  if(at){   // the pointer is still there
    var el=document.elementFromPoint(at.clientX,at.clientY);
    if(el&&root.contains(el)) onMove(root,{target:el,clientX:at.clientX,clientY:at.clientY});
  }
  if(root._stlBound) return;
  root._stlBound=true;
  root.addEventListener('pointermove',function(ev){onMove(root,ev)});
  root.addEventListener('pointerout',function(ev){if(ev.target.isConnected) onOut(root,ev)});
  root.addEventListener('click',function(ev){onClick(root,ev)});
  root.addEventListener('keydown',function(ev){onKey(root,ev)});
  root.addEventListener('focusin',function(ev){root._stlKey=ev.target.getAttribute('data-disk')});
  root.addEventListener('focusout',function(ev){setTimeout(function(){if(ev.target.isConnected&&!root.contains(document.activeElement)) root._stlKey=null},0)});
  document.addEventListener('click',function(ev){if(!(ev.target.closest&&ev.target.closest('.stl-bar,[data-tip]'))) hideTip()});
  window.addEventListener('scroll',hideTip,{passive:true,capture:true});
  document.addEventListener('keydown',function(ev){if(ev.key==='Escape'){hideTip();closePanel(root)}});
  if(typeof window.addEventListener==='function') window.addEventListener('blur',hideTip);
}

window.SpinupTimeline={tips:tips,ran:ran,noCause:noCause,shade:shade,esc:esc,about:about,count:count,names:names,stateHtml:stateHtml,call:call,span:span,when:when,at:atLocal,awakeShare:awakeShare,nameCol:nameCol,WD:WD,fmt:fmt,parts:parts,tzOff:tzOff,dayStart:dayStart,rangeText:rangeText,segLines:segLines,tickLines:tickLines,
  busyMask:busyMask,hit:hit,hitLines:hitLines,holdLine:holdLine,close:closePanel,barHtml:barHtml,axisHtml:axisHtml,rowsHtml:rowsHtml,attach:attach};
})();
