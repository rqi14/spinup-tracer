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
is('unknown container',c('thing','tar -cf x'),['tar'],'!A Docker','Program: tar (packs','!Look');
is('at an interval',c('thing','x',{every_s:1200}),[],'!interval');
is('files on the array',c('thing','x',{apps:{disk2:'appdata'}}),[],'on disk2 (share appdata)','SSD pool');
is('VM',{type:'vm',name:'Windows 11',cmd:'/usr/bin/qemu-system-x86_64'},['qemu'],'Which program inside','!Look','!Program');
is('VM with its disk on the array',{type:'vm',name:'w',apps:{disk1:'domains'}},[],'Files of virtual machines are on disk1','Shut the virtual machine down when');
is('ssh',{type:'ssh',name:'tar, cat',remotes:['ssh (192.0.2.9)']},[],'another computer ran commands','Programs: tar (packs files into one archive, or unpacks them), cat (reads a file).');
is('a share',{type:'program',name:'smbd',remotes:['alice@laptop']},['smbd'],'A computer on your network','!Look');
is('a share, an address twice',{type:'program',name:'nfsd',remotes:['192.0.2.4','192.0.2.4:845']},[],'A computer on your network opened');
is('a plugin',{type:'plugin',name:'some.plugin',cmd:'/bin/bash /x'},[],'!bash');
is('a plugin with one job',{type:'plugin',name:'ca.mover.tuning',cmds:['rsync -a x y']},['rsync'],'It starts the mover','!rsync');
is('a guess',{type:'container',name:'jellyfin',noio:true,cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -i x']},['ffmpeg'],'This is a guess','!Jellyfin was');
is('nothing known but that it wrote',{type:'container',name:'thing',cmds:['python x.py'],write:true},['python'],'It wrote to the disk.','!python');
is('nothing was read',{type:'unknown',name:'',noio:true},[],'could not be seen','although nothing was read','!Scrutiny');
if(W.html({type:'program',name:'zzz'},['zzz'])!==''){bad++; console.log('FAIL nothing known, nothing said')}
is('Plex plays',c('Plex-Media-Server','/usr/lib/plexmediaserver/Plex Transcoder -codec:0 h264 -segment_list x'),['Plex Transcoder'],'while someone was playing','!Settings >');
is('Plex scans',c('plex','/usr/lib/plexmediaserver/Plex Media Scanner --scan --refresh --section 1',{hours:at(4)}),[],'looking through your library folders','Library scan interval');
is('Plex, only the name',c('binhex-plex',''),['Plex Transcoder'],'does not show which');
is('Jellyfin plays',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -analyzeduration 200M -probesize 1G -i file:"/media/a.mkv"'),['ffmpeg'],'converting a video or song for someone','!Dashboard >');
is('Jellyfin previews',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -threads 1 -i file:"/media/a.mkv"'),['ffmpeg'],'preview pictures','trickplay image extraction','!Scan Media Library');
is('Top causes: last seen; the defaults of a task',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x',{hours:at(19)}),[],'Last seen: Jellyfin','the times below are the defaults');
is('a single wake-up',c('jellyfin','',{cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x']}),[],'!Last seen');
is('Immich, no command line',c('immich_server',''),['ffmpeg'],'This is Immich. The record does not show');
is('Immich, its database',c('immich_postgres','postgres: walwriter'),['postgres'],'postgres (a database)','!Immich');
is('image instead of a name',{type:'image',name:'lscr.io/linuxserver/sonarr:latest',cmd:'/app/sonarr/bin/ffprobe -i x'},['ffprobe'],'Sonarr was opening a video','Analyse video files');
is('Plex as a plugin',{type:'program',name:'Plex Media Scan',cmd:'/usr/lib/plexmediaserver/Plex Media Scanner --analyze'},[],'examining a media file');
is('ffmpeg of the server',{type:'program',name:'ffmpeg',cmd:'ffmpeg -analyzeduration 1 -probesize 1'},['ffmpeg'],'converts or plays','!Jellyfin');
is('app with its files on the array',c('sonarr','/app/sonarr/bin/Sonarr -nobrowser',{apps:{disk3:'appdata'}}),['Sonarr'],'does not show which','on disk3 (share appdata)','!After Manual Refresh');
is('app, but not what it did',c('sonarr','/app/sonarr/bin/Sonarr -nobrowser'),['Sonarr'],'does not show which','!Settings >');
is('a database named after the app',c('PostgreSQL_Immich','postgres: walwriter'),['postgres'],'!This is Immich');
is('a backup of an app is not the app',{type:'plugin',name:'appdata.backup',cmd:'tar -cf /mnt/disk1/x.tar /mnt/user/appdata/jellyfin'},['tar'],'tar (packs','!Jellyfin');
is('a copy of an app',c('restic','restic backup /appdata/sonarr'),['restic'],'!Sonarr');
is('a program with its script',{type:'program',name:'python3',cmd:'python3 -u -m homeassistant --config /config'},[],'Home Assistant');
is('the mover',{type:'script',name:'mover',cmd:'/bin/bash /usr/local/sbin/mover start'},[],'This is normal');
is('a script of that name',{type:'script',name:'move-photos.sh',cmd:'/bin/bash /mnt/user/move-photos.sh'},[],'!This is normal');
is('a wake-up without a command',c('plex','/usr/lib/plexmediaserver/Plex Transcoder -f dash',{cmds:[]}),[],'does not show','!playing');
if(W.mainHour({hours:at(3).map(n=>n/3)})!==3){bad++; console.log('FAIL three times at the same hour')}
for(const a of window.SpinupApps){   // every expression is valid, and quick with a long name that nearly fits
  const t=Date.now(); for(const r of [a.ctr,a.prog,...a.is.map(i=>i.when)]) new RegExp(r,'i').test(a.app.toLowerCase()+'1'.repeat(60)+'!');
  if(Date.now()-t>200||a.is.some(i=>!i.say)){bad++; console.log('FAIL entry of '+a.app)}
}
const p=W.plainHtml({type:'container',who:'Container jellyfin',cmd:'ffmpeg -loglevel error -i <b>'}); if(!p.includes('trickplay')||p.includes('<b>')){bad++; console.log('FAIL pop-up '+p)}
console.log(bad?bad+' failed':'words: all passed'); process.exit(bad?1:0);
