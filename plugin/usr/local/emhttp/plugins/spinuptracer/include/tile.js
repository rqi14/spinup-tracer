/* What the tile on Unraid's dashboard and the widget for other dashboards (widget.html) show: how much the disks slept, and
 * a row per disk. Needs timeline.js. Text taken from the API is only ever inserted with esc(). */
(function(){
var T=window.SpinupTimeline, E=T.esc, S=':is(#spinuptracer-dashboard,#st-widget) ';   // as strong as an id, against the themes
var css=[
'.st-row{margin:6px 0 10px}',
'.st-top{display:flex;flex-wrap:wrap;gap:4px 10px;align-items:baseline}',
'.st-mut{opacity:.65;font-size:.9em}',
'.st-slept{margin-left:auto;font-weight:bold}',
'.st-foot{display:flex;gap:10px;align-items:baseline;margin-top:2px;line-height:1.5}',
'.st-last{flex:1 1 0;width:0;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}',
'.st-foot .st-trend{flex:none;font-size:.9em}',
'.st-sum{display:flex;gap:12px;align-items:center;margin:0 0 12px;line-height:1.5}',
'.st-sum b{font-size:2.4em;line-height:1}',
/* Small text: mixed with the colour of the text around it, so that it is lighter on dark themes and darker on light ones. */
'.st-up{color:color-mix(in srgb,var(--green-800,#4f8a10) 65%,currentColor)}',
'.st-down{color:color-mix(in srgb,var(--orange-300,#e68a00) 80%,currentColor)}',
'.stl-axis{margin-top:2px}'];
if(document.head&&!document.getElementById('st-tile-style')){
  var el=document.createElement('style'); el.id='st-tile-style'; el.textContent=css.map(function(r){return S+r}).join('\n'); document.head.appendChild(el);
}

// "18 h 16 min", or "5 d 3 h".
function span(s){
  var m=Math.round(s/60), h=Math.floor(m/60);
  return h>=48?Math.floor(h/24)+' d '+h%24+' h':(h?h+' h ':'')+m%60+' min';
}
// More or less than usual: up, down or neither.
function trend(diff,small,text,hours){
  var c=Math.abs(diff)<small?'':diff>0?'st-up':'st-down';
  return '<span class="st-trend '+(c||'st-mut')+'" title="Compared with the '+Math.round(Math.max(7,hours/24))+' days before">'+(c?(diff>0?'\u25b2 ':'\u25bc ')+E(text):'as usual')+'</span>';
}
function range(hours){return hours%24||hours===24?hours+(hours===1?' hour':' hours'):hours/24+' days'}
// How much of the time the disks slept, all of them together. Without a trend when that is not known for each.
function sumHtml(l,hours){
  var n=0, now=0, was=0, known=true;
  l.forEach(function(d){if(d.seen_s>0){n++; now+=d.slept_s/d.seen_s; if(d.usual==null) known=false; else was+=d.usual}});
  if(!n) return '';
  now=Math.round(now/n*100); was=Math.round(was/n*100);
  return '<div class="st-sum"><b>'+now+'%</b><span>asleep in the last '+range(hours)+(known?'<br>'+trend(now-was,1,Math.abs(now-was)+' pp from the usual '+was+'%',hours):'')+'</span></div>';
}

// st = /api/state, tl = /api/timeline, o = {tz, hours, shade, disks: only these, show: what to show, default all of
// {summary, disk (the line above each bar), last (the line below), axis}}.
function html(st,tl,o){
  var show=o.show||{summary:1,disk:1,last:1,axis:1}, disks=st.disks||{}, today=T.dayStart(st.now||tl.to,o.tz);
  var list=T.names(disks).filter(function(n){return !o.disks||o.disks.indexOf(n)>=0}), of=function(n){return (tl.disks&&tl.disks[n])||{segments:[],wakes:[]}};
  var rows=list.map(function(n){
    var d=disks[n], dk=of(n), wakes=dk.wakes||[], bar=T.barHtml(dk,tl.from,tl.to,o.tz,true,n,o.shade), top='', foot='';
    var slept=dk.seen_s>0?'<span class="st-slept">slept '+span(dk.slept_s)+'</span>':'';
    if(show.disk) top='<div class="st-top"><b>'+E(n)+'</b>'+T.stateHtml(d.state)
      +'<span class="st-mut">'+(d.since?'since '+E(T.fmt(d.since,o.tz,st.now-d.since<86400)):'')+' \u00b7 '+T.count(wakes.filter(function(w){return w.t>=today}).length,'wake-up')+(tl.from>today?' in '+range(o.hours):' today')+'</span>'+slept+'</div>';
    if(show.last){
      var w=wakes[wakes.length-1], diff=dk.slept_s-dk.usual*dk.seen_s;
      foot='<div class="st-foot"><div class="st-last st-mut" title="'+E(w?w.summary:'')+'">'+E(w?T.fmt(w.t,o.tz,o.hours<=24)+' '+(w.who||w.summary||'last wake-up'):'no wake-ups in the last '+range(o.hours))+'</div>'
        +(slept&&dk.usual!=null?trend(diff,o.hours*75,span(Math.abs(diff))+' vs. usual',o.hours):'')+'</div>';
    }
    // Without the line above it, the name goes in front of the bar.
    return '<div class="st-row">'+top+(top?bar:'<div class="stl-row"><span class="stl-name" title="'+E(n)+'">'+E(n)+'</span>'+bar+'</div>')+foot+'</div>';
  }).join('');
  return (show.summary?sumHtml(list.map(of),o.hours):'')+(rows||'<span class="st-mut">No spinning disks tracked.</span>')
    +(show.axis&&rows?T.axisHtml(tl.from,tl.to,o.tz,show.disk?0:80):'');
}
window.SpinupTile={html:html,range:range};
})();
