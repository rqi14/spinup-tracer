/* Plain words for somebody who does not know Linux: what a cause is, and what one can do about it. There are too many
 * programs and set-ups to have an answer for each: this says what was seen, and gives advice only where it is known what
 * the program was doing and which setting changes that. Needs timeline.js; text from the API is only ever inserted with esc(). */
(function(){
var T=window.SpinupTimeline, E=T.esc, APPS=window.SpinupApps||[], RX={};
// What a program does, to follow its name: "tar (packs files into one archive)".
var DOES={
 cat:'reads a file',cp:'copies files',mv:'moves or renames files',rm:'deletes files',mkdir:'creates folders',rmdir:'removes empty folders',touch:'creates a file or changes its date',
 chown:'changes who owns a file',chmod:'changes who may use a file',ln:'creates shortcuts to files',stat:'asks for the size and date of a file',ls:'lists what is in a folder',du:'adds up the sizes of all files in a folder',df:'asks how full the disks are',
 find:'goes through folders and looks for files',grep:'searches for text in files',updatedb:'makes a list of all files, for searching',head:'reads the beginning of a file',tail:'reads the end of a file',wc:'counts the lines of a file',sed:'changes text in files',awk:'works on text in files',dd:'copies data',sync:'writes unsaved data to the disks',
 tar:'packs files into one archive, or unpacks them',zip:'packs files',unzip:'unpacks files',gzip:'packs a file',zstd:'packs or unpacks a file',xz:'packs or unpacks a file','7z':'packs or unpacks files',unrar:'unpacks files',
 rsync:'copies files that are new or changed',rclone:'copies files to or from cloud storage',restic:'makes backups',borg:'makes backups',duplicati:'makes backups',scp:'copies files from or to another computer','sftp-server':'gives files to another computer over ssh',curl:'downloads or uploads',wget:'downloads',
 md5sum:'reads whole files to check that they are intact',sha1sum:'reads whole files to check that they are intact',sha256sum:'reads whole files to check that they are intact',b2sum:'reads whole files to check that they are intact',b3sum:'reads whole files to check that they are intact',
 ffmpeg:'converts or plays video and sound',ffprobe:'reads the details of a video',HandBrakeCLI:'converts video',mkvmerge:'puts video files together',exiftool:'reads the details of photos',
 smartctl:'asks a disk for its health and temperature',hdparm:'asks a disk for its state or changes its settings',sdspin:'asks a disk whether it is spinning, or starts and stops it',btrfs:'checks or manages a btrfs disk',xfs_repair:'checks an XFS file system',
 smbd:'gives files to other computers over the network (SMB, used by Windows and Mac)',nfsd:'gives files to other computers over the network (NFS)',shfs:'handles the user shares of Unraid',mover:'moves files between the pools and the array, as set in the shares',move:'moves files between the pools and the array',
 dockerd:'runs the Docker containers',containerd:'runs the Docker containers',mc:'a file manager for the terminal',sqlite3:'reads or changes a database',mysqld:'a database',mariadbd:'a database',postgres:'a database','redis-server':'a database',mongod:'a database',
 inotifywait:'waits for changes in a folder',lsof:'lists open files',git:'keeps versions of files',crond:'starts jobs at their set times'};
// Plugins whose one job is known.
var PLUGINS={'ca.mover.tuning':'It starts the mover, which moves files between the pools and the array.','dynamix.file.integrity':'It checks that files are intact: it reads whole files and keeps a checksum of each.',
 'dynamix.cache.dirs':'It reads the lists of files in your folders again and again, to keep them in memory.'};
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
  return APPS.find(function(a){return box&&re(a.ctr).test(name)||cmds.map(program).concat(box?[]:name).some(function(c){return re(a.prog).test(c)})})||null;
}
// What the app was doing. A bare "ffmpeg" says too little: it takes the command line. {known: [...], unclear: [...]}
function doing(app,cmds,progs){
  var r={known:[],unclear:[]};
  (cmds.length?cmds:progs.filter(function(p){return !/^ff(mpeg|detect)$/.test(p)})).forEach(function(c){
    var i=c&&app.is.find(function(i){return re(i.when).test(c)}), l=i&&(i.unclear?r.unclear:r.known);
    if(l&&!l.some(function(y){return y.say===i.say})) l.push(i);
  });
  return r;
}
function own(o,k){return Object.prototype.hasOwnProperty.call(o,k)?o[k]:''}
function base(cmd){return String(cmd||'').trim().split(/\s+/)[0].replace(/^-/,'').split('/').pop()}
// "Program: tar (packs files into one archive).", for the names among these that are known.
function does(names){
  var seen={}, l=names.map(function(n){n=n.replace(/\[.*/,''); if(!n||seen[n]) return ''; seen[n]=1; var d=own(DOES,n); return d?n+' ('+d+')':''}).filter(Boolean).slice(0,5);
  return l.length?'Program'+(l.length>1?'s':'')+': '+l.join(', ')+'.':'';
}
function every(s){var m=Math.round(s/60); return m<100?m+' minutes':(m/60).toFixed(m%60<4||m%60>56?0:1)+' hours'}
// The hour of the day in which most of the wake-ups were, when it was one; else -1.
function mainHour(x){
  var h=x.hours||[], sum=0, best=0; h.forEach(function(n,i){sum+=n; if(n>h[best]) best=i});
  return sum>1&&h[best]+Math.max(h[(best+1)%24],h[(best+23)%24])>=(sum<4?1:.75)*sum?best:-1;   // it may come just before or after the full hour
}
function clock(h){return ('0'+h).slice(-2)+':00'}
// x = an entry of Top causes, or as much of one as is known: {type, name, remotes, every_s, hours, count, apps, cmd}; for a
// single wake-up, cmds = the command lines seen then. progs = names of the programs seen. Returns {what: [sentences], todo: [sentences]}.
function explain(x,progs){
  var what=[], todo=[], t=x.type, n=x.name||'', ev=x.every_s, hr=mainHour(x), apps=x.apps||{}, on=T.names(apps), share=t==='program'&&/^(smbd|nfsd)$/.test(n), mover=[x.cmd,x.by].concat(x.cmds||[]).some(function(c){return /(^|\s)\/usr\/local\/s?bin\/mover?(\s|$)/.test(c||'')})   // Unraid's own, not a script of that name
    &&t!=='container';
  var names=(progs||[]).concat(t==='ssh'||t==='cron'||t==='at'||t==='web'||t==='terminal'||t==='program'?n.split(', '):[],x.cmds?[]:[base(x.cmd)]);   // of a single wake-up, not what it did last
  var cmds=(x.cmds||[x.cmd]).filter(Boolean), app=appOf(t,n,cmds), is=app&&doing(app,cmds,progs||[]);
  what.push(...({vm:['Which program inside the virtual machine used the disk cannot be seen.'],
    script:['A script ran on this server.'],cron:['The server starts it at set times.'],at:['It was set to run once at a certain time.'],ssh:['Someone, or a program, on another computer ran commands on this server (ssh).'],
    web:['The web interface of Unraid did this, usually because one of its pages was open.'],system:['Unraid did its own work on the disk, or saved data for a program that was not seen.'],unknown:[x.noio?'The disk started although nothing was read or written. What started it could not be seen.':'It could not be seen which program this was.']}[t]||[]));
  if(share) what.push('A computer on your network opened a folder or a file on this server.');
  if(app) what=(is.known.length?is.known.slice(0,3):is.unclear.slice(0,1)).map(function(i){return i.say}), what.length&&!x.cmds&&what.unshift('Last seen:');   // Top causes: one entry stands for many uses
  if(app&&!what.length) what.push('This is '+app.app+'. The record does not show what it was doing.');
  if(!app&&t!=='vm'&&t!=='system'&&!share&&does(names)) what.push(does(names));
  if(t==='plugin'&&own(PLUGINS,n)) what=[PLUGINS[n]];
  if(x.cmds&&x.noio&&t!=='unknown') return {what:['This is a guess: it ran just before the disk started, but was not seen using it.'],todo:[]};
  if(!what.length&&x.write!=null) what.push(x.write?'It wrote to the disk.':'It read from the disk.');
  // Advice only where it is known what it was and which setting changes it. A guess helps nobody.
  if(on.length&&(t==='container'||t==='image'||t==='vm')){
    todo.push((t==='vm'?'Files of virtual machines':'Files of containers')+' are on '+on.join(', ')+' (share '+apps[on[0]]+'). '+(t==='vm'?'A running system hardly ever leaves its disk alone, so this disk can hardly sleep while it runs. Shut the virtual machine down when you do not need it, or move that share to an SSD pool if there is room. On the Shares tab, choose the pool as its primary storage, the array as secondary storage and a mover action from the array to the pool. Then stop the VM manager in Settings and start the mover on the Main tab.':'Many containers use their files all the time, so this disk can hardly sleep. Move that share to an SSD pool if there is room. On the Shares tab, choose the pool as its primary storage, the array as secondary storage and a mover action from the array to the pool. Then stop Docker in Settings and start the mover on the Main tab.'));
  }else if(app){
    var set=is.known.map(function(i){return i.todo}).filter(Boolean).slice(0,2);
    if(set.length&&hr>=0&&!ev&&set.some(function(s){return /default/.test(s)})) todo.push('It was mostly at about '+clock(hr)+'; the times below are the defaults, yours can be different.');
    set.forEach(function(s){todo.push(app.app+': '+s)});
  }else if(mover) todo.push('This is normal. How often it runs is set in Settings > Scheduler.');
  return {what:what,todo:todo,app:app&&app.app};
}
function html(x,progs){
  var e=explain(x,progs);
  return e.what.length+e.todo.length?'<div class="dw-plain">'+E(e.what.join(' '))+(e.todo.length?'<br><b>What you can do:</b> '+E(e.todo.join(' ')):'')+'</div>':'';
}
window.SpinupWords={explain:explain,html:html,does:does,every:every,mainHour:mainHour,clock:clock,
  appOf:appOf,
  plainHtml:function(x){
    var cmds=[x.cmd,x.runs].filter(Boolean), a=appOf(x.type,String(x.who||'').replace(/^(Unnamed c|C)ontainer |^Program |^Plugin /,''),cmds), i=a&&doing(a,cmds,[]);
    if(i&&i.known.concat(i.unclear)[0]) return '<div class="stl-note">'+E(i.known.concat(i.unclear)[0].say)+'</div>';
    var d=does([base(x.runs),base(x.cmd)]); return d?'<div class="stl-note">'+E(d)+'</div>':''}};
})();
