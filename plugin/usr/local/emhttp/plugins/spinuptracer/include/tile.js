/* What the tile on Unraid's dashboard and the widget for other dashboards (widget.html) show: how much the disks slept, and
 * a row per disk. Needs timeline.js. Text taken from the API is only ever inserted with esc(). */
(function(){
var T=window.SpinupTimeline, E=T.esc, span=T.span, S=':is(#spinuptracer-dashboard,#st-widget,#dw-sum) ';   // as strong as an id, against the themes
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
'.st-row .stl-wrap{margin-top:4px}',
'.st-few .stl-row{margin:5px 0;align-items:center}',
'.st-few .stl-name{line-height:1.3}',
'.st-few .st-pct{flex:none;width:2.8em;text-align:right;font-variant-numeric:tabular-nums}',
'.stl-axis{margin-top:2px}'];
if(document.head&&!document.getElementById('st-tile-style')){
  var el=document.createElement('style'); el.id='st-tile-style'; el.textContent=css.map(function(r){return S+r}).join('\n'); document.head.appendChild(el);
}

// More or less than usual: up, down or neither.
function trend(diff,small,text,hours){
  var c=Math.abs(diff)<small?'':diff>0?'stl-asleep':'stl-awake';
  return '<span class="st-trend '+(c||'st-mut')+'" title="Compared with the '+Math.round(Math.max(7,hours/24))+' days before">'+(c?(diff>0?'\u25b2 ':'\u25bc ')+E(text):'as usual')+'</span>';
}
function range(hours){return hours%24||hours===24?hours+(hours===1?' hour':' hours'):hours/24+' days'}
// How much of the time the disks slept, all of them together. Without a trend when that is not known for each.
function sumHtml(l,hours){
  var n=0, now=0, was=0, known=true, seen=0;
  l.forEach(function(d){if(d.seen_s>0){n++; seen=Math.max(seen,d.seen_s); now+=d.slept_s/d.seen_s; if(d.usual==null) known=false; else was+=d.usual}});
  if(!n) return '';
  now=Math.round(now/n*100); was=Math.round(was/n*100);
  return '<div class="st-sum"><b>'+now+'%</b><span>asleep in the '+(seen<hours*3240?span(seen)+' recorded so far':'last '+range(hours))+(known?'<br>'+trend(now-was,1,T.count(Math.abs(now-was),'point')+' vs. the usual '+was+'%',hours):'')+'</span></div>';
}

// st = /api/state, tl = /api/timeline, o = {tz, hours, shade, disks: only these, show: what to show, default all of
// {summary, disk (the line above each bar), last (the line below), axis}, rows: 'full', 'compact' or by the number of disks}.
function html(st,tl,o){
  var show=o.show||{summary:1,disk:1,last:1,axis:1}, disks=st.disks||{}, today=T.dayStart(st.now||tl.to,o.tz);
  var list=T.names(disks).filter(function(n){return !o.disks||o.disks.indexOf(n)>=0}), of=function(n){return (tl.disks&&tl.disks[n])||{segments:[],wakes:[]}};
  var few=o.rows==='compact'||o.rows!=='full'&&!o.show&&list.length>6;   // one line for each disk
  if(few) return (show.summary?sumHtml(list.map(of),o.hours):'')+'<div class="st-few" style="'+T.nameCol(list)+'">'+list.map(function(n){
      var d=of(n), w=(d.wakes||[]).slice(-1)[0];
      return '<div class="stl-row"><span class="stl-name'+(disks[n].state==='awake'?' stl-awake':'')+'" title="'+E(n+': '+(disks[n].state||'unknown')+(w?', latest wake-up '+T.when(w.t,st.now||tl.to,o.tz)+' '+(w.who||T.noCause(w.summary||'')):''))+'">'+E(n)+'</span>'
        +T.barHtml(d,tl.from,tl.to,o.tz,true,n,o.shade)+'<span class="st-pct" title="Part of the time asleep">'+(d.seen_s>0?Math.round(100*d.slept_s/d.seen_s)+'%':'-')+'</span></div>'}).join('')
    +'<div style="margin-right:calc(2.8em + 10px)">'+T.axisHtml(tl.from,tl.to,o.tz,'calc(var(--stl-n) + 10px)')+'</div></div>';
  var rows=list.map(function(n){
    var d=disks[n], dk=of(n), wakes=dk.wakes||[], bar=T.barHtml(dk,tl.from,tl.to,o.tz,true,n,o.shade), top='', foot='';
    var slept=dk.seen_s>0?'<span class="st-slept">slept '+span(dk.slept_s)+'</span>':'';
    if(show.disk) top='<div class="st-top"><b>'+E(n)+'</b>'+T.stateHtml(d.state)
      +'<span class="st-mut">'+(d.since?'since '+E(T.fmt(d.since,o.tz,st.now-d.since<86400)):'')+' \u00b7 '+T.count(wakes.filter(function(w){return w.t>=today}).length,'wake-up')+(tl.from>today?' in '+range(o.hours):' today')+'</span>'+slept+'</div>';
    if(show.last){
      var w=wakes[wakes.length-1], diff=dk.slept_s-dk.usual*dk.seen_s;
      foot='<div class="st-foot"><div class="st-last st-mut" title="'+E(w?w.who||T.noCause(w.summary||''):'')+'">'+E(w?T.fmt(w.t,o.tz,o.hours<=24)+' '+(w.who||T.noCause(w.summary||'')):'no wake-ups in the last '+range(o.hours))+'</div>'
        +(slept&&dk.usual!=null?trend(diff,o.hours*75,span(Math.abs(diff))+' vs. usual',o.hours):'')+'</div>';
    }
    // Without the line above it, the name goes in front of the bar.
    return '<div class="st-row">'+top+(top?bar:'<div class="stl-row"><span class="stl-name" title="'+E(n)+'">'+E(n)+'</span>'+bar+'</div>')+foot+'</div>';
  }).join('');
  return (show.summary?sumHtml(list.map(of),o.hours):'')+(rows||'<span class="st-mut">No spinning disks tracked.</span>')
    +(show.axis&&rows?T.axisHtml(tl.from,tl.to,o.tz,show.disk?'0':'calc(var(--stl-n,70px) + 10px)'):'');
}
window.SpinupTile={html:html,range:range,sumHtml:sumHtml};
})();
