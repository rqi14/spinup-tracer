/* Plain words for somebody who does not know Linux: what a cause is, and what one can do about it. There are too many
 * programs and set-ups to have an answer for each: this says what was seen, and gives advice only where it is known what
 * the program was doing and which setting changes that. Needs timeline.js; text from the API is only ever inserted with esc(). */
(function(){
var T=window.SpinupTimeline, E=T.esc, APPS=window.SpinupApps||[], JOBS=window.SpinupJobs||[], RX={};
// What a program does, to follow its name: "tar (packs files into one archive)".
var DOES={
 cat:'reads a file, or writes one',cp:'copies files',mv:'moves or renames files',rm:'deletes files',mkdir:'creates folders',rmdir:'removes empty folders',touch:'creates a file or changes its date',
 chown:'changes who owns a file',chmod:'changes who may use a file',ln:'creates links to files',stat:'asks for the size and date of a file',ls:'lists what is in a folder',du:'adds up the sizes of all files in a folder',df:'asks how full the disks are',
 find:'goes through folders and looks for files',grep:'searches for text in files',updatedb:'makes a list of all files, for searching',head:'reads the beginning of a file',tail:'reads the end of a file',wc:'counts the lines of a file',sed:'changes text in files',awk:'works on text in files',dd:'copies data',sync:'writes unsaved data to the disks',
 tar:'packs files into one archive, or unpacks them',zip:'packs files',unzip:'unpacks files',gzip:'packs a file',zstd:'packs or unpacks a file',xz:'packs or unpacks a file','7z':'packs or unpacks files',unrar:'unpacks files',
 rsync:'copies files that are new or changed',rclone:'copies files to or from cloud storage',restic:'makes and checks backups',borg:'makes and checks backups',duplicati:'makes backups',scp:'copies files from or to another computer','sftp-server':'gives files to another computer over ssh',curl:'downloads or uploads',wget:'downloads',
 md5sum:'reads whole files to calculate a checksum',sha1sum:'reads whole files to calculate a checksum',sha256sum:'reads whole files to calculate a checksum',b2sum:'reads whole files to calculate a checksum',b3sum:'reads whole files to calculate a checksum',
 ffmpeg:'converts or copies video and sound',ffprobe:'reads the details of a video',HandBrakeCLI:'converts video',mkvmerge:'puts video files together',exiftool:'reads the details of photos',
 smartctl:'asks a disk for its health and temperature',hdparm:'asks a disk for its state or changes its settings',sdspin:'asks a disk whether it is spinning, or starts and stops it',btrfs:'checks or manages a btrfs disk',xfs_repair:'checks an XFS file system',
 smbd:'gives files to other computers over the network (SMB, used by Windows and Mac)',nfsd:'gives files to other computers over the network (NFS)',shfs:'handles the user shares of Unraid',mover:'moves files between the pools and the array, as set in the shares',move:'moves files between the pools and the array',
 dockerd:'runs the Docker containers, keeps their logs and downloads their updates',containerd:'runs the Docker containers',mc:'a file manager for the terminal',sqlite3:'reads or changes a database',mysqld:'a database',mariadbd:'a database',postgres:'a database','redis-server':'a database',mongod:'a database',
 inotifywait:'waits for changes in a folder',lsof:'lists open files',git:'keeps versions of files',crond:'starts jobs at their set times',
 rcloneorig:'copies files to or from cloud storage',rsyslogd:'saves log messages, also those of other devices',
 zfs:'checks or manages ZFS disks',zpool:'checks or manages ZFS disks',hddtemp:'asks a disk for its temperature',lsblk:'lists the disks',libvirtd:'runs the virtual machines','qemu-img':'looks at or changes the disk file of a virtual machine',virtiofsd:'gives files to a virtual machine',
 clamscan:'reads whole files to look for viruses',influxd:'a database',kopia:'makes and checks backups',duplicacy:'makes and checks backups',borgmatic:'makes and checks backups',aria2c:'downloads'};
// Plugins whose one job is known.
var PLUGINS={
 'compose.manager':'It was starting, stopping or updating containers that are set up with Docker Compose, or reading their settings. Whether somebody did this or it ran by itself is not known.',
 'simple-mover':'It moves files from a pool to the array, at the time set for it or when somebody starts it.',
 'cache-mover':'It copies files that are being used from the array to a pool, and later removes those copies.',
 easybackup:'It makes backups of your virtual machines, containers and the Unraid flash drive, or looks through the backups it already has.',
 duc:'It adds up the sizes of all files and folders, and shows them in a chart.',
 'borg-backup-ui':'It makes, checks or restores backups with Borg, or looks up which backups there are.',
 'appdata.cleanup.plus':'It looks for folders left behind by containers you removed, or deletes them.',
 'appdata.backup.beta':'It makes, checks or restores a backup of your containers.',
 'ca.mover.tuning':'It looks for files to move between the pools and the array, and moves them.','dynamix.file.integrity':'It checks that files are intact: it reads whole files and keeps a checksum of each.',
 'fix.common.problems':'It looks for mistakes in your settings. For that it also looks into your shares.','appdata.backup':'It makes, checks or restores a backup of your containers.',
 unbalanced:'It moves or copies files between your disks. Somebody starts this by hand.','ca.update.applications':'It looks for updates of your containers or plugins and installs them, at the times you set.',
 share_size:'Unraid adds up how much a share uses on each disk, after a click on Compute on the Shares tab.',disk_size:'Unraid adds up how much each share uses on a disk, after a click on Compute.',
 'recycle.bin':'It adds up the size of the deleted files, or removes old ones.','dynamix.docker.manager':'The Docker page of Unraid: it looks for updates of your containers, or changes them.'};
// What the array does by itself.
var ARRAY={'Parity check':'Unraid was reading all disks of the array, to compare them with the parity. This keeps them awake until it has finished.','Read check':'Unraid was reading all data disks from beginning to end. This keeps them awake until it has finished.',
 'Parity sync':'Unraid was reading all data disks to work out the parity. This keeps them awake until it has finished.','Disk rebuild':'Unraid was working out the contents of a replaced disk from all the others. This keeps them awake until it has finished.'};
function re(s){return RX[s]||(RX[s]=new RegExp(s,'i'))}
// The program of a command line, without its arguments: a backup of /appdata/sonarr is not Sonarr. For Python and the like, what it runs.
function program(cmd){
  var m=/^\s*(\S+)\s+(?:-(?!m\s)\S+\s+)*((?:-m\s+)?\S+)/.exec(cmd), r=m&&base(m[1]).replace(/[\d.]+$/,'');
  return r&&/^(python|node|java|php|perl|ruby|mono|dotnet)$/.test(r)?m[1]+' '+m[2]:String(cmd).split(/\s+(?=[-\/"'])/)[0];
}
// The common app behind a cause, see apps.js. ffmpeg alone never tells which app it belongs to.
function appOf(type,name,cmds){
  var box=type==='container'||type==='image'; if(!box&&type!=='program'&&type!=='plugin') return null;
  name=name.replace(/:[^\/]*$/,'').split('/').pop();   // of an image: without the registry and the version
  // A database beside an app is not the app, though named after it.
  if(box&&/postgres|maria|mysql|redis|valkey|mongo|(^|[-_])db([-_]|$)/i.test(name)||cmds.length&&cmds.every(function(c){return /^\S*(postgres|mariadbd|mysqld|redis-server|valkey-server)\b/.test(c)})) return null;
  if(box&&/(^|[^a-z])(for|to|mcp|simple|huntarr)[-_. ]/i.test(name)) return null;   // a helper for the app
  // A container made for one command, from the image of an app that has the tool in it.
  if(type==='image'&&cmds.length&&cmds.every(function(c){return /(^|\/)(ffprobe .*-count_(packets|frames)|ffmpeg .*-f null)/.test(c)})) return null;
  return box&&APPS.find(function(a){return re(a.ctr).test(name)})||APPS.find(function(a){return cmds.map(program).concat(box?[]:name).some(function(c){return re(a.prog).test(c)})})||null;
}
// What the app was doing. A bare "ffmpeg" says too little: it takes the command line. {known: [...], unclear: [...]}
function doing(app,cmds,progs,files){
  var r={known:[],unclear:[]}, f=app.is.find(function(i){return i.file&&hit(i.file,files)&&(!i.only||files.every(function(f){return re(i.only).test(f)}))&&(!i.when||cmds.length&&cmds.every(function(c){return re(i.when).test(c)}))});
  if(f){r.known.push(f); return r}
  (cmds.length?cmds:progs.filter(function(p){return !/^ff(mpeg|detect)$/.test(p)})).forEach(function(c){
    var i=c&&app.is.find(function(i){return i.when&&!i.file&&re(i.when).test(c)}), l=i&&(i.unclear?r.unclear:r.known);
    if(l&&!l.some(function(y){return y.say===i.say})) l.push(i);
  });
  return r;
}
// What the recorded operations show, whatever the program: ops = their names, write = it changed something. '' = nothing recorded.
function acts(ops,write){
  if(!ops||!ops.length) return '';
  var has=function(s){return ops.some(function(o){return (' '+s+' ').indexOf(' '+o+' ')>=0})};
  if(has('WRITE FALLOCATE COPY_FILE_RANGE')) return 'writing files';
  if(has('CREATE MKNOD SYMLINK LINK')) return 'creating files';
  if(has('MKDIR')) return 'creating folders';
  if(has('UNLINK RMDIR')) return has('UNLINK')?'deleting files':'deleting folders';
  if(has('RENAME RENAME2')) return 'renaming or moving files';
  if(has('SETATTR SETXATTR REMOVEXATTR')) return 'changing the date, owner or permissions of files';
  // A name looked up says nothing about what it was for. META: what was read is not known.
  return write?'changing files or folders':ops.every(function(o){return /^(LOOKUP|GETATTR|STATFS|ACCESS|FORGET)$/.test(o)})?'looking up a file or folder':'reading';
}
// The sentence of a rule that leaves it open, made as exact as the record allows.
function sayOf(i,app,act){
  if(act&&(act==='looking up a file or folder'?i.unclear||i.play:i.play&&i.file&&act!=='reading')) return app.app+' was '+act+'.';
  // A rule by file name alone does not tell reading from writing: {read, wrote} do.
  if(i.file&&!i.unclear) return act==='looking up a file or folder'&&i.read?i.read:/^(writing|creating|changing files)/.test(act)&&i.wrote||act==='reading'&&i.read||i.say;
  if(!i.unclear||!act) return i.say;
  return act==='reading'?i.read||i.say:/^(writing|creating|changing files)/.test(act)&&i.wrote||app.app+' was '+act+'.';
}
function hit(s,l){return (l||[]).some(function(x){return re(s).test(x||'')})}
// The job of a plugin, of Unraid or of another computer, see SpinupJobs.
function jobOf(key,lines,files,write){return JOBS.find(function(j){return !(j.look&&write)&&(!j.who||re(j.who).test(key))&&(!j.when||hit(j.when,lines))&&(!j.file||hit(j.file,files))})}
function own(o,k){return Object.prototype.hasOwnProperty.call(o,k)?o[k]:''}
function base(cmd){return String(cmd||'').trim().split(/\s+/)[0].replace(/^-/,'').split('/').pop()}
// "Program: tar (packs files into one archive).", for the names among these that are known. last = instead of "Program".
function does(names,last){
  var seen={}, l=names.map(function(n){n=n.replace(/\[.*/,''); if(!n||seen[n]) return ''; seen[n]=1; var d=own(DOES,n); return d?n+' ('+d+')':''}).filter(Boolean).slice(0,5);
  return l.length?(last||'Program'+(l.length>1?'s':''))+': '+l.join(', ')+'.':'';
}
function every(s){var m=Math.round(s/60); return m<100?m+' minutes':(m/60).toFixed(m%60<4||m%60>56?0:1)+' hours'}
// The hour of the day in which most of the wake-ups were, when it was one; else -1.
function mainHour(x){
  var h=x.hours||[], sum=0, best=0; h.forEach(function(n,i){sum+=n; if(n>h[best]) best=i});
  return sum>1&&h[best]+Math.max(h[(best+1)%24],h[(best+23)%24])>=(sum<4?1:.75)*sum?best:-1;   // it may come just before or after the full hour
}
// The same in words; '' = at different hours.
function mainTime(x){
  var h=x.hours||[], b=mainHour(x), sum=h.reduce(function(a,n){return a+n},0); if(b<0) return '';
  var next=(b+1)%24, prev=(b+23)%24, one=h[b]>=.75*sum, from=one||h[next]>=h[prev]?b:prev;
  return clock(from)+'\u2013'+clock((from+(one?1:2))%24);
}
function clock(h){return ('0'+h).slice(-2)+':00'}
// When a task of an app is set to run, see internal/appconf; '' = not known.
function setText(t){
  var n=t.every, u=n%1440?n%60?'minute':(n/=60,'hour'):(n/=1440,'day');
  return t.at?(t.days===7?'weekly':'daily')+(t.to?' between '+t.at+' and '+t.to:' at '+t.at):t.every?'every '+(n===1?u:n+' '+u+'s'):'';
}
// The tasks of the app that can use its media: [{name: as the app calls it, set: when, sched, at, to}].
function tasksOf(app,l){
  var seen={};
  return (l||[]).filter(function(t){return own(app.tasks||{},t.name)&&!seen[t.name]&&(seen[t.name]=1)}).map(function(t){return {name:app.tasks[t.name],set:setText(t),sched:t.sched,at:t.at,to:t.to,todo:own(app.change||{},t.name)}});
}
// x = an entry of Top causes, or as much of one as is known: {type, name, count, apps, cmd}; for a single wake-up, cmds = the
// command lines seen then, parents = what started them, files = the files used. For those who allow reading the schedules: tasks = those of the app, runs = those at work at that
// moment, clock = its time of day. progs = names of the programs seen. Only what the title does not say
// already. Returns {what: [sentences], todo: [sentences]}.
function explain(x,progs){
  var what=[], todo=[], t=x.type, n=x.name||'', apps=x.apps||{}, on=T.names(apps), share=t==='program'&&/^(smbd|nfsd)$/.test(n);
  // Unraid's own mover, not a script of that name.
  var mover=t!=='container'&&(x.cmds?x.cmds.concat(x.parents||[]):[x.cmd,x.by]).some(function(c){return /(^|\s)\/usr\/local\/s?bin\/mover?(\.old)?(\s|$)/.test(c||'')});
  var basic=n==='basic commands', keyed=/^(ssh|cron|at|web|terminal|program)$/.test(t)&&!basic?n.split(', '):[], other=(progs||[]).concat(x.cmds?[]:[base(x.cmd)]).filter(function(p){return keyed.indexOf(p)<0});
  var act=acts(x.ops,x.write), cmds=(x.cmds||[x.cmd]).filter(Boolean), app=appOf(t,n,cmds), is=app&&doing(app,cmds,progs||[],x.files), job=!app&&jobOf(t+':'+n,cmds.concat(x.parents||[],!x.cmds&&x.by||[]),x.files,x.write);   // by = of the latest use, not of this wake-up
  what.push(...({vm:['Which program inside the virtual machine used the disk cannot be seen.'],
    web:keyed.concat(other).indexOf('emhttpd')>=0?[]:['Usually because one of its pages was open.'],system:['Unraid did its own work on the disk, or saved data for a program that was not seen.'],
    array:own(ARRAY,n)?[ARRAY[n]]:[],
    unknown:x.noio&&x.cmds?['The disk started, but no reading or writing was seen.']:[]}[t]||[]));
  if(app) what=(is.known.length?is.known.slice(0,3):is.unclear.slice(0,1)).map(function(i){return sayOf(i,app,act)}), what.length&&!x.cmds&&(what[0]='Last seen: '+what[0].replace(/^In the/,'in the'));   // Top causes: one entry stands for many uses
  // One entry of Top causes stands for many uses: what was seen last is only an example.
  if(basic&&!x.cmds) what.push('Many small commands, counted together.'+(t==='program'?' What started them is not known.':''));
  if(app&&!what.length&&act&&act!=='reading') what.push(app.app+' was '+act+'.');
  // ffmpeg in the container of a media server, but not started by it: a script that borrows the tool. No parents on record
  // is no proof (docker exec, a record of before 2026-12-19, or they were gone), so then only what the command itself shows is said.
  if(app&&app.own&&x.from&&cmds.length&&cmds.every(function(c){return /^ff(mpeg|probe)$/.test(base(c))})&&!hit(app.prog,x.from))
    if(x.from.length) what=['A script or another program was using the video tools inside this container. '+app.app+' itself did not start this.'],is={known:[],unclear:[]};
    else if(!is.known.length&&(!is.unclear.length||is.unclear[0].any)) what=['The video tools inside this container were working on a video. What started them was not recorded.'],is={known:[],unclear:[]};
  // What it was doing in its wake-ups: list = [[sentence, how often], ...]. The last command tells what it did while the disks were
  // awake already, often for much longer, so it is said as well when it was something else.
  var list=(!x.cmds&&x.seen||[]).slice(0,5);
  if(list.some(function(s){return what[0]==='Last seen: '+s[0].replace(/^In the/,'in the')})||list.length&&app&&!is.known.length) what=[];
  if(app&&!what.length&&!list.length) what.push('What it was doing is not known.');
  if(!app&&!share&&!(basic&&!x.cmds)&&!/^(vm|system|unknown|array)$/.test(t)&&does(keyed.concat(other))){
    var d=does(keyed.concat(other),x.cmds?'':'Programs seen'); if(x.cmds&&/^Program: cat /.test(d)) d=act==='writing files'?'Program: cat (writes a file).':act==='reading'?'Program: cat (reads a file).':d;
    what.push(d);
  }
  if((t==='plugin'||t==='script')&&own(PLUGINS,n)) what=[PLUGINS[n]];
  if(job) what=[(x.cmds||!job.when&&!job.file?'':'Last seen: ')+job.say];
  // Parity only works when something is written, so the last command was not all it did.
  if(t==='image'&&job&&!x.cmds&&T.names(x.awake_per_disk||{}).some(function(d){return /^parity/.test(d)})) what.push('It also wrote files to the array.');
  if(!app&&!what.length&&x.cmds&&act){   // nothing else is known: at least what the record shows
    var did=(x.ops||[]).join(' ');
    if(act==='reading') act=/\bREAD\b/.test(did)?'reading files':/READDIR/.test(did)?'listing folders':'';
    if(act&&act!=='changing files or folders') what.push('It was '+act+'.');
  }
  if(x.cmds&&x.noio&&t!=='unknown'){   // only what asks the disk itself can wake it without reading
    var ask=job||app&&is.known.length===1&&is.known[0];
    return {what:(ask&&ask.ask?[ask.say]:[]).concat('This is a guess: it ran just before the disk started, but was not seen using it.'),todo:ask&&ask.ask&&ask.todo?[ask.todo]:[]};
  }
  if(app){
    var now=is.known.length+is.unclear.length||!x.cmds?tasksOf(app,x.runs):[], set=tasksOf(app,x.tasks), by={}, q=function(l){return l.map(function(k){return '"'+k.name+'"'}).join(', ')};
    if(x.cmds){
      // It may only have been at the same time, so this never replaces what the command says.
      var win=set.filter(function(k){return x.clock&&k.to&&is.known.length+is.unclear.length&&(k.at<=k.to?k.at<=x.clock&&x.clock<k.to:x.clock>=k.at||x.clock<k.to)});
      if(is.unclear.length||!is.known.length||!is.known.every(function(i){return i.play})){   // nothing but playing explains itself
        if(now.length) what.push('Around that time '+app.app+' ran '+(now.length>1?'its tasks ':'its task ')+now.map(function(k){return '"'+k.name+'"'+(k.sched?', as scheduled'+(k.set?' ('+k.set+')':''):'')}).join(', ')+'.'+(is.known.length?'':' That may be the reason.'));
        else if(win.length) what.push('It was within the time that is set for '+q(win)+' ('+win[0].set+').');
      }
    }else{
      // Only what starts at an hour at which it woke a disk: the rest explains nothing.
      set.forEach(function(k){
        var h=parseInt(k.at,10), hit=false, end=k.to?parseInt(k.to,10):h; if(!k.set||!k.at) return;
        for(var n=0;n<24;n++,h=(h+1)%24){hit=hit||(x.hours||[])[h]>0; if(h===end) break}
        if(hit) (by[k.set]=by[k.set]||[]).push(k)});
      if(T.names(by).length) what.push('It woke disks at the hour at which '+app.app+' has scheduled '+T.names(by).map(function(s){return q(by[s])+' ('+s+')'}).join(', ')+'.');
    }
  }
  if(!x.cmds&&x.noio&&t!=='unknown') what.push('Its latest wake-up is a guess: it ran just before the disk started, but was not seen using it.');
  // Advice only where it is known what it was and which setting changes it. A guess helps nobody.
  if(on.length&&(t==='container'||t==='image'||t==='vm')){
    var vm=t==='vm', many=on.length>1;
    todo.push('It used files of '+(vm?'virtual machines':'containers')+' on '+on.map(function(k){return k+' (share '+apps[k]+')'}).join(', ')+'. '+(vm?'A running system hardly ever leaves its disk alone. Shut the virtual machine down when you do not need it, or move '+(many?'these shares':'that share')+' to an SSD pool':'That can keep '+(many?'these disks':'this disk')+' awake. Move '+(many?'these shares':'that share')+' to an SSD pool')
      +' if there is room. Make a backup first: parity does not protect files on a pool. On the Shares tab, choose the pool as primary storage, the array as secondary storage and a mover action from the array to the pool. Containers and VMs with a path that names a disk, such as /mnt/disk1, need /mnt/user there instead: change that first. Then turn off Docker and the VM manager in Settings, start the mover on the Main tab, and turn them on again when it has finished.');
  }
  if(app){
    is.known.map(function(i){return i.reads&&x.write||i.writes&&/^(reading|looking)/.test(act)?'':i.todo}).concat(x.cmds&&act==='reading'&&!is.known.length?is.unclear.slice(0,1).map(function(i){return i.read&&i.todo}).concat(now.map(function(k){return k.todo})):[]).filter(Boolean).slice(0,2).forEach(function(s){todo.push(app.app+': '+s)});
  }else if(job&&job.todo) todo.push(job.todo);
  else if(n==='Parity check'&&t==='array') todo.push('How often it runs is set in Settings > Scheduler > Parity Check.');
  else if(mover) todo.push('How often it runs is set in Settings > Scheduler.');
  else if(x.turbo==='Auto Turbo') what=['The disk was used, but no program was seen doing it. Auto Turbo is on, a plugin that makes every write use all disks: probably something was written to another disk.'],todo.push('Settings > TurboWrite: turn Auto Turbo off. Writing to the array then becomes slower.');
  else if(x.turbo==='Mover Tuning') what=['The disk was used, but no program was seen doing it. If files were being moved at that time: Mover Tuning is set to use all disks for that.'],todo.push('Settings > Scheduler > Mover Tuning: set "Force turbo write during mover" to "No". Moving files then takes longer.');
  else if(x.turbo) what=['Something was written to another disk of the array. Your server is set to use all disks for every write, so this one started too.'],todo.push('Settings > Disk Settings: set "Tunable (md_write_method)" to "Auto". Writing to the array then becomes slower.');
  return {what:what,todo:todo,list:list,app:app&&app.app};
}
function html(x,progs){
  var e=explain(x,progs);
  var s=e.list||[], l=s.length===1?' '+E(s[0][0].replace(/^I(t|n) /,'i$1 ')):s.map(function(s){return '<br>'+s[1]+'&times; '+E(s[0])}).join(''), left=s.length>1?x.count-s.reduce(function(n,s){return n+s[1]},0):0;
  if(left>0) l+='<br>'+left+'&times; something else, or not known';
  return e.what.length+e.todo.length||l?'<div class="dw-plain">'+E(e.what.join(' '))+(l?(e.what.length?'<br>':'')+'When it woke a disk:'+l:'')+(e.todo.length?'<br><b>What you can do:</b> '+E(e.todo.join(' ')):'')+'</div>':'';
}
window.SpinupWords={explain:explain,html:html,does:does,every:every,mainTime:mainTime,clock:clock,
  appOf:appOf,
  plainHtml:function(x){
    var cmds=[x.cmd,x.runs].filter(Boolean), a=appOf(x.type,String(x.who||'').replace(/^(Unnamed c|C)ontainer |^Program |^Plugin /,''),cmds), i=a&&doing(a,cmds,[]);
    if(i&&i.known.concat(i.unclear)[0]) return '<div class="stl-note">Last seen: '+E(i.known.concat(i.unclear)[0].say.replace(/^In the/,'in the'))+'</div>';
    var j=!a&&jobOf(x.type+':'+x.name,cmds.concat(x.by||[]),[]); if(j) return '<div class="stl-note">Last seen: '+E(j.say)+'</div>';
    var d=does([base(x.runs),base(x.cmd)],'Last seen'); return d?'<div class="stl-note">'+E(d)+'</div>':''}};
})();
