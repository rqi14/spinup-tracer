/* The tile for other dashboards, shown by them in a frame. Everything it is told comes after the # of its address, which a
 * browser does not send to any server: the key is in no log. See the README for the options. */
(function(){
var root=document.getElementById('st-widget'), T=window.SpinupTimeline, E=T.esc, timer=null, o={}, data=null;

// The colours Homepage can be set to (color: in its settings.yaml), for dark and light.
var COLOR={slate:'94a3b8475569',gray:'9ca3af4b5563',zinc:'a1a1aa52525b',neutral:'a3a3a3525252',stone:'a8a29e57534e',red:'f87171dc2626',orange:'fb923cea580c',amber:'fbbf24d97706',yellow:'facc15ca8a04',
  lime:'a3e63565a30d',green:'4ade8016a34a',emerald:'34d399059669',teal:'2dd4bf0d9488',cyan:'22d3ee0891b2',sky:'38bdf80284c7',blue:'60a5fa2563eb',indigo:'818cf84f46e5',violet:'a78bfa7c3aed',purple:'c084fc9333ea',
  fuchsia:'e879f9c026d3',pink:'f472b6db2777',rose:'fb7185e11d48'};
function num(v,min,max,def){v=parseFloat(v);return v>=min&&v<=max?v:def}
function read(){
  var q=new URLSearchParams(location.hash.slice(1)), css=document.body.style, list=function(k){return (q.get(k)||'').split(',').map(function(s){return s.trim()}).filter(Boolean)};
  o={key:q.get('key')||'',hours:Math.round(num(q.get('hours'),1,720,24)),shade:q.get('shade')!=='0',disks:list('disks'),show:null,style:['wave','tiles','unraid'].indexOf(q.get('style'))<0?'quiet':q.get('style'),bar:num(q.get('bar'),2,200,0)};
  if(!o.disks.length) o.disks=null;
  if(q.has('show')){o.show={}; list('show').forEach(function(k){o.show[k]=1})}
  document.documentElement.style.fontSize=62.5*num(q.get('size'),50,300,100)/100+'%';
  document.body.className=(q.get('theme')==='light'?'light ':'')+o.style+(o.style==='unraid'?'':' own')+(o.show&&o.show.last?' last':'');
  if(o.bar) css.setProperty('--bar',o.bar+'px'); else css.removeProperty('--bar');
  var hex=function(k,set){var v=q.get(k); set(/^([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(v||'')?'#'+v:'')};
  hex('text',function(v){css.color=v}); hex('background',function(v){css.background=v});
  var c=Object.prototype.hasOwnProperty.call(COLOR,q.get('color'))&&COLOR[q.get('color')];
  if(c&&!q.has('awake')&&o.style!=='unraid') q.set('awake',q.get('theme')==='light'?c.slice(6):c.slice(0,6));
  ['asleep','awake','wake'].forEach(function(k){hex(k,function(v){if(v) css.setProperty('--'+k,v); else css.removeProperty('--'+k)})});
}
// The bars take the height that the frame has left over, unless there is a height for them in the address.
function fit(){
  if(o.style!=='unraid') return;
  var bars=root.querySelectorAll('.stl-bar').length, set=function(h){root.style.setProperty('--stl-h',h+'px')};
  if(!bars) return;
  var h=o.bar||10; set(h);
  // More than once: up to the height of the text next to it, a bar grows without the row getting higher.
  for(var i=0;i<3&&!o.bar;i++) set(h=Math.max(10,Math.min(60,Math.floor(h+(window.innerHeight-root.offsetHeight)/bars))));
}
// How much of the time from t0 to t1 the disk was awake, 0..1; -1 = not observed at all.
function awake(d,t0,t1){
  var on=0, seen=0;
  (d.segments||[]).forEach(function(g){var l=Math.min(g.t1,t1)-Math.max(g.t0,t0); if(l>0&&g.state!=='unknown'){seen+=l; if(g.state==='awake') on+=l}});
  return seen?on/seen:-1;
}
// The same, fainter the less the disk was used in that time. When the use is not known, as for pools, or with shade=0: only
// whether it was awake.
function level(d,t0,t1){
  var a=awake(d,t0,t1), b=d.busy, sum=0, c=0;
  if(a>0&&b&&o.shade) for(var j=Math.max(0,Math.floor((t0-b.from)/b.step));j<b.pct.length&&b.from+j*b.step<t1;j++) if(b.pct[j]>=0){sum+=b.pct[j];c++}
  return a>0&&c?a*(.3+.7*Math.sqrt(sum/c/100)):a;
}
// What is inside a bar, per style. Everything in percent of the time shown, from tl.from to tl.to.
var BAR={
  // Asleep is a faint line, only awake time has a colour.
  quiet:function(d,tl){
    var span=tl.to-tl.from;
    return (d.segments||[]).map(function(g){
      return g.state==='asleep'?'':'<i class="'+(g.state==='awake'?'a':'stl-seg-unknown')+'" style="left:'+((g.t0-tl.from)/span*100).toFixed(3)+'%;width:'+((g.t1-g.t0)/span*100).toFixed(3)+'%'+(o.shade&&g.state==='awake'?T.busyMask(d.busy,g,span):'')+'"></i>'}).join('');
  },
  // The busier the disk, the higher.
  wave:function(d,tl){
    var n=120, w=(tl.to-tl.from)/n, v=[];
    for(var i=0;i<n;i++) v.push(Math.max(0,level(d,tl.from+i*w,tl.from+(i+1)*w)));
    // Smoothed a little; the curve is flat at each point, so it never leaves the range of its points.
    var y=v.map(function(x,i){return (21-19*((v[i-1]||0)/4+x/2+(v[i+1]||0)/4)).toFixed(2)}), p='M0,'+y[0];
    for(i=1;i<n;i++){var x0=(i-1)/(n-1)*100, x1=i/(n-1)*100, m=((x0+x1)/2).toFixed(2); p+='C'+m+','+y[i-1]+' '+m+','+y[i]+' '+x1.toFixed(2)+','+y[i]}
    return '<svg viewBox="0 0 100 22" preserveAspectRatio="none" aria-hidden="true"><path d="'+p+'L100,21L0,21Z" fill="var(--ink)" fill-opacity=".28"/><path d="'+p+'" fill="none" stroke="var(--ink)" stroke-width="1.5" vector-effect="non-scaling-stroke"/></svg>';
  },
  // One tile per hour, or per as many as make at most 32.
  tiles:function(d,tl){
    var span=tl.to-tl.from, step=[300,900,1800,3600,7200,10800,21600,43200,86400].filter(function(s){return span/s<=32})[0], h='';
    for(var t=tl.from;t<tl.to-1;t+=step){var a=level(d,t,t+step); h+='<i class="c" style="flex-grow:'+Math.min(1,(tl.to-t)/step).toFixed(3)+';'+(a<0?'background:none;box-shadow:inset 0 0 0 1px var(--track)':'--v:'+(a?Math.round(15+85*a):0))+'"></i>'}
    return h;
  }
};
function rows(st,tl){
  var show=o.show||{summary:1,disk:1,axis:1}, list=T.names(st.disks).filter(function(n){return !o.disks||o.disks.indexOf(n)>=0}), h='';
  var of=function(n){return tl.disks[n]||{wakes:[]}}, seen=list.filter(function(n){return of(n).seen_s>0});
  var avg=function(f){return Math.round(100*seen.reduce(function(s,n){return s+f(of(n))},0)/seen.length)+'%'};
  if(!list.length) return 'No spinning disks tracked.';
  if(show.summary) h='<div class="top"><b>'+(seen.length?avg(function(d){return d.slept_s/d.seen_s}):'-')+'</b><span>asleep</span>'
    +(seen.length&&seen.every(function(n){return of(n).usual!=null})?'<span class="dim">usually '+avg(function(d){return d.usual})+'</span>':'')
    +'<span class="dim">'+T.count(list.reduce(function(s,n){return s+of(n).wakes.length},0),'wake-up')+' in '+window.SpinupTile.range(o.hours)+'</span></div>';
  list.forEach(function(n){
    var d=of(n), s=st.disks[n].state, w=d.wakes[d.wakes.length-1];
    h+='<div class="line"><span class="name'+(s==='awake'?' on':'')+'" title="'+E(n+': '+(s||'unknown'))+'">'+E(n)+'</span>'
      +'<div class="stl-wrap"><div class="stl-bar" data-disk="'+E(n)+'">'+BAR[o.style](d,tl)+'</div></div>'
      +(show.disk?'<span class="end dim" title="Time asleep">'+(d.seen_s>0?Math.round(100*d.slept_s/d.seen_s)+'%':'-')+'</span>':'<span></span>')
      +(show.last?'<span class="end dim" title="Latest wake-up">'+(w?E(T.fmt(w.t,data.tz,o.hours<=24)):'-')+'</span>':'')+'</div>';
  });
  document.body.style.setProperty('--names',Math.min(16,Math.max.apply(null,list.map(function(n){return n.length})))+1+'ch');
  document.body.style.setProperty('--least',o.hours>48?'1px':'8px'); document.body.style.setProperty('--round',o.hours>48?'1px':'99px');
  return h+(show.axis?'<div id="axis"></div>':'');
}
// The axis starts and ends where the bars do, which depends on the size of the text.
function axis(){
  var a=document.getElementById('axis'), b=root.querySelector('.stl-bar'); if(!a||!b) return;
  var r=root.getBoundingClientRect(), x=b.getBoundingClientRect(), pad=parseFloat(getComputedStyle(root).paddingLeft);
  a.style.margin='0 '+(r.right-x.right-pad)+'px 0 '+(x.left-r.left-pad)+'px';
  a.innerHTML=T.axisHtml(data.timeline.from,data.timeline.to,data.tz,0);
  var end=-1e9; a.querySelectorAll('span').forEach(function(l){var p=l.getBoundingClientRect(); if(p.left<end+6) l.style.visibility='hidden'; else end=p.right});
}
var asks=0, failed=false;
function say(s){data=null; root.textContent=s}
function draw(){
  T.close(root);
  root.innerHTML=o.style!=='unraid'?rows(data.state,data.timeline):window.SpinupTile.html(data.state,data.timeline,{tz:data.tz,hours:o.hours,shade:o.shade,disks:o.disks,show:o.show});
  if(!data.state.trace_ok||data.state.paused){var p=document.createElement('div'); p.className='orange-text'; p.textContent=data.state.paused?'Tracing paused':'Tracing does not work'; root.appendChild(p)}
  if(failed){var f=document.createElement('div'); f.className='orange-text'; f.textContent='No answer since '+T.fmt(data.state.now,data.tz,o.hours<=24); root.appendChild(f)}
  T.attach(root,data.timeline,data.tz,{});
  axis(); fit();
}
function load(){
  if(!o.key){say('The address needs the key: #key=...'); return}
  var ask=++asks;   // only the answer to the latest request counts
  fetch('api/widget?hours='+o.hours,{headers:{'X-API-Key':o.key},cache:'no-store',credentials:'omit'}).then(function(r){
    if(r.status===401) throw new Error('Wrong key');
    if(!r.ok) throw new Error('HTTP '+r.status);
    return r.json();
  }).then(function(d){if(ask===asks){d.tz=d.tz||undefined; data=d; failed=false; draw()}},function(e){
    if(ask!==asks) return;
    if(!data||e.message==='Wrong key') say(e.message==='Wrong key'?'Wrong key':'Spinup Tracer does not answer');
    else{failed=true; draw()}
  });
}
// Only while somebody can see it.
function tick(){clearTimeout(timer); if(document.visibilityState==='visible'){load(); timer=setTimeout(tick,60000)}}
document.addEventListener('visibilitychange',tick);
window.addEventListener('hashchange',function(){read();data=null;tick()});
window.addEventListener('resize',function(){if(data){axis();fit()}});
read(); tick();
})();
