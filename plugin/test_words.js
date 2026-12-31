// The plain words for causes, and the common apps. node plugin/test_words.js
const fs=require('fs'), vm=require('vm'), dir=__dirname+'/usr/local/emhttp/plugins/spinuptracer/include/';
const window={}, ctx=vm.createContext({window,document:{addEventListener(){}},console});
for(const f of ['timeline','apps','words']) vm.runInContext(fs.readFileSync(dir+f+'.js','utf8'),ctx,{filename:f});
const W=window.SpinupWords; let bad=0;
function is(what,x,progs,...want){   // each a part of the text, "!" in front: must not be in it
  const e=W.explain(x,progs), t=e.what.join(' ')+' | '+e.todo.join(' ');
  const miss=want.filter(w=>w[0]==='!'?t.includes(w.slice(1)):!t.includes(w)); if(miss.length) bad++;
  console.log((miss.length?'FAIL ':'ok   ')+what+(miss.length?'\n       wanted '+JSON.stringify(miss)+'\n       in '+t:''));
}
const c=(name,cmd,o)=>Object.assign({type:'container',name,cmd},o), at=h=>Array.from({length:24},(_,i)=>i===h?9:0);
is('unknown container',c('thing','tar -cf x'),['tar'],'!A Docker','Programs seen: tar (packs','!Look');
is('at an interval',c('thing','x',{every_s:1200}),[],'!interval');
is('files on the array',c('thing','x',{apps:{disk2:'appdata'}}),[],'on disk2 (share appdata)','SSD pool');
is('VM',{type:'vm',name:'Windows 11',cmd:'/usr/bin/qemu-system-x86_64'},['qemu'],'Which program inside','!Look','!Program');
is('VM with its disk on the array',{type:'vm',name:'w',apps:{disk1:'domains'}},[],'files of virtual machines on disk1','Shut the virtual machine down when');
is('ssh',{type:'ssh',name:'tar, cat',remotes:['ssh (192.0.2.9)']},[],'!another computer','Programs seen: tar (packs files into one archive, or unpacks them), cat (reads a file, or writes one).');
is('a share',{type:'program',name:'smbd',remotes:['alice@laptop']},['smbd'],'!smbd');
is('a share, an address twice',{type:'program',name:'nfsd',remotes:['192.0.2.4','192.0.2.4:845']},[],'!nfsd');
is('a plugin',{type:'plugin',name:'some.plugin',cmd:'/bin/bash /x'},[],'!bash');
is('a plugin with one job',{type:'plugin',name:'ca.mover.tuning',cmds:['rsync -a x y']},['rsync'],'It starts the mover','!rsync');
is('a guess',{type:'container',name:'jellyfin',noio:true,cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -i x']},['ffmpeg'],'This is a guess','!Jellyfin was');
is('nothing known but that it wrote',{type:'container',name:'thing',cmds:['python x.py'],write:true},['python'],'!python');
is('nothing was read',{type:'unknown',name:'',noio:true,cmds:[]},[],'no reading or writing was seen','!Scrutiny');
if(W.html({type:'program',name:'zzz'},['zzz'])!==''){bad++; console.log('FAIL nothing known, nothing said')}
is('Plex plays',c('Plex-Media-Server','/usr/lib/plexmediaserver/Plex Transcoder -codec:0 h264 -segment_list x'),['Plex Transcoder'],'while someone was playing','!Settings >');
is('Plex scans',c('plex','/usr/lib/plexmediaserver/Plex Media Scanner --scan --refresh --section 1',{hours:at(4)}),[],'looking through your library folders','!Settings >');
is('Plex, only the name',c('binhex-plex',''),['Plex Transcoder'],'for someone watching, or to look for');
is('Jellyfin plays',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -analyzeduration 200M -probesize 1G -i file:"/media/a.mkv"'),['ffmpeg'],'converting a video or song for someone','!Dashboard >');
is('Jellyfin previews',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -threads 1 -i file:"/media/a.mkv"'),['ffmpeg'],'preview pictures','trickplay image extraction','!Scan Media Library');
is('Top causes: last seen',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x',{hours:at(19)}),[],'Last seen: in the background, Jellyfin','!default','!mostly');
is('a single wake-up',c('jellyfin','',{cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x']}),[],'!Last seen');
is('Immich, no command line',c('immich_server',''),['ffmpeg'],'This is Immich. What it was doing is not known.');
is('Immich, its database',c('immich_postgres','postgres: walwriter'),['postgres'],'postgres (a database)','!Immich');
is('image instead of a name',{type:'image',name:'lscr.io/linuxserver/sonarr:latest',cmd:'/app/sonarr/bin/ffprobe -i x'},['ffprobe'],'Sonarr was opening a video','Analyse video files');
is('Plex as a plugin',{type:'program',name:'Plex Media Scan',cmd:'/usr/lib/plexmediaserver/Plex Media Scanner --analyze'},[],'examining a media file');
is('ffmpeg of the server',{type:'program',name:'ffmpeg',cmd:'ffmpeg -analyzeduration 1 -probesize 1'},['ffmpeg'],'converts or plays','!Jellyfin');
is('app with its files on the array',c('sonarr','/app/sonarr/bin/Sonarr -nobrowser',{apps:{disk3:'appdata'}}),['Sonarr'],'or saving its own data','on disk3 (share appdata)','!After Manual Refresh');
is('app, but not what it did',c('sonarr','/app/sonarr/bin/Sonarr -nobrowser'),['Sonarr'],'or saving its own data','!Settings >');
is('a database named after the app',c('PostgreSQL_Immich','postgres: walwriter'),['postgres'],'!This is Immich');
is('a backup of an app is not the app',{type:'plugin',name:'appdata.backup',cmd:'tar -cf /mnt/disk1/x.tar /mnt/user/appdata/jellyfin'},['tar'],'a backup of your containers','!Jellyfin');
is('a copy of an app',c('restic','restic backup /appdata/sonarr'),['restic'],'!Sonarr');
is('a program with its script',{type:'program',name:'python3',cmd:'python3 -u -m homeassistant --config /config'},[],'Home Assistant');
is('the mover',{type:'script',name:'mover',cmd:'/bin/bash /usr/local/sbin/mover start'},[],'How often it runs');
is('a script of that name',{type:'script',name:'move-photos.sh',cmd:'/bin/bash /mnt/user/move-photos.sh'},[],'!How often it runs');
is('a wake-up without a command',c('plex','/usr/lib/plexmediaserver/Plex Transcoder -f dash',{cmds:[]}),[],'is not known','!playing');
is('many commands of one computer',{type:'ssh',name:'basic commands',cmd:'rm -f x',uses:40},[],'Many small commands','!deletes files','!Program');
is('a single wake-up by such a command',{type:'ssh',name:'basic commands',cmds:['rm -f x']},['rm'],'Program: rm','!last one','!counted together');
is('one list for a wake-up',{type:'ssh',name:'mkdir, chown',cmds:['cat x']},['cat'],'Programs: mkdir (creates folders), chown (changes who owns a file), cat (reads a file, or writes one).');
is('Unknown, in Top causes',{type:'unknown',name:'',noio:true},[],'!although','!used disks');
is('a guess in Top causes',c('thing','tar x',{noio:true}),['tar'],'Its latest wake-up is a guess');
is('a helper of an app',c('exportarr-for-sonarr','x'),[],'!This is Sonarr');
is('Emby itself, with its arguments',c('emby','/app/emby/bin/EmbyServer -ffprobe /app/emby/bin/ffprobe -restartexitcode 3'),[],'scanning the library','!new or changed');
is('Jellyfin itself, with its arguments',c('jellyfin','/usr/bin/jellyfin --ffmpeg=/usr/lib/jellyfin-ffmpeg/ffmpeg'),[],'Jellyfin was reading for someone');
is('SABnzbd that only wrote',c('sabnzbd','',{cmds:['7zz x y'],write:true}),[],'unpacking','!Temporary Download');
const job={name:'RefreshLibrary',at:'03:15',days:1,start:1,end:2}, own='/jellyfin/jellyfin';
is('a task was running',c('jellyfin','',{cmds:[own],runs:[job,job,{name:'CleanLogs',every:60}]}),[],'Jellyfin was reading','Around that time Jellyfin ran its task "Scan Media Library". That may be the reason.','!CleanLogs');
is('a task was running, but somebody was watching',c('jellyfin','',{cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -analyzeduration 200M -probesize 1G -i x'],runs:[job]}),[],'someone who was playing','!Around that time');
is('what is set',c('jellyfin',own,{tasks:[job]}),[],'Scheduled in Jellyfin: "Scan Media Library" (daily at 03:15).');
is('by its schedule',c('radarr','',{cmds:['/app/radarr/bin/Radarr'],runs:[{name:'RefreshMovie',every:1440,sched:true}]}),[],'ran its task "Refresh Movie", as scheduled (every day).');
const butler=[{name:'Butler',at:'23:00',to:'04:00',days:1}], pms=k=>c('plex','',{cmds:['/usr/lib/plexmediaserver/Plex Media Server'],tasks:butler,clock:k});
is('Plex in its maintenance, past midnight',pms('01:20'),[],'within the time that is set for "Scheduled Tasks" (daily between 23:00 and 04:00)');
is('Plex, outside of it',pms('12:20'),[],'!within the time');
is('Bazarr, by hand only',c('bazarr','python /app/bazarr/bin/bazarr/main.py',{tasks:[{name:'DiskIndex.sonarr'}]}),[],'!Scheduled in');
is('several tasks at one time',c('jellyfin',own,{tasks:[job,{name:'KeyframeExtraction',at:'03:15',days:1},{name:'AudioNormalization',every:1440}]}),[],'"Scan Media Library", "Keyframe Extractor" (daily at 03:15); "Audio Normalization" (every day).');
is('files on two disks',c('sonarr','x',{apps:{disk1:'appdata',disk2:'system'}}),[],'disk1 (share appdata), disk2 (share system)','these disks');
is('the advice of the app as well',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x',{apps:{disk1:'appdata'}}),[],'share appdata','trickplay image extraction');
if(!/recording was paused/.test(window.SpinupTimeline.noCause('tracing was paused; not attributed'))||!/in a moment/.test(window.SpinupTimeline.noCause('just woke up, the cause follows in a moment'))){bad++; console.log('FAIL why there is no cause')}
is('playing and a task',c('jellyfin','',{cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -analyzeduration 200M -probesize 1G -i x',own],runs:[job]}),[],'Around that time');
const hrs=o=>Array.from({length:24},(_,i)=>o[i]||0);
for(const [o,want] of [[{3:3},'03:00–04:00'],[{3:3,4:3},'03:00–05:00'],[{23:3,0:4},'23:00–01:00'],[{2:1,21:1},'']]) if(W.mainTime({hours:hrs(o)})!==want){bad++; console.log('FAIL hours '+want+' '+W.mainTime({hours:hrs(o)}))}
if(W.mainTime({hours:at(3).map(n=>n/3)})!=='03:00–04:00'){bad++; console.log('FAIL three times at the same hour')}
for(const a of window.SpinupApps){   // every expression is valid, and quick with a long name that nearly fits
  const t=Date.now(); for(const r of [a.ctr,a.prog,...a.is.map(i=>i.when)]) new RegExp(r,'i').test(a.app.toLowerCase()+'1'.repeat(60)+'!');
  if(Date.now()-t>200||a.is.some(i=>!i.say)){bad++; console.log('FAIL entry of '+a.app)}
}
const p=W.plainHtml({type:'container',who:'Container jellyfin',cmd:'ffmpeg -loglevel error -i <b>'}); if(!p.includes('trickplay')||p.includes('<b>')){bad++; console.log('FAIL pop-up '+p)}
console.log(bad?bad+' failed':'words: all passed'); process.exit(bad?1:0);
