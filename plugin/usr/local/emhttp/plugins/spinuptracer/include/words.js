/* Plain words for somebody who does not know Linux: what a cause is, and what one can do about it. There are too many
 * programs and set-ups to have an answer for each, so this goes by what was seen: who (a container, a VM, a script, another
 * computer...), when (at an interval, at one time of the day, at no fixed time) and whether it was its own files. What is
 * not known is said to be not known. Needs timeline.js; text from the API is only ever inserted with esc(). */
(function(){
var T=window.SpinupTimeline, E=T.esc, APPS=window.SpinupApps||[], RX={};
// What a program does, to follow its name: "tar packs files into one archive".
var DOES={
 cat:'reads a file and passes it on',cp:'copies files',mv:'moves or renames files',rm:'deletes files',mkdir:'creates folders',rmdir:'removes empty folders',touch:'creates an empty file or renews the date of one',
 chown:'changes who owns a file',chmod:'changes who may use a file',ln:'creates links to files',stat:'asks for the size and date of a file',ls:'lists what is in a folder',du:'adds up the sizes of all files in a folder',df:'asks how full the disks are',
 find:'goes through folders and looks for files',grep:'searches for text in files',updatedb:'makes a list of all files, for searching',head:'reads the beginning of a file',tail:'reads the end of a file',wc:'counts the lines of a file',sed:'changes text in files',awk:'works on text in files',dd:'copies raw data',sync:'saves everything that waits in memory',
 tar:'packs files into one archive, or unpacks them',zip:'packs files',unzip:'unpacks files',gzip:'packs a file',zstd:'packs or unpacks a file',xz:'packs or unpacks a file','7z':'packs or unpacks files',unrar:'unpacks files',
 rsync:'copies files that are new or changed, mostly for a backup',rclone:'copies files to or from cloud storage',restic:'makes backups',borg:'makes backups',duplicati:'makes backups',scp:'copies files from or to another computer','sftp-server':'gives files to another computer over ssh',curl:'downloads or uploads',wget:'downloads',
 md5sum:'reads whole files to check that they are intact',sha1sum:'reads whole files to check that they are intact',sha256sum:'reads whole files to check that they are intact',b2sum:'reads whole files to check that they are intact',b3sum:'reads whole files to check that they are intact',
 ffmpeg:'converts or plays video and sound',ffprobe:'reads the details of a video',HandBrakeCLI:'converts video',mkvmerge:'puts video files together',exiftool:'reads the details of photos',
 smartctl:'asks a disk for its health and temperature',hdparm:'asks a disk for its state or changes its settings',sdspin:'asks a disk whether it is spinning, or starts and stops it',btrfs:'looks after a btrfs file system',xfs_repair:'checks an XFS file system',
 smbd:'gives files to other computers over the network (SMB, used by Windows and Mac)',nfsd:'gives files to other computers over the network (NFS)',shfs:'is the part of Unraid behind the user shares (/mnt/user)',mover:'moves files between the pools and the array, as set in the shares',move:'moves files between the pools and the array',
 dockerd:'runs the Docker containers',containerd:'runs the Docker containers',mc:'is a file manager for the terminal',sqlite3:'works on a small database',mysqld:'is a database',mariadbd:'is a database',postgres:'is a database','redis-server':'is a database',mongod:'is a database',
 inotifywait:'waits for changes in a folder',lsof:'lists open files',git:'keeps versions of files',crond:'starts jobs at their set times'};
var RUNS={bash:'the shell',sh:'the shell',dash:'the shell',python:'Python',python3:'Python',node:'Node.js',java:'Java',php:'PHP',perl:'Perl',ruby:'Ruby',mono:'.NET',dotnet:'.NET'};
function re(s){return RX[s]||(RX[s]=new RegExp(s,'i'))}
// The common app behind a cause, see apps.js. ffmpeg alone never tells which app it belongs to.
function appOf(type,name,cmds){
  var box=type==='container'||type==='image'; if(!box&&type!=='program'&&type!=='plugin') return null;
  name=name.replace(/:[^\/]*$/,'').split('/').pop();   // of an image: without the registry and the version
  return APPS.find(function(a){return box&&re(a.ctr).test(name)||cmds.concat(box?[]:name).some(function(c){return re(a.prog).test(c)})})||null;
}
// What the app was doing. A bare "ffmpeg" says too little: it takes the command line. {known: [...], unclear: [...]}
function doing(app,cmds,progs){
  var r={known:[],unclear:[]};
  cmds.concat(progs.filter(function(p){return !/^ff(mpeg|detect)$/.test(p)})).forEach(function(c){
    var i=c&&app.is.find(function(i){return re(i.when).test(c)}), l=i&&(i.unclear?r.unclear:r.known);
    if(l&&!l.some(function(y){return y.say===i.say})) l.push(i);
  });
  return r;
}
function own(o,k){return Object.prototype.hasOwnProperty.call(o,k)?o[k]:''}
function base(cmd){return String(cmd||'').trim().split(/\s+/)[0].replace(/^-/,'').split('/').pop()}
// "The program tar packs files into one archive", for the names among these that are known.
function does(names){
  var seen={};
  return names.map(function(n){n=n.replace(/\[.*/,''); if(!n||seen[n]) return ''; seen[n]=1; var d=own(DOES,n), r=own(RUNS,n)||own(RUNS,n.replace(/[\d.]+$/,'')); return d?'The program '+n+' '+d:r?'The program '+n+' runs a program or script written for '+r:''}).filter(Boolean);
}
function every(s){var m=Math.round(s/60); return m<100?m+' minutes':(m/60).toFixed(m%60<4||m%60>56?0:1)+' hours'}
// The hour of the day in which most of the wake-ups were, when it was one; else -1.
function mainHour(x){
  var h=x.hours||[], sum=0, best=0; h.forEach(function(n,i){sum+=n; if(n>h[best]) best=i});
  return sum>=4&&h[best]+Math.max(h[(best+1)%24],h[(best+23)%24])>=.75*sum?best:-1;   // it may come just before or after the full hour
}
function clock(h){return ('0'+h).slice(-2)+':00'}
// x = an entry of Top causes, or as much of one as is known: {type, name, remotes, every_s, hours, count, apps, cmd}; for a
// single wake-up, cmds = the command lines seen then. progs = names of the programs seen. Returns {what: [sentences], todo: [sentences]}.
function explain(x,progs){
  var what=[], todo=[], t=x.type, n=x.name||'', from=(x.remotes||[]).map(function(r){return r.replace(/^ssh (from )?/,'').replace(/^(\d+(?:\.\d+){3}):\d+$/,'$1')}).filter(function(r,i,l){return l.indexOf(r)===i}).join(', '), ev=x.every_s, hr=mainHour(x), apps=x.apps||{}, on=T.names(apps), share=t==='program'&&/^(smbd|nfsd)$/.test(n), mover=/(^|[^a-z])mover?\b/.test(n)&&t!=='container';
  var names=(progs||[]).concat(t==='ssh'||t==='cron'||t==='at'||t==='web'||t==='terminal'||t==='program'?n.split(', '):[],[base(x.cmd)]);
  var cmds=(x.cmds&&x.cmds.length?x.cmds:[x.cmd]).filter(Boolean), app=appOf(t,n,cmds), is=app&&doing(app,cmds,progs||[]);
  what.push(...({container:['A Docker container.'],image:['A Docker container that was started without a name.'],vm:['A virtual machine. It can be seen that it used the disk, but not which program inside it did.'],plugin:['A plugin of Unraid.'],
    script:['A script: a list of commands, for example from User Scripts.'],cron:['A job that the server starts at set times.'],at:['A job that was set to run once at a certain time.'],ssh:['Commands that another computer sent to this server'+(from?' ('+from+')':'')+' over ssh.'],
    web:['Something the web interface of Unraid did, mostly because one of its pages was open.'],terminal:['Commands that were typed in a terminal.'],system:['The system itself: it looked after a file system, or saved data that a program had left in memory. That program was not seen.'],unknown:['It could not be seen which program this was.']}[t]||[]));
  if(share) what.push((from?'A computer on your network ('+from+')':'A computer on your network')+' opened a folder or a file on this server.');
  if(app) what=(is.known.length?is.known.slice(0,3):is.unclear.slice(0,1)).map(function(i){return i.say});
  if(app&&!what.length) what.push('This is '+app.app+'. The record does not show what it was doing.');
  if(!app&&t!=='vm'&&t!=='system'&&!share) does(t==='plugin'||t==='script'?names.filter(function(p){return !own(RUNS,p)}):names).slice(0,5).forEach(function(s){what.push(s+'.')});   // that a script runs in a shell helps nobody
  if(!what.length) what.push('A program on the server. There is no description of it here.');
  // When it comes tells most about where to look.
  var time=ev?'It comes back about every '+every(ev)+'. ':hr>=0?'Mostly at about '+clock(hr)+'. ':'', less=ev?'make that less often':'run it less often, or when the disks are awake anyway';
  if(on.length&&(t==='container'||t==='image'||t==='vm')){
    todo.push((t==='vm'?'Files of virtual machines':'Files of containers')+' are on '+on.join(', ')+' (share '+apps[on[0]]+'). '+(t==='vm'?'A running system hardly ever leaves its disk alone, so this disk cannot sleep while it runs. Move them to an SSD pool, or shut the virtual machine down when you do not need it.':'Many containers use their files all the time, so this disk cannot sleep. Move that share to an SSD pool if there is room.'));
  }else if(app&&is.known.length&&is.known.every(function(i){return i.play})) todo.push('Somebody was using it, so there is nothing to change.');
  else if(app){
    var set=is.known.filter(function(i){return !i.play}).map(function(i){return i.todo||app.todo}); if(!set.length) set=[app.todo];
    todo.push(time); set.filter(function(s,i){return set.indexOf(s)===i}).slice(0,2).forEach(function(s){todo.push(app.app+': '+s)});
  }else if(mover) todo.push('This is normal. How often it runs is set in Settings > Scheduler.');
  else if(t==='container'||t==='image') todo.push(time+(time?(ev?'Look':'If that is when you use it, nothing is wrong. Otherwise look')+' in the settings of this container for something with that '+(ev?'interval':'time')+', such as a scan of the library, making thumbnails, a backup or watching folders for changes, and '+less+'.'
      :'There is no pattern to it so far. If you were using it then, nothing is wrong. Otherwise look in its settings for scanning the library or watching folders for changes.'));
  else if(t==='vm') todo.push(time+'Look inside the virtual machine for a backup, a virus scanner, a search index or an update'+(time?' with that '+(ev?'interval':'time'):'')+'.');
  else if(t==='plugin') todo.push(time+'Look at the settings page of this plugin for a schedule, and '+less+'.');
  else if(t==='script'||t==='cron') todo.push(time+'If it is not urgent, '+(ev?'make that less often':'start it together with other jobs')+': each separate time wakes the disks again. '+(t==='script'?'Scripts of User Scripts have their schedule there.':''));
  else if(t==='ssh') todo.push(time+'If you did not type it yourself, look on that computer for a backup, a monitoring tool or a script that logs in here.');
  else if(t==='web'||t==='terminal'||t==='at') todo.push('If that was you, there is nothing to change.');
  else if(share) todo.push(time+'Look on that computer for an open file window, a backup, a media player that scans its library, or a search index.'+(from?'':' Its address was not seen.'));
  else if(t==='system'||n==='shfs'||n==='basic commands') todo.push('Look at the wake-ups and programs around the same time. Often one of them is behind it.');
  else if(t==='unknown') todo.push(x.noio?NOIO:'One such entry is nothing to worry about. If there are many, please tell us with the report from Settings.');
  else todo.push(time+'If you do not know this program, "Ask an AI what to change" under Top causes puts all that is known about it into one text.');
  return {what:what,todo:todo.map(function(s){return s.trim()}).filter(Boolean),app:app&&app.app};
}
var NOIO='The disk started although nothing was read or written. Then it was mostly something that asked the disk for its temperature or health (Scrutiny, a Home Assistant integration, another monitoring tool), or the disk or its controller itself. To find out, switch these off one at a time, each for a day, and see whether such wake-ups stop.';
function html(x,progs){
  var e=explain(x,progs);
  return '<div class="dw-plain">'+E(e.what.join(' '))+'<br><b>What you can do:</b> '+E(e.todo.join(' '))+'</div>';
}
window.SpinupWords={explain:explain,html:html,does:does,every:every,mainHour:mainHour,clock:clock,
  appOf:appOf,
  plainHtml:function(x){
    var cmds=[x.cmd,x.runs].filter(Boolean), a=appOf(x.type,String(x.who||'').replace(/ \(container\)$/,''),cmds), i=a&&doing(a,cmds,[]);
    if(i&&i.known.concat(i.unclear)[0]) return '<div class="stl-note">'+E(i.known.concat(i.unclear)[0].say)+'</div>';
    var d=does([base(x.runs),base(x.cmd)]); return d.length?'<div class="stl-note">'+E(d.join('. '))+'</div>':''}};
})();
