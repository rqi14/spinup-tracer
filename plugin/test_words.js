// The plain words for causes, and the common apps. node plugin/test_words.js
const fs=require('fs'), vm=require('vm'), dir=__dirname+'/usr/local/emhttp/plugins/spinuptracer/include/';
const window={}, ctx=vm.createContext({window,document:{addEventListener(){}},console});
for(const f of ['timeline','apps','words']) vm.runInContext(fs.readFileSync(dir+f+'.js','utf8'),ctx,{filename:f});
const W=window.SpinupWords; let bad=0;
function is(what,x,progs,...want){   // each a part of the text, "!" in front: must not be in it
  const cut=s=>s&&s.slice(0,200); x=Object.assign({},x,x.cmd&&{cmd:cut(x.cmd)},x.cmds&&{cmds:x.cmds.map(cut)});   // as recorded, see shortCmd
  const e=W.explain(x,progs), t=e.what.join(' ')+' | '+(e.list||[]).map(s=>s[0]).join(' ')+' | '+e.todo.join(' ');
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
is('a plugin with one job',{type:'plugin',name:'ca.mover.tuning',cmds:['rsync -a x y']},['rsync'],'moving or copying files','!rsync');
is('a guess',{type:'container',name:'jellyfin',noio:true,cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -i x']},['ffmpeg'],'This is a guess','!Jellyfin was');
is('nothing known but that it wrote',{type:'container',name:'thing',cmds:['python x.py'],write:true},['python'],'!python');
is('nothing was read',{type:'unknown',name:'',noio:true,cmds:[]},[],'no reading or writing was seen','!Scrutiny');
if(W.html({type:'program',name:'zzz'},['zzz'])!==''){bad++; console.log('FAIL nothing known, nothing said')}
is('Plex plays',c('Plex-Media-Server','/usr/lib/plexmediaserver/Plex Transcoder -codec:0 h264 -segment_list x'),['Plex Transcoder'],'while someone was playing','!Settings >');
is('Plex scans',c('plex','/usr/lib/plexmediaserver/Plex Media Scanner --scan --refresh --section 1',{hours:at(4)}),[],'looking through your library folders','!Settings >');
is('Plex, only the name',c('binhex-plex',''),['Plex Transcoder'],'for someone watching, or to look for');
is('Jellyfin plays',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -analyzeduration 200M -probesize 1G -i file:"/media/a.mkv"'),['ffmpeg'],'repackaging a video or song for someone','!Dashboard >');
is('Jellyfin previews',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -threads 1 -i file:"/media/a.mkv"'),['ffmpeg'],'preview pictures','trickplay image extraction','!Scan Media Library');
is('Top causes: last seen',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x',{hours:at(19)}),[],'Last seen: in the background, Jellyfin','!default','!mostly');
is('a single wake-up',c('jellyfin','',{cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x']}),[],'!Last seen');
is('Immich, no command line',c('immich_server',''),['ffmpeg'],'What it was doing is not known.');
is('Immich, its database',c('immich_postgres','postgres: walwriter'),['postgres'],'postgres (a database)','!Immich');
is('image instead of a name',{type:'image',name:'lscr.io/linuxserver/sonarr:latest',cmd:'/app/sonarr/bin/ffprobe -i x'},['ffprobe'],'Sonarr was opening a video','Analyse video files');
is('Plex as a plugin',{type:'program',name:'Plex Media Scan',cmd:'/usr/lib/plexmediaserver/Plex Media Scanner --analyze'},[],'examining a media file');
is('ffmpeg of the server',{type:'program',name:'ffmpeg',cmd:'ffmpeg -analyzeduration 1 -probesize 1'},['ffmpeg'],'converts or copies','!Jellyfin');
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
is('what is set',c('jellyfin',own,{tasks:[job],hours:at(3)}),[],'at the hour at which Jellyfin has scheduled "Scan Media Library" (daily at 03:15).');
is('set, but at another hour',c('jellyfin',own,{tasks:[job],hours:at(21)}),[],'!Scan Media Library');
is('set for a time past midnight',c('plex','x',{tasks:[{name:'Butler',at:'23:00',to:'04:00',days:1}],hours:at(1)}),[],'between 23:00 and 04:00');
is('by its schedule',c('radarr','',{cmds:['/app/radarr/bin/Radarr'],runs:[{name:'RefreshMovie',every:1440,sched:true}]}),[],'ran its task "Refresh Movie", as scheduled (every day).');
const butler=[{name:'Butler',at:'23:00',to:'04:00',days:1}], pms=k=>c('plex','',{cmds:['/usr/lib/plexmediaserver/Plex Media Server'],tasks:butler,clock:k});
is('Plex in its maintenance, past midnight',pms('01:20'),[],'within the time that is set for "Scheduled Tasks" (daily between 23:00 and 04:00)');
is('Plex, outside of it',pms('12:20'),[],'!within the time');
is('Bazarr, by hand only',c('bazarr','python /app/bazarr/bin/bazarr/main.py',{tasks:[{name:'DiskIndex.sonarr'}]}),[],'!scheduled');
is('several tasks at one time',c('jellyfin',own,{tasks:[job,{name:'KeyframeExtraction',at:'03:15',days:1},{name:'AudioNormalization',every:1440}],hours:at(3)}),[],'"Scan Media Library", "Keyframe Extractor" (daily at 03:15).','!Audio Norm');
is('files on two disks',c('sonarr','x',{apps:{disk1:'appdata',disk2:'system'}}),[],'disk1 (share appdata), disk2 (share system)','these disks');
is('the advice of the app as well',c('jellyfin','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i x',{apps:{disk1:'appdata'}}),[],'share appdata','trickplay image extraction');
if(!/recording was paused/.test(window.SpinupTimeline.noCause('tracing was paused; not attributed'))||!/in a moment/.test(window.SpinupTimeline.noCause('just woke up, the cause follows in a moment'))){bad++; console.log('FAIL why there is no cause')}
is('playing and a task',c('jellyfin','',{cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -analyzeduration 200M -probesize 1G -i x',own],runs:[job]}),[],'Around that time');
const hrs=o=>Array.from({length:24},(_,i)=>o[i]||0);
for(const [o,want] of [[{3:3},'03:00–04:00'],[{3:3,4:3},'03:00–05:00'],[{23:3,0:4},'23:00–01:00'],[{2:1,21:1},'']]) if(W.mainTime({hours:hrs(o)})!==want){bad++; console.log('FAIL hours '+want+' '+W.mainTime({hours:hrs(o)}))}
if(W.mainTime({hours:at(3).map(n=>n/3)})!=='03:00–04:00'){bad++; console.log('FAIL three times at the same hour')}
// What is known about wake-ups that people ask about: type, name, command, what started it, file, then what must (not) be said.
const EMH='/usr/local/emhttp/plugins/';
for(const [t,n,cmd,by,file,...want] of [
 ['plugin','recycle.bin','/usr/bin/du -sc /mnt/RecycleBin/User Shares/x','/usr/bin/php '+EMH+'recycle.bin/scripts/get_trashsizes','','adding up the size','Update Recycle Bin Size'],
 ['plugin','recycle.bin','find -P . -mindepth 1 -atime +7 -delete','/bin/bash '+EMH+'recycle.bin/scripts/rc.recycle.bin cron','','removing deleted files','!Update Recycle Bin Size'],
 ['plugin','fix.common.problems','/usr/bin/php '+EMH+'fix.common.problems/scripts/scan.php','','/mnt/disk1/1377164513.tmp','can be written to','Skip tests on spun down'],
 ['plugin','fix.common.problems','/usr/bin/php '+EMH+'fix.common.problems/scripts/scan.php','','/mnt/disk1/media','looks for mistakes','!Skip tests'],
 ['plugin','dynamix.file.integrity','b3sum x','/bin/bash '+EMH+'dynamix.file.integrity/scripts/bunker -Vqj -b3 -n -L /mnt/disk1','','scheduled check','Disk verification schedule'],
 ['plugin','dynamix.file.integrity','b3sum x','/bin/bash '+EMH+'dynamix.file.integrity/scripts/bunker -Aq1 -b3 -f x','','new or changed file','Automatically protect'],
 ['plugin','dynamix.file.integrity','setfattr x','/bin/bash '+EMH+'dynamix.file.integrity/scripts/bunker -aq -b3 -L','','It checks that files are intact','!Settings >'],
 ['plugin','dynamix.cache.dirs','find /mnt/disk1/m -noleaf','','','again and again','turn off'],
 ['plugin','ca.mover.tuning','find /mnt/disk1/appdata -type f','/bin/bash '+EMH+'ca.mover.tuning/age_mover start','','even when there is nothing to move'],
 ['plugin','appdata.backup','tar --diff -P -f /mnt/user/b/x.tar /mnt/cache/appdata/plex','','','reading a finished archive','Verify Backup?'],
 ['plugin','zfs.master','zpool list -v','','','ZFS datasets','Refresh Interval'],
 ['plugin','dynamix','/sbin/btrfs scrub start -B /mnt/disk1','','','for damage'],
 ['plugin','dynamix','/usr/sbin/zpool scrub tank','','','a ZFS disk or pool for damage'],
 ['plugin','dynamix.file.integrity','b3sum x','/bin/bash '+EMH+'dynamix.file.integrity/scripts/bunker -Cqx -b3 -n -f /x/disk1.export.hash','','somebody started on its page','!Settings >'],
 ['program','smbd','','','/mnt/disk1/b/FileHistory/x/PC/Data/C/a','File History'],
 ['program','smbd','','','/mnt/disk2/TM/Mac.sparsebundle/bands/1a','Time Machine'],
 ['program','smbd','','','desktop.ini','showing a folder'],
 ['program','smbd','','','/mnt/disk1/a.mkv','!showing a folder'],
 ['program','rsyslogd','/usr/sbin/rsyslogd','','/mnt/user/system/syslog-192.0.2.4.log','log messages','Syslog Server'],
 ['program','libvirtd','/usr/sbin/libvirtd','','/mnt/disk1/isos/virtio-win.iso','VMs page','remove the ISO'],
 ['program','libvirtd','/usr/sbin/libvirtd','','/mnt/disk1/domains/w/vdisk1.img','VMs page','!ISO'],
 ['system','','','','/mnt/disk1/system/docker/docker.img','keeps your containers','Move the share system'],
 ['script','cloud','restic prune','','','removing old backups'],
 ['script','cloud','rcloneorig --config x mount --allow-other --cache-dir=/mnt/user0/mount_rclone/cache r: /mnt/x','','','cache folder','RcloneCacheShare'],
 ['container','nextcloud','php-fpm: pool www','','/mnt/disk2/nextcloud/nextcloud.log','its log file',"'logfile'",'!Someone was using'],
 ['container','qbittorrent','/usr/bin/qbittorrent-nox','','/mnt/disk1/appdata/q/qBittorrent/BT_backup/ab.fastresume','list of torrents and their progress','appdata folder'],
 ['container','qbit_manage','python3 qbit_manage.py','','','qBit Manage was'],
 ['container','FileBrowser-Quantum','./filebrowser','','','search list'],
 ['container','minio','minio server /data','','/mnt/disk1/s3/.minio.sys/buckets/x','even when nobody uses it'],
 ['container','kopia','/bin/kopia server start','','/mnt/disk1/b/kopia.maintenance.f','between backups'],
 ['container','duplicacy','/root/.duplicacy-web/bin/duplicacy_linux_x64_3.2.3 -log prune -all','','','removing old backups'],
 ['container','sonarr','/app/sonarr/bin/Sonarr','','/mnt/disk1/m/.recycle/sonarr_write_test.txt','testing whether it may write'],
 ['container','bazarr','python3 -u /app/bazarr/bin/bazarr/main.py --no-update','','/mnt/disk3/movies/X/X.mkv','a part of a video','hash calculation'],
 ['container','bazarr','/usr/bin/ffprobe x','','/mnt/disk3/movies/X/X.mkv','its subtitles and sound','!hash calculation'],
 ['container','jellyfin','/usr/bin/jellyfin','','/mnt/disk3/movies/X/poster.jpg','It read a picture'],
 ['container','immich_server','/usr/lib/postgresql/14/bin/pg_dump --dbname x','','','backup of its database'],
 ['container','stash','ffmpeg -v error -y -ss 12 -i /data/a.mp4 -frames:v 1 -','','','making preview pictures'],
 ['container','UrBackup','urbackupsrv run','','','backing up a computer'],
 // command lines as seen in the real programs
 ['script','cloud','rclone --cache-dir=/mnt/user/c mount r: /mnt/x','','','cache folder','RcloneCacheShare'],
 ['script','cloud','rclone mount --vfs-cache-mode full --cache-dir /mnt/cache/c r: /mnt/x --daemon','','','as a folder','!RcloneCacheShare'],
 ['script','b','/usr/bin/python3 /usr/bin/borg check --verify-data /r/bo','','','Borg was checking'],
 ['script','b','/usr/bin/python3 /usr/bin/borg create --stats /r/bo::a1 /d','','','Borg was making a backup'],
 ['script','b','restic --repo=/r/re prune -q','','','removing old backups'],
 ['script','b','restic -r /r/re check --read-data -q','','','for damage'],
 ['container','kopia','kopia maintenance run --full','','/mnt/disk1/b/kopia.maintenance.f','tidying up its backup folder'],
 ['container','x','/usr/local/crashplan/bin/CrashPlanService','','','CrashPlan was'],
 ['container','x','/Roon/app/RoonServer/Appliance/RoonAppliance -watchdogport=40381','','','Roon was'],
 ['container','x','/usr/lib/x86_64-linux-gnu/proxmox-backup/proxmox-backup-proxy','','','Proxmox Backup Server was'],
 ['container','x','dotnet Sportarr.dll','','','Sportarr was'],
 ['container','x','python3 /app/tautulli/Tautulli.py --datadir /config','','','Tautulli keeps'],
 ['container','x','/app/qbittorrent-nox --webui-port=8080','','','qBittorrent was'],
 ['container','x','rtorrent -o import=/etc/rtorrent/.rtlocal.rc','','','rTorrent was'],
 ['container','x','node /usr/local/bin/cross-seed daemon','','','cross-seed was'],
 ['container','x','/opt/venv/bin/python3 /opt/venv/bin/unmanic','','','Unmanic was'],
 ['container','x','/lsiopy/bin/python3 /lsiopy/bin/deluged -c /config -d --loglevel=info','','','Deluge was'],
 ['container','x','/usr/sbin/minidlnad -f /minidlna/minidlna.conf -P /minidlna/minidlna.pid -S','','','MiniDLNA was'],
 ['container','x','duplicacy_web','','','Duplicacy was'],
 // what was seen while the real apps scanned, made pictures and played
 ['container','plex','/usr/lib/plexmediaserver/Plex Transcoder -codec:v h264 -skip_frame:v nokey -i /m/a.mkv -threads 0 -nostats -q 3 -loglevel quiet -filter_complex x','','','preview pictures you see when you jump','Generate video preview thumbnails','!someone watching'],
 ['container','plex','/usr/lib/plexmediaserver/Plex Transcoder -codec:0 h264 -codec:1 ac3 -analyzeduration 20000000 -probesize 20000000 -i /m/a.mkv -segment_list x','','','while someone was playing it'],
 ['container','plex','/usr/lib/plexmediaserver/Plex Media Fingerprinter /media/music/Band/Album/01.flac','','','listening to a song','!video'],
 ['container','plex','/usr/lib/plexmediaserver/Plex Media Server','','/mnt/disk1/media/Big Test (2010)/Big Test (2010).mkv','Direct Play','!saving or deleting'],
 ['container','jellyfin','/usr/bin/jellyfin --ffmpeg=/usr/lib/jellyfin-ffmpeg/ffmpeg','','/mnt/disk1/media/Big Test (2010)/Big Test (2010).mkv','Direct Play','!saving or deleting'],
 ['container','jellyfin','/usr/lib/jellyfin-ffmpeg/ffprobe -analyzeduration 200M -probesize 1G -i file:/m/a.mkv -threads 0 -v warning -print_format json -show_streams','','/mnt/disk1/media/Big Test (2010)/Big Test (2010).mkv','details of a file','!Direct Play'],
 ['container','emby','/system/EmbyServer -programdata /config -ffdetect /bin/ffdetect -ffmpeg /bin/ffmpeg','','/mnt/disk1/media/Big Test (2010)/Big Test (2010).mkv','Direct Play','!saving or deleting'],
 ['container','sonarr','/app/sonarr/bin/Sonarr -nobrowser -data=/config','','/mnt/disk1/tv/Some Show/season01-poster.jpg.part','saving pictures or details','Settings > Metadata'],
 ['container','sonarr','/app/sonarr/bin/Sonarr -nobrowser -data=/config','','/mnt/disk1/tv/Some Show/Season 01/Some Show S01E01-thumb.jpg','saving pictures or details'],
 ['container','radarr','/app/radarr/bin/Radarr -nobrowser -data=/config','','/mnt/disk1/movies/Big Test (2010)/Big Test (2010).nfo','saving pictures or details'],
 ['container','audiobookshelf','/usr/bin/ffmpeg -safe 0 -f concat -i /metadata/cache/items/x/files.txt -y -f mp4 -map 0:a -acodec aac -ac 2 -b:a 128k /metadata/cache/items/x/Album.m4b','','','one M4B file','!listening'],
 ['container','audiobookshelf','/usr/bin/ffmpeg -i /m/01.flac -i /metadata/cache/items/x/ffmetadata.txt -y -map 0:a /m/01.tmp.flac','','','into its audio files'],
 ['container','duplicati','./duplicati-server','','/mnt/disk1/bk/duplicati-b057f987a6b0e42e7b4037954ed7d58a5.dblock.zip','working on its backup files'],
 ['container','photoprism','/usr/bin/perl /usr/bin/exiftool -n -m -api LargeFileSupport -j /media/photos/p1.jpg','','','details of a photo'],
 ['container','photoprism','photoprism index','','','looking through your photos'],
 ['container','lidarr','/app/lidarr/bin/Lidarr -nobrowser -data=/config','','/mnt/disk1/music/Band/Album/01.flac','bringing in a music file'],
 ['container','stash','stash','','/mnt/disk1/media/Big Test (2010)/Big Test (2010).mkv','for someone who was watching it'],
 ['container','netdata','/usr/libexec/netdata/plugins.d/otel-plugin worker ledger --socket /run/x','','','was measuring something'],
 ['container','nextcloud','php /app/www/public/occ app:list','','','the container was starting','!Someone was using'],
 // Seen in the real apps
 ['container','kopia','kopia server start --address 0.0.0.0:51515','','/mnt/disk1/b/kopia.repository.f','between backups'],
 ['container','kopia','kopia snapshot create /media/dl','','/mnt/disk1/b/kopia.maintenance.f','making a backup.'],
 ['container','kopia','kopia restore k0f288c2a /tmp/r','','','getting files back'],
 ['container','kopia','kopia snapshot verify --verify-files-percent=100','','','backups are complete'],
 ['container','duplicacy','/config/bin/duplicacy_linux_x64_3.2.5 -log check -storage backup -a','','','your backups are complete'],
 ['container','duplicacy','/config/bin/duplicacy_linux_x64_3.2.5 -log prune -keep 0:1 -storage backup','','','removing old backups'],
 ['container','duplicacy','/config/bin/duplicacy_linux_x64_3.2.5 -log restore -r 1 -storage backup','','','was getting files back'],
 ['container','minio','/usr/bin/minio server /data','','/mnt/disk1/s3/.minio.sys/tmp/f68fee07-dce6-47ea-8dd4-8e58020e7324x1798780285110974681/part.10','sent to it','!all the time'],
 ['container','minio','/usr/bin/minio server /data','','/mnt/disk1/s3/.minio.sys/buckets/.usage.json/xl.meta','even when nobody uses it'],
 ['container','nextcloud','php occ db:add-missing-indices','','','maintenance commands','!Someone was using'],
 ['container','nextcloud','php occ preview:cleanup','','','maintenance commands'],
 ['container','nextcloud','php occ preview:generate-all','','','making preview pictures'],
 ['container','paperless-ngx','python3 manage.py document_exporter ../export','','','a copy of all your documents'],
 ['container','paperless-ngx-webserver-1','python3 manage.py document_exporter ../export','','','a copy of all your documents'],
 ['container','paperless-ngx','python3 manage.py migrate --skip-checks --no-input','','','maintenance commands'],
 ['container','paperless-ngx','python3 manage.py document_consumer --skip-checks','','','its inbox folder'],
 ['container','paperless-ngx','[celeryd: celery@f78:ForkPoolWorker-1]','','','how you sort documents'],
 ['container','homeassistant','python3 -m homeassistant --config /config','','/mnt/disk1/appdata/ha/home-assistant_v2.db-wal','saving its history, which'],
 ['container','homeassistant','python3 -m homeassistant --config /config','','/mnt/disk1/appdata/ha/backups/Custom_backup_2026.12.4_2027-01-01_05.28_41418554.tar','a backup of itself'],
 ['container','homeassistant','python3 -m homeassistant --config /config','','/mnt/disk1/media/rec.mp4.tmp','camera recording'],
 ['container','pbs','/usr/lib/x86_64-linux-gnu/proxmox-backup/proxmox-backup-proxy','','/mnt/disk1/pbs/host/a/2027-01-01T05:23:09Z/catalog.pcat1.tmp_didx','sent to it'],
 ['container','zoneminder','/usr/sbin/apache2 -k start','','','web page of ZoneMinder'],
 ['container','urbackup','urbackupsrv run','','/mnt/disk1/urbackup/PC1/270101-0101/C/Users/a/Thumbs.db','backing up a computer'],
 ['container','urbackup','urbackupsrv run','','/mnt/disk1/appdata/urbackup/backup_server.db-wal','its own database'],
 ['container','unraid-config-guardian','python src/health_check.py','','','again and again'],
 ['container','metube','python3 app/main.py','','/mnt/disk1/dl/.metube/queue','its own lists'],
 ['container','metube','python3 app/main.py','','','had opened its page'],
 ['container','ersatztv','/usr/local/bin/ffprobe -hide_banner -print_format json -show_format -show_streams -show_chapters -i /media/movies/a.mkv','','','details of a file','!playing'],
 ['container','clamav','clamd --foreground','','/mnt/disk1/appdata/clamav/daily.cld','known viruses'],
 ['container','clamav','clamd --foreground','','/mnt/disk1/media/a.mkv','reading your files'],
 ['container','seafile','/opt/seafile/seafile-server-11.0.13/seafile/bin/seaf-fsck -c /opt/seafile/ccnet','','','for damage'],
 ['container','seafile','python3 /opt/seafile/seafile-server-11.0.13/seahub/thirdpart/bin/gunicorn seahub.wsgi:application','','','showing or storing files'],
 ['container','filebrowser','./filebrowser','','','search list'],
 ['container','filebrowser','filebrowser --config=/config/settings.json','','','for someone','!search list'],
 ['container','rtorrent','rtorrent','','/mnt/disk1/appdata/rtorrent/.session/B3BC6C0E0CE669FD385FF7089CF44516CB1ACCDD.torrent.rtorrent','its list of torrents'],
 ['container','tautulli','python Tautulli.py --datadir /config','','','statistics about Plex'],
 ['container','medusa','python start.py --nolaunch --datadir /config','','','your series folders'],
 ['program','mystack','python3 qbit_manage.py -r','','','tidying up your torrents'],
 ['container','tdarr','/app/Tdarr_Node/runtime/Tdarr_Node_Runtime /app/Tdarr_Node/srcug/rust/scanner-tool-runner/run-scanner-tool.js','','','details of a video'],
 ['container','media_preview_generator','/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel info -skip_frame:v nokey -i /media/movies/a.mkv','','','examining a video'],
 ['container','media_preview_generator','/usr/bin/python3 /usr/local/bin/gunicorn --bind 0.0.0.0:8080 --worker-class gthread','','','looking for videos'],
]) is(t+' '+n+' '+(file||cmd),{type:t,name:n,cmds:cmd?[cmd]:[],parents:by?[by]:[],files:file?[file]:[]},t==='program'?[n]:[],...want);
// A file of the app itself explains nothing when other files were used as well.
is('qBittorrent, a download too',{type:'container',name:'qbittorrent',cmds:['/usr/bin/qbittorrent-nox'],files:['/mnt/disk1/a/BT_backup/ab.fastresume','/mnt/disk1/dl/Big.mkv']},[],'sharing files with','!did not need');
is('Nextcloud, a photo too',{type:'container',name:'nextcloud',cmds:['php-fpm: pool www'],files:['/mnt/disk1/nc/a/files/p.jpg','/mnt/disk1/nc/nextcloud.log']},[],'Someone was using','!did not need');
// Nothing was read: only who asks the disk itself is named, and it stays a guess.
const smart=(t,n,cmd,by)=>({type:t,name:n,noio:true,cmds:[cmd],parents:by||[]});
is('the Unraid API',smart('plugin','unraid-api','smartctl -a -j /dev/sdb',['/bin/sh -c smartctl -a -j /dev/sdb;','node /usr/local/unraid-api/dist/main.js']),['smartctl'],'Home Assistant','This is a guess');
is('Scrutiny asks',smart('container','scrutiny','smartctl --xall --json /dev/sdb'),['smartctl'],'Scrutiny was asking','This is a guess','COLLECTOR_CRON_SCHEDULE');
is('the smartctl exporter asks',smart('container','smartctl-exporter','smartctl --json --scan'),['smartctl'],'looking for disks to monitor','This is a guess');
is('Dash. asks',smart('container','dashdot','smartctl -a -j /dev/sda',['node server/dist/index.cjs']),['smartctl'],'Dash. was','This is a guess');
is('Glances asks',smart('container','glances','smartctl -d sat --all /dev/sda'),['smartctl'],'Glances was asking','This is a guess');
is('Telegraf in some container',smart('container','mystack','/usr/sbin/smartctl --info --health --attributes --tolerance=verypermissive -n never --format=brief /dev/sda'),['smartctl'],'Telegraf was asking');
is('a plugin that only ran',smart('plugin','dynamix.cache.dirs','find x'),['find'],'This is a guess','!Folder Caching');
is('ffmpeg of somebody else',{type:'container',name:'jellyfin',cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -nostdin -v error -i a'],from:['sh -c x']},[],'Jellyfin itself did not start this','!watching');
is('ffmpeg, nobody knows from whom',{type:'container',name:'jellyfin',cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -nostdin -v error -i a'],from:[]},[],'What started them was not recorded','!did not start');
is('preview pictures, parent not on record',{type:'container',name:'jellyfin',cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -loglevel error -i a'],from:[]},[],'trickplay','!did not start');
is('ffmpeg of its own',{type:'container',name:'jellyfin',cmds:['/usr/lib/jellyfin-ffmpeg/ffmpeg -nostdin -v error -i a'],from:['/usr/bin/jellyfin --ffmpeg=x']},[],'working on a video');
is('image that wrote too',{type:'image',name:'linuxserver/jellyfin',cmd:'/usr/lib/jellyfin-ffmpeg/ffprobe -v error -count_packets a',awake_per_disk:{disk1:2,parity:2}},[],'It also wrote files');
is('image that only read',{type:'image',name:'linuxserver/jellyfin',cmd:'/usr/lib/jellyfin-ffmpeg/ffprobe -v error -count_packets a',awake_per_disk:{disk1:2}},[],'count its pictures','!It also wrote');
is('VM page looks a file up',{type:'web',name:'',cmds:['php-fpm: pool www'],files:['/mnt/disk1/domains/a/vdisk1.img'],ops:['OPEN']},[],'belongs to a virtual machine');
is('a write is not the VM page',{type:'web',name:'',cmds:['dd of=/x'],files:['/mnt/disk1/domains/a/vdisk1.img'],write:true},['dd'],'!virtual machine');
is('flash backup',{type:'script',name:'flash_backup',cmds:['rsync -a']},['rsync'],'backup of its flash drive');
is('NFS that read',{type:'nfs',name:'1.2.3.4',cmds:[],ops:['OPEN','READ']},[],'It was reading files.');
is('NFS that listed',{type:'nfs',name:'1.2.3.4',cmds:[],ops:['READDIRPLUS']},[],'It was listing folders.');
is('NFS that wrote',{type:'nfs',name:'1.2.3.4',cmds:[],ops:['MKNOD','WRITE'],write:true},[],'It was writing files.');
is('only metadata',{type:'container',name:'x',cmds:[],ops:['META']},[],'!It was');
is('snapshot made on the page of ZFS Master',{type:'plugin',name:'zfs.master',cmds:['zfs program -j tank /usr/local/emhttp/plugins/zfs.master/scripts/zfs_dataset_create_snapshot.lua tank/a x 0']},['zfs'],'on the page of ZFS Master','!again and again');
is('the setting behind a task',c('sonarr','',{cmds:['/app/sonarr/bin/Sonarr'],ops:['OPEN','READ'],runs:[{name:'RefreshSeries',every:720,sched:true}]}),[],'Rescan Series Folder after Refresh');
is('a task, but something was written',c('sonarr','',{cmds:['/app/sonarr/bin/Sonarr'],ops:['WRITE'],write:true,runs:[{name:'RefreshSeries',every:720,sched:true}]}),[],'finished download','!Rescan Series Folder');
is('no task, no setting',c('sonarr','',{cmds:['/app/sonarr/bin/Sonarr'],ops:['OPEN','READ']}),[],'checking your series','!Rescan Series Folder');
is('Tdarr looks around',c('tdarr','',{cmds:['./Tdarr_Server'],ops:['READDIR']}),[],'library folders','Use file system events');
is('Scrutiny',c('scrutiny','',{cmds:['smartctl --xall --json /dev/sdb']}),[],'-n standby');
is('Telegraf leaves them asleep',c('telegraf','',{cmds:['smartctl --info --health --attributes --tolerance=verypermissive -n standby --format=brief /dev/sdb']}),[],'leaves sleeping ones alone','!nocheck');
is('Telegraf does not',c('telegraf','',{cmds:['smartctl --info --health --attributes --tolerance=verypermissive -n never --format=brief /dev/sdb']}),[],'nocheck = "standby"');
is('Tunarr',c('tunarr','',{cmds:['/tunarr/tunarr server'],ops:['READDIR']}),[],'looking through your video or music folders','Scheduled scans');
is('calibre is not Calibre-Web',c('calibre','',{cmds:['/usr/bin/calibre'],ops:['READ']}),[],'calibre was opening your library');
is('Backrest',c('backrest','',{cmds:['/bin/restic backup --json /userdata']}),[],'Backrest was making a backup.');
is('only read',{type:'container',name:'jellyfin',cmds:['/usr/bin/jellyfin --x'],ops:['OPEN','READ']},[],'or it was scanning the library','!deleting');
is('only deleted',{type:'container',name:'jellyfin',cmds:['/usr/bin/jellyfin --x'],ops:['RMDIR','UNLINK'],write:true},[],'Jellyfin was deleting files.','!watching');
is('parity, so it wrote',{type:'container',name:'qbittorrent',cmds:['/app/qbittorrent-nox'],ops:['READ'],write:true},[],'qBittorrent was downloading, or','!sharing');
const fileOp=(name,cmd,file,op,...want)=>is(name+' '+op+' '+file,{type:'container',name,cmds:[cmd],files:[file],ops:[op],write:op==='WRITE'},[],...want);   // a rule by file name, for reading and for writing
fileOp('jellyfin','/usr/bin/jellyfin --x','/m/folder.jpg','READ','It read a picture'); fileOp('jellyfin','/usr/bin/jellyfin --x','/m/folder.jpg','WRITE','saving a picture','!looking through');
fileOp('emby','/app/emby/EmbyServer','/m/folder.jpg','READ','Keep a cached copy'); fileOp('emby','/app/emby/EmbyServer','/m/folder.jpg','WRITE','saving a picture','!cached copy');
fileOp('sonarr','/app/Sonarr','/tv/a/.plexmatch','LOOKUP','was checking the small file','!Settings'); fileOp('sonarr','/app/Sonarr','/tv/a/.plexmatch','WRITE','was writing a small file','Series Plex Match File');
fileOp('home-assistant','python3 -m homeassistant','/config/home-assistant_v2.db','READ','reading its history'); fileOp('home-assistant','python3 -m homeassistant','/config/home-assistant_v2.db','WRITE','saving its history');
is('Plex credits only',{type:'container',name:'plex',cmds:['Plex Media Scanner -C -f x --log-file-suffix  PlexCreditsDetection']},[],'find its credits','!ad video markers');
is('the exporter asks for the health',smart('container','smartctl-exporter','smartctl --json --info --health /dev/sda'),['smartctl'],'exporter was asking');
is('Plex intro only',{type:'container',name:'plex',cmds:['Plex Media Scanner --analyze --server-action intro --item 1']},[],'find its intro','Generate intro','!Generate credits','!Generate ad');
is('Scrutiny, both commands',{type:'container',name:'scrutiny',noio:true,cmds:['smartctl --xall --json /dev/sda']},['smartctl'],'METRICS_SMART_ARGS','METRICS_INFO_ARGS');
is('scrub status',{type:'plugin',name:'dynamix',cmds:['/bin/bash /usr/local/emhttp/plugins/dynamix/scripts/btrfs_scrub status /mnt/disk1']},[],'asking how far','!damage');
is('scrub by a script',{type:'script',name:'x',cmds:['btrfs scrub start -B -r /mnt/disk2']},['btrfs'],'being checked for damage','!Unraid was');
is('only looked up',{type:'container',name:'qbittorrent',cmds:['/app/qbittorrent-nox'],ops:['LOOKUP']},[],'qBittorrent was looking up a file or folder.','!sharing');
is('a video, deleted',{type:'container',name:'jellyfin',cmds:['/usr/bin/jellyfin --x'],files:['/m/a.mkv'],ops:['UNLINK'],write:true},[],'Jellyfin was deleting files.','!watching');
is('a video, read',{type:'container',name:'jellyfin',cmds:['/usr/bin/jellyfin --x'],files:['/m/a.mkv'],ops:['READ']},[],'Direct Play');
is('made over the network',{type:'program',name:'nfsd',cmds:['nfsd'],ops:['MKNOD']},[],'It was creating files.');
is('the latest use is not this wake-up',{type:'plugin',name:'dynamix.file.integrity',by:['/usr/local/emhttp/plugins/dynamix.file.integrity/scripts/watcher a -b3'],cmds:['setfattr -n user.blake3 -v 1 /mnt/disk2/a'],parents:['bash /x.sh']},[],'checks that files are intact','!new or changed file');
is('cat that wrote',{type:'container',name:'thing',cmds:['cat'],ops:['WRITE'],write:true},['cat'],'cat (writes a file)');
is('SnapRAID touch',{type:'program',name:'snapraid',cmds:['snapraid touch']},['snapraid'],'less than a second');
is('deleted over the network',{type:'program',name:'nfsd',cmds:['nfsd'],ops:['UNLINK']},[],'It was deleting files.');
is('Jellyfin, cut-off ffprobe',{type:'container',name:'jellyfin',cmd:'/usr/lib/jellyfin-ffmpeg/ffprobe -analyzeduration 200M -probesize 1G -i'},[],'reading the details of a file');
is('a tool from the image of an app',{type:'image',name:'linuxserver/jellyfin',cmd:'/usr/lib/jellyfin-ffmpeg/ffprobe -v error -count_packets -select_streams v:0 x'},[],'A whole video was read','!Jellyfin');
is('from its wake-ups',{type:'container',name:'jellyfin',cmd:'/usr/bin/jellyfin',seen:[['Jellyfin was deleting files.',3]]},[],'Jellyfin was deleting files.','!Last seen');
is('awake for one thing, woke it for another',{type:'container',name:'jellyfin',cmd:'/usr/lib/jellyfin-ffmpeg/ffprobe -analyzeduration 200M -probesize 1G -i x',seen:[['Jellyfin was deleting files.',1]]},[],'Last seen: Jellyfin was reading the details of a file','Jellyfin was deleting files.');
is('last seen, but too far down the list',{type:'container',name:'jellyfin',cmd:'/usr/lib/jellyfin-ffmpeg/ffprobe -analyzeduration 200M -probesize 1G -i x',seen:['a','b','c','d','e','Jellyfin was reading the details of a file, normally because it is new or changed.'].map(s=>[s,1])},[],'Last seen: Jellyfin was reading the details');
is('NFS and its wake-ups',{type:'nfs',name:'192.0.2.9',cmd:'nfsd',seen:[['It was reading files.',18],['It was listing folders.',4]]},[],'It was reading files. It was listing folders.');
is('a container nobody knows, and its wake-ups',{type:'container',name:'thing',cmd:'python x.py',seen:[['It was looking up a file or folder.',2]]},[],'looking up a file');
is('turbo by a plugin',{type:'unknown',name:'',cmds:[],turbo:'Auto Turbo'},[],'Auto Turbo is on','Settings > TurboWrite');
is('turbo by the mover',{type:'unknown',name:'',cmds:[],turbo:'Mover Tuning'},[],'If files were being moved','Force turbo write during mover');
is('turbo write',{type:'unknown',name:'',cmds:[],turbo:true},[],'use all disks for every write','md_write_method');
const J=require('./test_jobs.js');
for(const [l,noio] of [[J.rows],[J.asked,true]]) for(const [type,name,cmd,by,file,...want] of l){
  const x={type,name,noio,cmds:cmd?[cmd]:[],parents:by?[by.slice(0,200)]:[],files:file?[file]:[]}; is((noio?'asked: ':'')+type+' '+name+' '+(cmd||by),x,[],...want);
}
for(const j of window.SpinupJobs){for(const r of [j.who,j.when,j.file]) if(r) new RegExp(r,'i'); if(!j.say||!j.who&&!j.when){bad++; console.log('FAIL job '+j.say)}}
for(const a of window.SpinupApps){   // every expression is valid, and quick with a long name that nearly fits
  const t=Date.now(); for(const r of [a.ctr,a.prog,...a.is.flatMap(i=>[i.when,i.file].filter(Boolean))]) new RegExp(r,'i').test(a.app.toLowerCase()+'1'.repeat(60)+'!');
  if(Date.now()-t>200||a.is.some(i=>!i.say)){bad++; console.log('FAIL entry of '+a.app)}
}
const p=W.plainHtml({type:'container',who:'Container jellyfin',cmd:'ffmpeg -loglevel error -i <b>'}); if(!p.includes('trickplay')||p.includes('<b>')){bad++; console.log('FAIL pop-up '+p)}
console.log(bad?bad+' failed':'words: all passed'); process.exit(bad?1:0);
