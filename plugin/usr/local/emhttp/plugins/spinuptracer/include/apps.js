/* Common apps: how to know them, what their commands mean, and which of their settings lets the disks sleep.
 * Checked on 2027-01-01 against the source or the documentation of each app (links below). Used by words.js.
 *   app, ctr = name of the container or image, prog = program of the app itself, without its arguments
 *   is = what it was doing, when a command matches "when"; the first one counts. todo = the setting that changes just this; most have none
 *   file = instead of "when": it used a file of this name, which says more than any command; ask = it asks the disk itself, so no reading is ever seen
 *   only = with "file": not when a file was used that does not match this
 *   prog "(?!)" = none of its own, known only by the name of the container
 *   play = somebody was using it; unclear = the record cannot tell, and "say" says so; reads = todo is about reading, not writing
 *   part = what is missing from its tasks
 *   tasks = what it does by itself, for those who allow reading its schedule: its name in the settings -> what the page of the app calls it
 * No times or intervals here: yours can be different from what an app comes with, and only what is known is said. */
window.SpinupApps=[
 // https://support.plex.tv/articles/200289526-library/
 // https://support.plex.tv/articles/201553286-scheduled-tasks/
 // https://support.plex.tv/articles/201242707-plex-media-scanner-via-command-line/
 // https://forums.plex.tv/t/errors-detecting-credits/935640
 {app:"Plex",ctr:"(^|[^a-z0-9])(plex([-_. ]?(media[-_. ]?server|server|pass|ms|docker|[0-9]))*|pms([-_. ]?docker)?)$",prog:"Plex Media Serv|Plex Media Scan|Plex Media Fing|Plex Transcoder|Plex Tuner Serv|^PMS ",
  tasks:{"Butler":"Scheduled Tasks","LibraryScan":"Scan my library periodically"},
  is:[
   {when:"Plex Media Scanner.* --server-action \\S*(credits|addetect|intro)|PlexCreditsDetection",say:"In the background, Plex was examining a video to find its intro, credits or ads.",todo:"Settings > Server > Library: set \"Generate intro video markers\", \"Generate credits video markers\" and \"Generate ad video markers\" to \"never\" or \"as a scheduled task\". With \"never\" you lose the skip buttons for new videos."},
   {when:"Plex Media Scanner.* --server-action \\S*voiceActivity",say:"In the background, Plex was examining a video for speech, to match the subtitles to it.",todo:"Settings > Server > Library: \"Generate voice activity data\"."},
   {when:"Plex Media Scanner.* --analyze-deeply(\\s|$)",say:"Plex was reading a whole file to measure its bitrate, which belongs to its scheduled maintenance.",todo:"Settings > Server > Scheduled Tasks: turn off \"Perform extensive media analysis during maintenance\". Plex then judges less exactly how much bandwidth a video needs."},
   {when:"Plex Media Scanner -C -f ",say:"In the background, Plex was examining a video to find its credits.",todo:"Settings > Server > Library: set \"Generate credits video markers\" to \"never\" or \"as a scheduled task\". With \"never\", new videos have no button to skip the credits."},
   {when:"Plex Transcoder -y -threads 0 -skip_frame noref -ss ",say:"In the background, Plex was taking pictures from the end of a video to find its credits."},
   {when:"Plex Media Scanner.* (--server-action index|--index|-b)(\\s|$)|Plex Transcoder.*( -skip_frame:v nokey |/Contents/Indexes/)",say:"In the background, Plex was making the preview pictures you see when you jump through a video.",todo:"Settings > Server > Library: set \"Generate video preview thumbnails\" to \"never\". New videos then have no such pictures."},
   {when:"Plex Media Scanner.* --chapter-thumbs-only(\\s|$)",say:"In the background, Plex was making the pictures of the chapters.",todo:"Settings > Server > Library: set \"Generate chapter thumbnails\" to \"never\". New videos then have no pictures of their chapters."},
   {when:"Plex Media Scanner.* --analyze-loudness(\\s|$)|Plex Transcoder.* -af loudnorm=",say:"In the background, Plex was measuring how loud a file is.",todo:"Settings > Server > Library: set \"Analyze audio tracks for loudness\" to \"never\" or \"as a scheduled task\". With \"never\", new songs are not played at an even volume."},
   {when:"Plex Transcoder -i .* -ac 1 -ar 16000 -acodec pcm_s16le(\\s|$)",say:"In the background, Plex was analysing your music to find similar songs.",todo:"Settings > Server > Library: set \"Analyze audio tracks for sonic features\" to \"never\" or \"as a scheduled task\". With \"never\", new songs are left out of mixes of similar music."},
   {when:"Plex Media Fingerprinter .*\\.(flac|mp3|m4[ab]|aac|alac|ogg|opus|wma|wav|aiff?|ape|dsf)$",say:"Plex was listening to a song to recognise it, normally because it is new."},
   {when:"Plex Transcoder.*/Transcode/Detection/|Plex Media Fingerprinter",say:"In the background, Plex was listening to the sound of a video to find its intro or speech, or to a song to recognise it."},
   {when:"Plex Media Scanner.* (--generate|-g)(\\s|$)",say:"In the background, Plex was making preview pictures from your videos.",todo:"Settings > Server > Library: set \"Generate video preview thumbnails\" and \"Generate chapter thumbnails\" to \"never\". New videos then have no pictures when you jump forward or choose a chapter."},
   {when:"Plex Media Scanner.* (--analyze|-a)(\\s|$)",say:"Plex was examining a media file (length, codec, pictures). This is background work, not someone watching."},
   {when:"Plex Media Scanner.* (--scan|-s|--refresh|-r)(\\s|$)",say:"Plex was looking through your library folders for new or changed files."},
   {when:"Plex Media Scan",say:"Plex was scanning or analysing your library in the background."},
   {when:"Plex Transcoder.* (-segment_list|-manifest_name|-f ssegment|-f dash)(\\s|$)",say:"Plex was converting a video or song while someone was playing it.",play:1},
   {when:"Plex Transcoder",say:"Plex was converting a file for someone watching, or to look for intros or speech in the background.",unclear:1},
   {when:"Plex Media Serv|^PMS ",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Plex itself had a video open. That is most likely someone watching without conversion (Direct Play).",play:1},
   {when:"Plex Media Serv|^PMS ",say:"Plex was reading, often for someone watching without conversion (Direct Play) or only browsing, or it was saving or deleting files.",unclear:1},
  ]},
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.MediaEncoding/Encoder/MediaEncoder.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.Controller/MediaEncoding/EncodingHelper.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/Emby.Server.Implementations/ConfigurationOptions.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.MediaEncoding/Subtitles/SubtitleEncoder.cs
 {app:"Jellyfin",ctr:"(^|[^a-z0-9])(jellyfin)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)jellyfin(\\s|$)",
  part:"Tasks whose times were never changed are not listed.",
  tasks:{"RefreshLibrary":"Scan Media Library","RefreshChapterImages":"Extract Chapter Images","RefreshTrickplayImages":"Generate Trickplay Images","TaskExtractMediaSegments":"Media Segment Scan","KeyframeExtraction":"Keyframe Extractor","AudioNormalization":"Audio Normalization","DownloadLyrics":"Download missing lyrics","DownloadSubtitles":"Download missing subtitles"},
  is:[
   {when:"^(\\S*/)?jellyfin(\\s|$)",file:"\\.(jpe?g|png|webp)$",say:"Someone was looking through the library in Jellyfin, or it was scanning. It read a picture, for example a cover that is stored next to your videos."},
   {when:"^(\\S*/)?jellyfin(\\s|$)",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Jellyfin itself had a video open. That is most likely someone watching without conversion (Direct Play).",play:1},
   {when:"^(\\S*/)?jellyfin(\\s|$)",say:"Jellyfin was reading for someone watching without conversion or only browsing, scanning the library, or saving or deleting files.",unclear:1},
   {when:"(^|/)ffmpeg -loglevel error ",say:"In the background, Jellyfin was making the small preview pictures you see when you move along the time bar (trickplay).",todo:"Dashboard > Libraries > Manage library: turn off \"Enable trickplay image extraction\". You lose the preview pictures: Jellyfin makes no new ones, and the task \"Generate Trickplay Images\" also deletes the existing ones, unless they are saved next to the videos."},
   {when:"(^|/)ffmpeg (-f \\S+ )?(-skip_frame nokey )?-ss \\S+ -i |-threads \\d+ -v quiet -vframes 1",say:"In the background, Jellyfin was taking a still picture out of a video, for a chapter or as its cover."},
   {when:"(^|/)ffmpeg -hide_banner (-threads \\d+ )?-loglevel ",say:"In the background, the Intro Skipper add-on of Jellyfin was examining a video to find its intro and credits.",todo:"Dashboard > Scheduled Tasks > \"Detect and Analyze Media Segments\": change its time. The add-on may also examine new videos when they are added; this does not change that."},
   {when:"-af ebur128|(^|/)ffmpeg -hide_banner (-f concat -safe 0 )?-i ",say:"In the background, Jellyfin was measuring how loud your music is.",todo:"Dashboard > Libraries > Manage library: turn off \"Enable LUFS scan\" for the music library; the task \"Audio Normalization\" then skips it. New songs are no longer played at an even volume."},
   {when:"(^|/)ffmpeg (-nostdin -y -i |-dump_attachment)",say:"Jellyfin was pulling subtitles or fonts out of a video. This often happens when someone starts it, but an add-on can do it too.",unclear:1},
   {when:"ffprobe -fflags \\+genpts -v error -skip_frame nokey",say:"Jellyfin was indexing a video so that it can be cut into pieces for playing. Either someone started it or the task \"Keyframe Extractor\" ran.",unclear:1},
   {when:"(^|/)ffmpeg -analyzeduration \\S+ -probesize ",say:"Jellyfin was converting a video or song for someone who was playing it.",play:1},
   {when:"ffprobe .*-print_format json",say:"Jellyfin was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ffmpeg -async 1 ",say:"Jellyfin was recording a TV programme."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Jellyfin was working on a video, perhaps for someone watching.",unclear:1},
  ]},
 // https://emby.media/support/articles/Scheduled-Tasks.html
 // https://emby.media/support/articles/Intro-Skip.html
 // https://emby.media/community/topic/111254-thumbnail-extraction-bif-generated-for-movies-fails-for-tv-shows/
 // https://emby.media/community/topic/129502-4k-hevc-files-not-playing-since-upgrade-to-48/
 {app:"Emby",ctr:"(^|[^a-z0-9])(emby)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)EmbyServer(\\s|$|\\.dll)|/opt/emby-server/",
  is:[
   {when:"^(\\S*/)?(dotnet \\S*/)?EmbyServer",file:"\\.(jpe?g|png|webp)$",say:"Someone was looking through the library in Emby, or it was scanning. It read a picture, for example a cover that is stored next to your videos.",todo:"Settings > Library, the \"...\" menu of the library: turn on \"Keep a cached copy of images in the server's metadata folder\". This takes more space there, and scans take longer."},
   {when:"^(\\S*/)?(dotnet \\S*/)?EmbyServer(\\.dll)?(\\s|$)",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Emby itself had a video open. That is most likely someone watching without conversion (Direct Play).",play:1},
   {when:"^(\\S*/)?(dotnet \\S*/)?EmbyServer(\\.dll)?(\\s|$)",say:"Emby was reading for someone watching without conversion or only browsing, scanning the library, or saving or deleting files.",unclear:1},
   {when:"-t 00:10:00\\.000 -ac 1 |-f chromaprint",say:"In the background, Emby was examining an episode to find its intro.",todo:"Scheduled Tasks > \"Detect Episode Intros\": choose a time when the disks are awake anyway."},
   {when:"-print_graphs_file |ffmpeg-(transcode|remux|directstream)-",say:"Emby was converting a video for someone who was playing it.",play:1},
   {when:" -skip_interval \\d",say:"In the background, Emby was making the preview pictures you see when you jump through a video."},
   {when:" -skip_list \\d",say:"In the background, Emby was taking still pictures out of a video, for chapters or as its cover."},
   {when:"(^|/)ffprobe(\\s|$)",say:"Emby was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ff(mpeg|detect)(\\s|$)",say:"Emby was working on a video, perhaps for someone watching.",unclear:1},
  ]},
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Sonarr",ctr:"(^|[^a-z0-9])(sonarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Sonarr(\\s|$)",
  tasks:{"RefreshSeries":"Refresh Series","RescanSeries":"Rescan Series","CleanUpRecycleBin":"Clean Up Recycle Bin"},
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Sonarr was opening a video file to read its resolution, length and codec, usually because the file is new or changed.",todo:"Settings > Media Management, click Show Advanced, then under File Management turn off \"Analyse video files\". Sonarr then no longer knows the resolution and codec of new files. This only stops it for files that are already in your series folders: a new download is still examined once when it is brought in."},
   {file:"(^|/)sonarr_write_test\\.txt$",say:"Sonarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Sonarr(\\s|$)",file:"(^|/)\\.plexmatch$",say:"Sonarr was writing a small file that tells Plex which series this is. Plex may then scan that folder.",todo:"Settings > Metadata > Plex: turn off \"Series Plex Match File\". Plex then has to recognise the series by its folder name."},
   {when:"(^|/)Sonarr(\\s|$)",file:"\\.nfo$|(^|[-/])(poster|fanart|banner|thumb|clearlogo|landscape|season[^/]*)\\.(jpe?g|png)(\\.part)?$",say:"Sonarr was saving pictures or details next to your episodes, for a media player that reads them.",todo:"Settings > Metadata: turn off what your media player does not use. Sonarr then no longer saves these files."},
   {when:"(^|/)Sonarr(\\s|$)",say:"Sonarr was checking your series folders, looking for new releases, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Radarr",ctr:"(^|[^a-z0-9])(radarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Radarr(\\s|$)",
  tasks:{"RefreshMovie":"Refresh Movie","RescanMovie":"Rescan Movie","CleanUpRecycleBin":"Clean Up Recycle Bin"},
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Radarr was opening a video file to read its resolution, length and codec, usually because the file is new or changed.",todo:"Settings > Media Management, click Show Advanced, then under File Management turn off \"Analyze video files\". Radarr then no longer knows the resolution and codec of new files. This only stops it for files that are already in your movie folders: a new download is still examined once when it is brought in."},
   {file:"(^|/)radarr_write_test\\.txt$",say:"Radarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Radarr(\\s|$)",file:"\\.nfo$|(^|[-/])(poster|fanart|banner|thumb|clearlogo|landscape|season[^/]*)\\.(jpe?g|png)(\\.part)?$",say:"Radarr was saving pictures or details next to your movies, for a media player that reads them.",todo:"Settings > Metadata: turn off what your media player does not use. Radarr then no longer saves these files."},
   {when:"(^|/)Radarr(\\s|$)",say:"Radarr was checking your movie folders, looking for new releases, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Lidarr",ctr:"(^|[^a-z0-9])(lidarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Lidarr(\\s|$)",
  tasks:{"RefreshArtist":"Refresh Artist","RescanFolders":"Rescan Folders","CleanUpRecycleBin":"Clean Up Recycle Bin"},
  is:[
   {when:"(^|/)fpcalc(\\s|$)",say:"Lidarr was listening to a part of a music file to recognise the song.",todo:"Settings > Media Management, click Show Advanced, then set \"Allow Fingerprinting\" to \"Never\". Lidarr then recognises badly named songs less well."},
   {file:"(^|/)lidarr_write_test\\.txt$",say:"Lidarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Lidarr(\\s|$)",file:"\\.(flac|mp3|m4[ab]|aac|ogg|opus|wma|wav|aiff?|ape|dsf)$",say:"Lidarr was reading or writing the details of a music file (artist, album, title), normally because it is new or changed."},
   {when:"(^|/)Lidarr(\\s|$)",say:"Lidarr was checking your music folders, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/frontend/src/pages/Settings/Scheduler/index.tsx
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/frontend/src/Router/index.tsx
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/bazarr/app/config.py
 {app:"Bazarr",ctr:"(^|[^a-z0-9])(bazarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"/bazarr(/bin)?/(bazarr/)?(bazarr|main)\\.py",
  tasks:{"DiskIndex.sonarr":"Update All Episode Subtitles from Disk","DiskIndex.radarr":"Update All Movie Subtitles from Disk"},
  is:[
   {when:"(^|/)(ffprobe|mediainfo)(\\s|$)",say:"Bazarr was looking inside a video for the subtitles it already contains, normally because the file is new or changed."},
   {when:"subsync_worker\\.py|(^|/)ffmpeg .*-loglevel fatal -nostdin -i ",say:"Bazarr was reading a video to adjust the timing of its subtitles."},
   {when:"(^|/)ffmpeg (-y -v \\S+|-v \\S+ (-stats )?-y) -i ",say:"Bazarr was taking subtitles out of a video."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Bazarr was reading a video to take out subtitles or to adjust their timing.",unclear:1},
   {file:"(^|/)\\.bazarr_write_test$",say:"Bazarr was testing whether it may write to your media folder. It does this again and again by itself."},
   {when:"bazarr/(bazarr|main)\\.py|/bazarr\\.py",file:"\\.(mkv|mp4|avi|m4v|ts|wmv|mov|webm)$",say:"Bazarr was reading a part of a video to search for its subtitles.",todo:"Settings > Subtitles: turn on \"Skip video file hash calculation\". Bazarr may then judge less well which subtitles fit."},
   {when:"bazarr/(bazarr|main)\\.py|/bazarr\\.py",file:"\\.(srt|ass|ssa|sub|vtt)$",say:"Bazarr was reading subtitle files next to your videos. This also happens when Sonarr or Radarr refresh their lists."},
   {when:"bazarr",say:"Bazarr was looking for subtitle files next to your videos, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Prowlarr/Prowlarr/blob/v3.2.1.5871/README.md
 // https://github.com/Prowlarr/Prowlarr/blob/v3.2.1.5871/src/NzbDrone.Core/Jobs/TaskManager.cs
 {app:"Prowlarr",ctr:"(^|[^a-z0-9])(prowlarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Prowlarr(\\s|$)",
  is:[
   {when:"(^|/)Prowlarr(\\s|$)",say:"Prowlarr only manages search sites and has no media folders, so this was its own database, log or backup.",todo:"Keep its appdata folder on an SSD pool instead of the array."},
  ]},
 // https://github.com/immich-app/immich/blob/v4.0.1/docs/docs/administration/system-integrity.md
 // https://github.com/immich-app/immich/blob/v4.0.1/docs/docs/features/libraries.md
 // https://github.com/immich-app/immich/blob/v4.0.1/docs/docs/install/config-file.md
 // https://github.com/immich-app/immich/blob/v4.0.1/server/src/utils/media.ts
 {app:"Immich",ctr:"(^|[^a-z0-9])(immich)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|api|microservices))*$",prog:"^immich(-api)?(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg (.* )?-nostdin -nostats -i ",say:"Immich was converting a video while someone was watching it.",play:1},
   {when:"(^|/)ffmpeg (-skip_frame nointra|-sws_flags accurate_rnd)",say:"Immich was making the preview picture of a video, normally because it is new."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Immich was converting a video so that every browser can play it, normally because it is new."},
   {when:"(^|/)(ffprobe|exiftool)(\\s|$)",say:"Immich was reading or writing the details of a photo or video (date, place, size), normally because it is new."},
   {when:"(^|/)pg_dump(all)?(\\s|$)",say:"Immich was saving a safety copy of its database, which it does at a set time."},
   {when:"^immich-api(\\s|$)",say:"Most likely someone was looking at photos, or a phone was uploading them, perhaps by itself."},
   {when:"^immich(\\s|$)",say:"In the background, Immich was processing new photos, saving its database, checking your files or scanning external libraries.",unclear:1},
  ]},
 {app:"Immich machine learning",ctr:"(^|[^a-z0-9])immich[-_. ]?machine[-_. ]?learning([-_. ]?[0-9])*$",prog:"immich_ml",
  is:[
   {when:"immich_ml",say:"The part of Immich that recognises faces and things was most likely loading its models.",unclear:1},
  ]},
 // https://github.com/nextcloud/documentation/blob/stable35/admin_manual/configuration_server/background_jobs_configuration.rst
 // https://github.com/nextcloud/previewgenerator/blob/master/README.md
 {app:"Nextcloud",ctr:"(^|[^a-z0-9])(nextcloud)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|aio|fpm|apache|cron))*$",prog:"/nextcloud/(cron\\.php|occ)",
  is:[
   {file:"(^|/)nextcloud\\.log(\\.\\d+)?$",only:"\\.(log|db)([-.]\\w+)?$|rootcerts",say:"Nextcloud was writing its log file, which is in the folder with your files unless set otherwise. It did not need your files for this.",todo:"In Nextcloud's config.php, set 'logfile' to a path on an SSD pool that the container can see, then restart the container."},
   {file:"(^|/)audit\\.log(\\.\\d+)?$",only:"\\.(log|db)([-.]\\w+)?$|rootcerts",say:"Nextcloud was writing its audit log, which is in the folder with your files unless set otherwise.",todo:"In Nextcloud's config.php, set 'logfile_audit' to a path on an SSD pool that the container can see, then restart the container."},
   {file:"(^|/)files_external/rootcerts\\.crt$",only:"\\.(log|db)([-.]\\w+)?$|rootcerts",say:"Nextcloud was reading its list of trusted certificates, which it keeps in the folder with your files. It did not need your files for this."},
   {when:"/memories/bin-ext/|exiftool\\S* -stay_open|occ memories:index",say:"The Memories app of Nextcloud was reading the details of your photos, normally in the background.",todo:"Nextcloud > Administration settings > Memories: choose \"Disable background indexing\". New photos then do not appear in Memories until you run its index command yourself."},
   {when:"/recognize/src/classifier_\\w+\\.js",say:"In the background, the Recognize app of Nextcloud was looking at photos, videos or music to add tags or find faces."},
   {when:"(^|/)ffmpeg .*-f mjpeg -vframes 1",say:"Nextcloud was making the preview picture of a video, for someone who opened the folder or in the background.",unclear:1},
   {when:"occ preview:(pre-)?generate",say:"Nextcloud was making preview pictures of your files, started by a schedule or by hand."},
   {when:"occ files:scan",say:"Nextcloud was looking through its folders for changed files, started by a schedule or by hand."},
   {when:"cron\\.php",say:"Nextcloud was doing its regular background work."},
   {when:"(^|[\\s/])occ(\\s|$)",say:"Nextcloud was running one of its maintenance commands, started by a schedule, by hand, or because the container was starting. This is not somebody opening files."},
   {when:"(^|/)(apache2|httpd|php-fpm|php)(\\s|$|:)",say:"Someone was using Nextcloud, or a phone or computer was syncing with it.",unclear:1},
  ]},
 // https://github.com/qbittorrent/qBittorrent/blob/release-5.3.2/src/webui/www/private/views/preferences.html
 {app:"qBittorrent",ctr:"(^|[^a-z0-9])(qbittorrent|qbit)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|nox|official))*$",prog:"(^|/)qbittorrent(-nox\\S*)?(\\s|$)",
  is:[
   {file:"/BT_backup/.*\\.(fastresume|torrent)$",only:"/BT_backup/|\\.(conf|log|lock|dat)$",say:"qBittorrent was saving the progress of your torrents, which it does regularly while they are active. It did not need the downloaded files for this.",todo:"Keep its appdata folder on an SSD pool."},
   {when:"(^|/)qbittorrent(-nox\\S*)?(\\s|$)",say:"qBittorrent was sharing files with other people, downloading, or checking a finished download.",unclear:1},
  ]},
 // https://github.com/transmission/transmission/blob/4.1.5/web/src/prefs-dialog.js
 // https://github.com/transmission/transmission/blob/4.1.5/web/src/overflow-menu.js
 {app:"Transmission",ctr:"(^|[^a-z0-9])(transmission)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|openvpn))*$",prog:"(^|/)transmission-daemon(\\s|$)|^transmission-da",
  is:[
   {when:"transmission-da",say:"Transmission was sharing files with other people, downloading, or checking a download.",unclear:1},
  ]},
 // https://github.com/deluge-torrent/deluge/blob/deluge-2.2.0/deluge/ui/web/js/deluge-all/preferences/QueuePage.js
 {app:"Deluge",ctr:"(^|[^a-z0-9])(deluge)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)deluged(\\s|$)",
  is:[
   {when:"(^|/)deluged(\\s|$)",say:"Deluge was sharing files with other people, downloading, or checking a download.",unclear:1},
  ]},
 // https://github.com/sabnzbd/sabnzbd/blob/5.2.1/sabnzbd/skintext.py
 // https://github.com/sabnzbd/sabnzbd/blob/5.2.1/sabnzbd/constants.py
 {app:"SABnzbd",ctr:"(^|[^a-z0-9])(sabnzbd|sab)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"SABnzbd(\\.py)?",
  is:[
   {when:"(^|/)(unrar|7zz?|par2)(\\s|$)",reads:1,say:"SABnzbd was repairing or unpacking a finished download.",todo:"Config > Folders: put \"Temporary Download Folder\" on an SSD. The finished files are still written to their own folder."},
   {when:"SABnzbd",say:"SABnzbd was downloading, checking or repairing a download, or moving a finished one to its folder.",unclear:1},
  ]},
 // https://github.com/nzbgetcom/nzbget/blob/v26.3/nzbget.conf
 {app:"NZBGet",ctr:"(^|[^a-z0-9])(nzbget)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)nzbget(\\s|$)",
  is:[
   {when:"(^|/)(unrar|7zz?)(\\s|$)",reads:1,say:"NZBGet was unpacking a finished download.",todo:"Settings > Paths: put \"InterDir\" on an SSD. The finished files are still written to their own folder."},
   {when:"(^|/)nzbget(\\s|$)",say:"NZBGet was downloading, repairing or moving a download, or looking for new jobs in its incoming folder.",unclear:1},
  ]},
 // https://docs.syncthing.net/users/syncing.html
 // https://github.com/syncthing/syncthing/blob/v2.2.0/gui/default/syncthing/folder/editFolderModalView.html
 {app:"Syncthing",ctr:"(^|[^a-z0-9])(syncthing)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)syncthing(\\s|$)",
  is:[
   {file:"(^|/)\\.stversions(/|$)",say:"Syncthing was working in the folder where it keeps old versions of your files, usually to remove those that are too old.",todo:"Open the folder in Syncthing > Edit > File Versioning: raise \"Cleanup Interval\". Old versions then stay a little longer."},
   {when:"(^|/)syncthing(\\s|$)",say:"Syncthing was checking a folder for changes or copying files to or from another device.",unclear:1},
  ]},
 // https://docs.tdarr.io/docs/library-setup/source-options/
 {app:"Tdarr",ctr:"(^|[^a-z0-9])(tdarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|node))*$",prog:"Tdarr_(Server|Node)",
  is:[
   {when:"(^|/)(ffprobe|mediainfo|exiftool)(\\s|$)|/run-scanner-tool\\.js",say:"Tdarr was reading the details of a video to decide whether it needs work.",todo:"In the library's Source tab: turn off \"Hourly Scan (Find new)\" and raise \"Folder watch scan interval\". New files are then converted later."},
   {when:"(^|/)(ffmpeg|tdarr-ffmpeg|HandBrakeCLI)(\\s|$)",say:"In the background, Tdarr was converting a video or testing it for damage."},
   {when:"Tdarr_(Server|Node)",say:"Tdarr was looking through your library folders or moving a converted file.",unclear:1},
  ]},
 // https://github.com/Unmanic/unmanic-documentation/blob/master/docs/configuration/libraries/library_scanner.mdx
 // https://github.com/Unmanic/unmanic/blob/0.4.1/unmanic/config.py
 {app:"Unmanic",ctr:"(^|[^a-z0-9])(unmanic)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)unmanic(\\s|$)",
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Unmanic was reading the details of a video to decide whether it needs work.",todo:"If \"Enable periodic library scans\" is on in Settings > Library, raise \"Library scan schedule in minutes\" there or turn the scans off. New files are then converted later, or only when you start a scan yourself."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"In the background, Unmanic was converting a video."},
   {when:"(^|/)unmanic(\\s|$)",say:"Unmanic was looking through your library folders or moving a converted file.",unclear:1},
  ]},
 // https://docs.duplicati.com/getting-started/set-up-a-backup-in-the-ui
 // https://docs.duplicati.com/configuration-and-management/scheduling-and-running-backups-in-order
 {app:"Duplicati",ctr:"(^|[^a-z0-9])(duplicati)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)duplicati(-server|-cli)?(\\s|$)|^duplicati-serve",
  is:[
   {file:"\\.d(block|index|list)\\.(zip|7z)(\\.(aes|gpg))?$",say:"Duplicati was working on its backup files: saving a backup, checking it, or removing old versions."},
   {when:"duplicati",say:"Duplicati was making, checking or restoring a backup, or saving its own data.",unclear:1},
  ]},
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/docs/docs/configuration/record.md
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/frigate/record/record.py
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/frigate/record/maintainer.py
 {app:"Frigate",ctr:"(^|[^a-z0-9])(frigate)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)frigate[.:]|python3? .*-m frigate",
  is:[
   {file:"(^|/)frigate\\.db(-wal|-shm|-journal)?$",say:"Frigate was saving its database, the list of what it recorded.",todo:"If the file is in the same share as the recordings: stop Frigate, move the file to its config folder on an SSD pool, and set database > path to /config/frigate.db in Frigate's config file. Without moving it, the list of old recordings is lost."},
   {when:"frigate\\.record|(^|/)ffmpeg -hide_banner -y -i ",say:"Frigate was saving camera recordings."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Frigate was receiving a camera picture or making a clip.",unclear:1},
   {when:"^nginx: worker",say:"Someone, or another app, was opening camera recordings or pictures."},
   {when:"frigate",say:"Frigate was saving, deleting or showing camera recordings.",unclear:1},
  ]},
 // https://github.com/navidrome/website/blob/master/content/en/docs/usage/configuration/options.md
 // https://github.com/navidrome/navidrome/blob/v0.66.0/consts/consts.go
 {app:"Navidrome",ctr:"(^|[^a-z0-9])(navidrome)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)navidrome(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg (-ss \\S+ )?-i .* -map 0:a:0(\\s|$)|(^|/)ffmpeg -ss \\S+ -i ",say:"Navidrome was converting a song for someone who was listening.",play:1},
   {when:" -map 0:v -map -0:V",say:"Navidrome was taking the cover picture out of a music file."},
   {when:"(^|/)navidrome scan(\\s|$)",say:"Navidrome was looking through your music folder for new or changed songs."},
   {when:"(^|/)ffprobe -v error -select_streams a:0 ",say:"Navidrome was reading the details of a song that an app asked to play.",play:1},
   {when:"(^|/)(navidrome|ffmpeg|ffprobe)(\\s|$)",say:"Navidrome was playing a song without conversion or looking through your music folder.",unclear:1},
  ]},
 // https://github.com/audiobookshelf/audiobookshelf-client-react/blob/HEAD/src/locales/en-us.json
 // https://github.com/advplyr/audiobookshelf/blob/v3.0.1/server/objects/Stream.js
 // https://github.com/advplyr/audiobookshelf/blob/v3.0.1/server/libs/nodeFfprobe/index.js
 {app:"Audiobookshelf",ctr:"(^|[^a-z0-9])(audiobookshelf|abs)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)audiobookshelf(/|\\s|$)",
  is:[
   {when:"(^|/)ffmpeg (.* )?(-seek_timestamp 1|-noaccurate_seek)(\\s|$)",say:"Audiobookshelf was converting a book or podcast for someone who was listening.",play:1},
   {when:"(^|/)ffprobe(\\s|$)",say:"Audiobookshelf was reading the details of an audio file, normally because it is new or changed."},
   {when:"(^|/)ffmpeg (-f mp4 )?(-safe 0 -f concat )?-i .* -y -f mp4 -map 0:a -acodec ",say:"Audiobookshelf was joining the files of a book into one M4B file, which somebody started on its page."},
   {when:"(^|/)ffmpeg .*/ffmetadata\\.txt ",say:"Audiobookshelf was writing the details of a book into its audio files, which somebody started on its page."},
   {when:"(^|/)(ffmpeg|node)(\\s|$)",say:"Audiobookshelf was playing something, looking through your folders or changing a file.",unclear:1},
  ]},
 // https://github.com/gotson/komga/blob/1.30.3/komga-webui/src/components/dialogs/LibraryEditDialog.vue
 // https://github.com/gotson/komga/blob/1.30.3/komga/src/main/kotlin/org/gotson/komga/domain/model/Library.kt
 {app:"Komga",ctr:"(^|[^a-z0-9])(komga)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"komga[^ ]*\\.jar|org\\.gotson\\.komga",
  is:[
   {when:"(^|/)java(\\s|$)|komga",say:"Komga was looking through your book folders or opening a book for a reader.",unclear:1},
  ]},
 // https://github.com/Kareadita/Kavita/blob/v0.9.2/UI/Web/src/assets/langs/en.json
 // https://github.com/Kareadita/Kavita/blob/v0.9.2/Kavita.Database/Seed.cs
 {app:"Kavita",ctr:"(^|[^a-z0-9])(kavita)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Kavita(\\s|$)",
  is:[
   {when:"(^|/)Kavita(\\s|$)",say:"Kavita was looking through your book folders or opening a book for a reader.",unclear:1},
  ]},
 // https://docs.photoprism.app/getting-started/config-options/
 // https://github.com/photoprism/photoprism/blob/261223-0b3d1d45a/internal/config/flags.go
 {app:"PhotoPrism",ctr:"(^|[^a-z0-9])(photoprism)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)photoprism(\\s|$)",
  is:[
   {file:"/(storage|backup)/albums/.*\\.yml$",say:"In the background, PhotoPrism was saving a copy of your album details.",todo:"In the container settings, set PHOTOPRISM_BACKUP_ALBUMS to false. Album details are then no longer saved outside the database."},
   {file:"(^|/)config/hub\\.yml$",only:"/config/",say:"PhotoPrism was renewing its key for the world map. It did not need your photos for this."},
   {when:"(^|/)(heif-dec|heif-convert|darktable-cli|rawtherapee-cli)(\\s|$)|(^|/)ffmpeg -hide_banner -loglevel error -y -strict -2 -hwaccel none -err_detect ignore_err ",say:"PhotoPrism was making a preview picture of a photo or video, normally because it is new."},
   {when:"(^|/)exiftool(\\s|$)",say:"PhotoPrism was reading the details of a photo or video (date, place, size), normally because it is new."},
   {when:"(^|/)photoprism (index|import)(\\s|$)",say:"PhotoPrism was looking through your photos for new ones, started by a schedule or by hand."},
   {when:"(^|/)(photoprism|ffmpeg|exiftool|darktable-cli|rawtherapee-cli)(\\s|$)",say:"PhotoPrism was showing photos, taking in new ones, or doing its regular background work.",unclear:1},
  ]},
 // https://docs.paperless-ngx.com/configuration/
 // https://github.com/paperless-ngx/paperless-ngx/blob/v3.6.3/src/documents/sanity_checker.py
 {app:"Paperless-ngx",ctr:"(^|[^a-z0-9])(paperless(-ngx)?)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|webserver|ngx))*$",prog:"paperless\\.asgi",
  is:[
   {when:"document_consumer",say:"Paperless was watching its inbox folder for new documents."},
   {when:"\\[celery beat\\]|paperless beat(\\s|$)",say:"Paperless was saving the timetable of its background jobs. It does not read your documents."},
   {when:"manage\\.py document_exporter(\\s|$)",say:"Paperless was making a copy of all your documents (its export), started by a schedule or by hand."},
   {when:"manage\\.py (?!document_consumer)\\w",say:"Paperless was running one of its maintenance commands, started by a schedule, by hand, or because the container was starting."},
   {when:"--app paperless |\\[celeryd:",say:"Paperless was reading a new document, or doing its regular background work, such as fetching mail, learning how you sort documents, or checking them all.",unclear:1},
   {when:"paperless|granian",say:"Someone was looking at documents in Paperless, or it was saving its own data.",unclear:1},
  ]},
 // https://github.com/AnalogJ/scrutiny/blob/v0.11.0/README.md
 // https://github.com/AnalogJ/scrutiny/blob/v0.11.0/rootfs/etc/cron.d/scrutiny
 {app:"Scrutiny",ctr:"(^|[^a-z0-9])(scrutiny)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|omnibus|collector))*$",prog:"(^|/)scrutiny(-collector-metrics)?(\\s|$)|^scrutiny-collec",
  is:[
   {when:"(^|/)smartctl(\\s|$)|scrutiny-collec",say:"Scrutiny was asking your disks about their health, which it does at set times. It does not read your files.",ask:1,todo:"In the container settings, set COLLECTOR_CRON_SCHEDULE to an hour when the disks are awake anyway. Keep its appdata folder on an SSD pool."},
   {when:"(^|/)(influxd|scrutiny)(\\s|$)",say:"Scrutiny was saving its own data. It does not read your files.",todo:"Keep its appdata folder on an SSD pool."},
  ]},
 // https://www.home-assistant.io/integrations/recorder/
 {app:"Home Assistant",ctr:"(^|[^a-z0-9])(home[-_. ]?assistant(-core|-container)?|hass)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|\\s)-m homeassistant(\\s|$)|(^|/)hass(\\s|$)",
  is:[
   {file:"/backups?/[^/]+\\.tar$",say:"Home Assistant was making or reading a backup of itself."},
   {file:"\\.mp4(\\.tmp)?$",say:"Home Assistant was saving a camera recording, or someone was watching a video from its media folder.",unclear:1},
   {file:"(^|/)home-assistant_v2\\.db(-wal|-shm|-journal)?$",say:"Home Assistant was saving its history, which it does all the time.",todo:"Keep the folder that belongs to /config on an SSD pool."},
   {when:"homeassistant|(^|/)hass(\\s|$)",say:"Home Assistant was most likely saving its history, but it can also be a backup or a camera recording.",unclear:1},
  ]},
 // https://github.com/netdata/netdata/blob/v2.13.2/src/database/README.md
 // https://github.com/netdata/netdata/blob/v2.13.2/src/go/plugin/go.d/collector/smartctl/metadata.yaml
 {app:"Netdata",ctr:"(^|[^a-z0-9])(netdata)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)netdata(\\s|$)|(^|/)go\\.d\\.plugin(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",ask:1,say:"Netdata was asking your disks about their health."},
   {when:"(^|/)netdata(\\s|$)",say:"Netdata was saving its measurements, which it does all the time.",todo:"Keep the folder with its data (/var/cache/netdata) on an SSD pool, not on the array."},
   {when:"\\.plugin(\\s|$)|/plugins\\.d/",say:"Netdata was measuring something on your server.",unclear:1},
  ]},
 {app:"LazyLibrarian",ctr:"(^|[^a-z0-9])(lazylibrarian)([-_. ]?(calibre|docker|[0-9]))*$",prog:"(^|/)LazyLibrarian\\.py(\\s|$)",
  is:[
   {when:"LazyLibrarian\\.py",say:"LazyLibrarian was looking through your book folders, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 {app:"Calibre-Web",ctr:"(^|[^a-z0-9])(calibre[-_. ]?web)([-_. ]?(automated|docker|[0-9]))*$",prog:"/calibre-web(-automated)?/cps\\.py(\\s|$)",
  is:[
   {when:"cps\\.py",say:"Calibre-Web was reading your book library, for someone who opened it or for its own work.",unclear:1},
  ]},
 // https://filebrowserquantum.com/en/docs/features/indexing/
 {app:"FileBrowser Quantum",ctr:"(^|[^a-z0-9])(file[-_. ]?browser[-_. ]?quantum)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)filebrowser(\\s|$)",say:"FileBrowser Quantum was looking through your folders to keep its search list up to date, or showing files to someone.",unclear:1},
  ]},
 {app:"File Browser",ctr:"(^|[^a-z0-9])(file[-_. ]?browser)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)filebrowser(\\s|$)",
  is:[
   {when:"^\\./filebrowser(\\s|$)",say:"File Browser was showing files to someone, or looking through your folders to keep its search list up to date.",unclear:1},
   {when:"(^|/)filebrowser(\\s|$)",say:"File Browser was most likely showing, searching or copying files for someone."},
  ]},
 {app:"Resilio Sync",ctr:"(^|[^a-z0-9])(resilio)([-_. ]?(sync|docker|[0-9]))*$",prog:"(^|/)rslsync(\\s|$)",
  is:[
   {when:"(^|/)rslsync(\\s|$)",say:"Resilio Sync was checking your folders for changes or copying files to or from another device.",unclear:1},
  ]},
 {app:"Tvheadend",ctr:"(^|[^a-z0-9])(tvheadend)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)tvheadend(\\s|$)",
  is:[
   {when:"(^|/)tvheadend(\\s|$)",say:"Tvheadend was recording or playing TV, or saving its own data.",unclear:1},
  ]},
 {app:"JDownloader",ctr:"(^|[^a-z0-9])(jdownloader)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"JDownloader\\.jar",
  is:[
   {when:"(^|/)java(\\s|$)|JDownloader",say:"JDownloader was downloading, unpacking a finished download, or saving its own data.",unclear:1},
  ]},
 {app:"Medusa",ctr:"(^|[^a-z0-9])(medusa)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"/medusa/(start|SickBeard)\\.py(\\s|$)",
  is:[
   {when:"/medusa/|(^|[\\s/])start\\.py(\\s|$)",say:"Medusa was checking your series folders, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 {app:"MeTube",ctr:"(^|[^a-z0-9])(metube)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)metube(\\s|$)",
  is:[
   {file:"/\\.metube(/|$)",only:"/\\.metube(/|$)",say:"MeTube was saving its own lists (queue, history, subscriptions), which are in the download folder unless set otherwise.",todo:"Stop MeTube, move the folder .metube from your download folder to an SSD pool, and set STATE_DIR in the container settings to its new place. Without moving it, the queue and subscriptions are lost."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"MeTube was saving a video from the internet, because someone asked for it or MeTube follows the channel or playlist."},
   {when:"app/main\\.py",say:"MeTube was saving a video from the internet, or someone had opened its page or a saved video.",unclear:1},
  ]},
 {app:"HandBrake",ctr:"(^|[^a-z0-9])(handbrake)([-_. ]?(for[-_. ]nvidia|nvenc|docker|[0-9]))*$",prog:"(^|/)ghb(\\s|$)",
  is:[
   {when:"(^|/)HandBrakeCLI(\\s|$)",say:"HandBrake was converting a video from its watch folder."},
   {when:"(^|/)find .*-printf %T@:%s:%p:%m",say:"HandBrake was looking for new videos in its watch folder.",todo:"Put the folder that belongs to /watch on an SSD pool, or set AUTOMATED_CONVERSION_CHECK_INTERVAL in the container settings to more seconds. New videos are then converted later."},
   {when:"(^|/)ghb(\\s|$)",say:"Someone was using HandBrake, or it was converting a video that someone had added."},
  ]},
 {app:"Stash",ctr:"(^|[^a-z0-9])(stash)([-_. ]?(s6|app|docker|[0-9]))*$",prog:"(^|/)stash(\\s|$)",
  is:[
   {play:1,when:"(^|/)ffmpeg -hide_banner -v error ",say:"Stash was converting a video for someone who was playing it."},
   {when:"(^|/)ffmpeg -v error -y ",say:"In the background, Stash was making preview pictures, a fingerprint or a converted copy of a video."},
   {when:"(^|/)ffprobe -v quiet -print_format json",say:"Stash was reading the details of a video, normally because it is new or changed."},
   {when:"^(\\S*/)?stash(\\s|$)",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Stash itself had a video open. That is most likely someone watching without conversion.",play:1},
   {when:"(^|/)(stash|ffmpeg|ffprobe)(\\s|$)",say:"Stash was looking through your folders, making preview pictures, or playing a video.",unclear:1},
  ]},
 {app:"Readarr",ctr:"(^|[^a-z0-9])(readarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Readarr(\\s|$)",
  is:[
   {file:"(^|/)readarr_write_test\\.txt$",say:"Readarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Readarr(\\s|$)",say:"Readarr was checking your book folders, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/influxdata/telegraf/blob/master/plugins/inputs/smart/smart.go
 {app:"Telegraf",ctr:"(^|[^a-z0-9])(telegraf|grafana[-_. ]?unraid[-_. ]?stack)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)telegraf(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",say:"Telegraf was asking your disks about their health and temperature, for a dashboard such as Grafana. It does not read your files.",todo:"In telegraf.conf, put a # before each line of the [[inputs.smart]] section, then restart the container. Your dashboard then shows no disk health any more.",ask:1},
  ]},
 // https://github.com/MauriceNino/dashdot/blob/main/apps/server/src/data/storage/static.ts
 {app:"Dash.",ctr:"(^|[^a-z0-9])(dash(dot|\\.))([-_. ]?(nvidia|docker|[0-9]))*$",prog:"(^|/)server/dist/index\\.cjs(\\s|$)",
  is:[
   {when:"(^|/)(smartctl|lsblk|df)(\\s|$)",say:"Dash. was looking up your disks and how full they are, to show it on its page. It does this in the background too, when nobody has the page open.",todo:"In the container settings, set DASHDOT_DISABLE_BACKGROUND_STATS_COLLECTION to true. Dash. then collects numbers only while its page is open, so its graphs start empty.",ask:1},
  ]},
 // https://github.com/henrygd/beszel/blob/main/agent/smart.go
 {app:"Beszel",ctr:"(^|[^a-z0-9])(beszel[-_. ]agent)([-_. ]?(alpine|nvidia|intel|[0-9]))*$",prog:"(^|/)beszel-agent(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",say:"Beszel was asking your disks about their health. It leaves sleeping disks alone, but wakes each one once after the agent starts.",todo:"In the settings of the agent container, set EXCLUDE_SMART to this disk, for example /dev/sda. Beszel then no longer shows the health of that disk.",ask:1},
  ]},
 // https://github.com/prometheus-community/smartctl_exporter/blob/master/readjson.go
 {app:"smartctl exporter",ctr:"(^|[^a-z0-9])(smartctl[-_. ]exporter)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)smartctl_exporter(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",say:"The smartctl exporter was asking your disks about their health, for a dashboard such as Grafana. It does not read your files.",ask:1},
  ]},
 // https://github.com/nicolargo/glances/blob/master/glances/plugins/smart/data.py
 {app:"Glances",ctr:"(^|[^a-z0-9])(glances)([-_. ]?(full|docker|[0-9]))*$",prog:"(^|\\s)-m glances(\\s|$)|(^|/)glances(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",say:"Glances was asking your disks about their health, without checking first whether a disk is asleep.",todo:"In glances.conf, set disable=True under [smart]. Glances then no longer shows disk health.",ask:1},
  ]},
 // https://github.com/jbartlett777/DiskSpeed
 {app:"DiskSpeed",ctr:"(^|[^a-z0-9])(diskspeed)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)(dd if=/dev/|hdparm )",say:"DiskSpeed was measuring how fast your disks are, or looking for disks. Somebody starts this by hand on its page.",ask:1},
  ]},
 // https://github.com/minio/minio/blob/master/docs/config/README.md
 {app:"MinIO",ctr:"(^|[^a-z0-9])(minio)([-_. ]?(server|docker|[0-9]))*$",prog:"(^|/)minio(\\s|$)",
  is:[
   {file:"/\\.minio\\.sys/(multipart/|tmp/.*/part\\.\\d)",say:"MinIO was storing a file that an app or a person sent to it."},
   {file:"/\\.minio\\.sys/tmp(/|$)",say:"MinIO was checking its storage, which it does all the time, or storing a small file.",unclear:1},
   {file:"/\\.minio\\.sys(/|$)",only:"/\\.minio\\.sys(/|$)",say:"MinIO was checking its storage, which it does all the time, even when nobody uses it."},
   {when:"(^|/)minio(\\s|$)",say:"MinIO was checking its storage, or storing or reading files for an app that uses it.",unclear:1},
  ]},
 // https://github.com/kopia/kopia/blob/master/cli/command_server_start.go
 {app:"Kopia",ctr:"(^|[^a-z0-9])(kopia)([-_. ]?(ui|server|docker|[0-9]))*$",prog:"(^|/)kopia(\\s|$)",
  is:[
   {file:"(^|/)kopia\\.(repository|blobcfg|maintenance)\\.f$",when:"(^|/)kopia (.* )?server(\\s|$)",say:"Kopia was checking or tidying up its backup folder, which it also does between backups."},
   {when:"(^|/)kopia (.* )?restore(\\s|$)",say:"Kopia was getting files back from a backup."},
   {when:"(^|/)kopia (.* )?snapshot create(\\s|$)",say:"Kopia was making a backup."},
   {when:"(^|/)kopia (.* )?snapshot verify(\\s|$)",say:"Kopia was checking that the backups can be read."},
   {when:"(^|/)kopia (.* )?maintenance run(\\s|$)",say:"Kopia was tidying up its backup folder."},
   {when:"(^|/)kopia(\\s|$)",say:"Kopia was making a backup, checking its backup folder, or getting files back from it.",unclear:1},
  ]},
 // https://github.com/rakshasa/rtorrent/wiki
 {app:"rTorrent",ctr:"(^|[^a-z0-9])(rtorrent|rutorrent)([-_. ]?(rutorrent|flood|docker|vpn|[0-9]))*$",prog:"(^|/)rtorrent(\\s|$)",
  is:[
   {file:"(^|/)[0-9A-F]{40}\\.torrent(\\.\\w+)*$|(^|/)rtorrent\\.dht_cache(\\.new)?$",say:"rTorrent was saving its list of torrents, which it does regularly, even when nothing is downloading.",todo:"Keep its session folder (session.path.set in rTorrent's config file) on an SSD pool. Move the existing folder along."},
   {when:"(^|/)rtorrent(\\s|$)",say:"rTorrent was sharing files with other people, downloading, or checking a download.",unclear:1},
  ]},
 // https://github.com/uroni/urbackup-server-docker/blob/master/entrypoint.sh
 {app:"UrBackup",ctr:"(^|[^a-z0-9])(urbackup)([-_. ]?(server|docker|[0-9]))*$",prog:"(^|/)urbackupsrv(\\s|$)",
  is:[
   {file:"(^|/)backup_server(_\\w+)?\\.(db|lmdb)([-_]\\w+)?$",say:"UrBackup was using its own database, which it does all the time.",todo:"Keep the folder that belongs to /var/urbackup on an SSD pool. The backups themselves can stay on the array."},
   {when:"(^|/)urbackupsrv(\\s|$)",say:"UrBackup was backing up a computer, tidying up old backups, or saving its own data.",unclear:1},
  ]},
 // https://github.com/gilbertchen/duplicacy/wiki
 {app:"Duplicacy",ctr:"(^|[^a-z0-9])(duplicacy)([-_. ]?(web|cli|docker|[0-9]))*$",prog:"(^|/)duplicacy(_web)?(_linux_\\w+?_[\\d.]+)?(\\s|$)",
  is:[
   {when:"(^|/)duplicacy\\S* (-\\S+ )*backup(\\s|$)",say:"Duplicacy was making a backup."},
   {when:"(^|/)duplicacy\\S* (-\\S+ )*check(\\s|$)",say:"Duplicacy was checking that your backups are complete."},
   {when:"(^|/)duplicacy\\S* (-\\S+ )*prune(\\s|$)",say:"Duplicacy was removing old backups."},
   {when:"(^|/)duplicacy",say:"Duplicacy was working on your backups.",unclear:1},
  ]},
 // https://github.com/jlesage/docker-crashplan-pro
 {app:"CrashPlan",ctr:"(^|[^a-z0-9])(crashplan)([-_. ]?(pro|enterprise|docker|[0-9]))*$",prog:"CrashPlanService|com\\.backup42\\.service\\.CPService",
  is:[
   {when:"CrashPlanService|CPService",say:"CrashPlan was making a backup, or looking through your files for changes.",unclear:1},
  ]},
 // https://github.com/mbentley/docker-timemachine/blob/master/README.md
 {app:"Time Machine",ctr:"(^|[^a-z0-9])(time[-_. ]?machine)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)smbd",say:"A Mac was most likely making or tidying up its Time Machine backup."},
  ]},
 // https://github.com/haiwen/seafile-server/blob/master/controller/seafile-controller.c
 {app:"Seafile",ctr:"(^|[^a-z0-9])(seafile)([-_. ]?(server|mc|pro|docker|[0-9]))*$",prog:"(^|/)(seaf-server|seafile-controller|seaf-fsck|seafserv-gc)(\\s|$)",
  is:[
   {when:"(^|/)seafserv-gc(\\s|$)",say:"Seafile was removing data that is no longer needed."},
   {when:"(^|/)seaf-fsck(\\s|$)",say:"Seafile was checking its data for damage."},
   {when:"(^|/)seaf",say:"Seafile was syncing files with a device, showing or storing files for someone, or doing its own work in its data folder.",unclear:1},
  ]},
 // https://github.com/ZoneMinder/zoneminder/blob/master/scripts/zmpkg.pl.in
 {app:"ZoneMinder",ctr:"(^|[^a-z0-9])(zoneminder)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)(zmc|zmaudit\\.pl|zmfilter\\.pl)(\\s|$)",
  is:[
   {when:"(^|/)zmaudit\\.pl(\\s|$)",say:"ZoneMinder was comparing its list of recordings with the files on the disk.",todo:"ZoneMinder > Options > System: turn off RUN_AUDIT. Leftover files of deleted recordings are then no longer cleaned up by themselves."},
   {when:"(^|/)zmfilter\\.pl(\\s|$)",say:"ZoneMinder was applying your filters, for example to delete old recordings."},
   {when:"(^|/)zmc(\\s|$)",say:"ZoneMinder was saving a camera recording."},
   {when:"(^|/)(apache2|nph-zms|zms)(\\s|$)",say:"Someone, or another app, was looking at camera recordings in ZoneMinder."},
  ]},
 // https://github.com/proxmox/proxmox-backup/tree/master/src/bin
 {app:"Proxmox Backup Server",ctr:"(^|[^a-z0-9])(proxmox[-_. ]?backup([-_. ]?server)?|pbs)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)proxmox-backup-(proxy|api)",
  is:[
   {file:"\\.tmp_[df]idx$",say:"Proxmox Backup Server was storing a backup that a computer or virtual machine sent to it."},
   {when:"proxmox-bac",say:"Proxmox Backup Server was storing or checking backups, or looking after its storage, which it also does when no backup runs.",unclear:1},
  ]},
 // https://github.com/binhex/arch-minidlna/blob/HEAD/run/nobody/minidlna.sh
 {app:"MiniDLNA",ctr:"(^|[^a-z0-9])(minidlna|readymedia)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)minidlnad(\\s|$)",
  is:[
   {when:"(^|/)minidlnad (.* )?-R(\\s|$)",say:"MiniDLNA was reading all your media again to rebuild its list, which it does after each start, or a TV or another player was using it.",unclear:1},
   {when:"(^|/)minidlnad(\\s|$)",say:"MiniDLNA was looking through your media folders, or a TV or another player was using it.",unclear:1},
  ]},
 // https://help.roonlabs.com/portal/en/kb/articles/roon-server-on-linux
 {app:"Roon",ctr:"(^|[^a-z0-9])((docker[-_. ]?)?roon)([-_. ]?(server|core|docker|[0-9]))*$",prog:"(^|/)Roon(Server|Appliance)(\\s|$)|Roon(Server|Appliance)\\.(dll|exe)|/RAATServer",
  is:[
   {when:"Roon|RAATServer",say:"Roon was playing music, or watching your music folders for new albums, which it does all the time.",unclear:1},
  ]},
 // https://github.com/tquizzle/clamav-alpine/blob/HEAD/scan.sh
 {app:"ClamAV",ctr:"(^|[^a-z0-9])(clamav)([-_. ]?(alpine|docker|daemon|[0-9]))*$",prog:"(^|/)(clamscan|clamdscan|clamd)(\\s|$)",
  is:[
   {file:"\\.(cvd|cld|cdiff)$",only:"\\.(cvd|cld|cdiff|sign|dat)$|/tmp\\.",say:"ClamAV was loading or updating its list of known viruses. It did not need your files for this.",todo:"Keep the folder that belongs to /var/lib/clamav on an SSD pool."},
   {when:"(^|/)freshclam(\\s|$)",say:"ClamAV was updating its list of known viruses."},
   {when:"(^|/)(clamscan|clamdscan|clamd)(\\s|$)",say:"ClamAV was reading your files to check them for viruses. It reads whole files, which can take many hours."},
  ]},
 // https://github.com/hotio/whisparr
 {app:"Whisparr",ctr:"(^|[^a-z0-9])(whisparr)([-_. ]?(app|server|web|docker|main|vpn|v?[0-9]|nightly|develop))*$",prog:"(^|/)Whisparr(\\s|$)",
  is:[
   {file:"(^|/)whisparr_write_test\\.txt$",say:"Whisparr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)ffprobe(\\s|$)",say:"Whisparr was opening a video file to read its resolution, length and codec, usually because the file is new or changed."},
   {when:"(^|/)Whisparr(\\s|$)",say:"Whisparr was checking your video folders, looking for new releases, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Sportarr/Sportarr/issues/296
 {app:"Sportarr",ctr:"(^|[^a-z0-9])(sportarr)([-_. ]?(app|docker|[0-9]))*$",prog:"(^|\\s|/)Sportarr\\.dll(\\s|$)",
  is:[
   {file:"(^|/)\\.sportarr-write-test-",say:"Sportarr was testing whether it may write to your sports folder. Older versions do this again and again; a newer version no longer does."},
   {when:"Sportarr\\.dll",say:"Sportarr was checking the files of your sports library, bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://community.getchannels.com/t/comskip-error-in-docker-image/2953
 {app:"Channels DVR",ctr:"(^|[^a-z0-9])(channels[-_. ]?dvr)([-_. ]?(server|docker|tve|nvidia|[0-9]))*$",prog:"(^|/)channels-dvr(\\s|$)",
  is:[
   {file:"/Metadata/.*frames\\.parquet(\\.meta\\.json)?$",say:"Channels DVR was checking its data on commercials in your recordings, which it does by itself at night."},
   {when:"(^|/)comskip(\\s|$)",say:"In the background, Channels DVR was looking for commercials in a recording."},
   {when:"channels-dvr",say:"Channels DVR was recording, playing or looking after your recordings.",unclear:1},
  ]},
 // https://github.com/Unpackerr/unpackerr/blob/main/pkg/folders/watch.go
 {app:"Unpackerr",ctr:"(^|[^a-z0-9])(unpackerr)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)unpackerr(\\s|$)",
  is:[
   {when:"(^|/)unpackerr(\\s|$)",say:"Unpackerr was unpacking a finished download, or looking for new ones in the folders it watches.",unclear:1},
  ]},
 // https://github.com/cross-seed/cross-seed
 {app:"cross-seed",ctr:"(^|[^a-z0-9])(cross[-_. ]?seed)([-_. ]?(docker|v?[0-9]))*$",prog:"(^|/)cross-seed(\\s|$)",
  is:[
   {when:"(^|/)cross-seed(\\s|$)",say:"cross-seed was looking through your download or media folders for files that it can share on other sites as well.",unclear:1},
  ]},
 // https://github.com/ErsatzTV/legacy/blob/main/ErsatzTV.Scanner/Worker.cs
 {app:"ErsatzTV",ctr:"(^|[^a-z0-9])(ersatztv)([-_. ]?(legacy|docker|nvidia|vaapi|[0-9]))*$",prog:"(^|/)ErsatzTV(\\.Scanner)?(\\s|$)",
  is:[
   {when:"ErsatzTV\\.Scanner(\\.dll)? scan-",say:"ErsatzTV was looking through your library folders for new or changed files.",todo:"Settings > Scanner: set \"Library Refresh Interval\" to more hours, or to 0 for never. New files then show up later, or only when you start a scan yourself."},
   {when:"(^|/)ffprobe(\\s|$)",say:"ErsatzTV was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)(ErsatzTV|ffmpeg)",say:"ErsatzTV was playing one of its channels, or saving its own data.",unclear:1},
  ]},
 // https://github.com/StuffAnThings/qbit_manage
 {app:"qBit Manage",ctr:"(^|[^a-z0-9])(qbit[-_. ]?manage)([-_. ]?(docker|[0-9]))*$",prog:"(^|[\\s/])qbit_manage\\.py(\\s|$)",
  is:[
   {when:"qbit_manage",say:"qBit Manage was looking through your download folders, for example for files that no longer belong to a torrent."},
  ]},
 // https://github.com/stevezau/media_preview_generator
 {app:"Media Preview Generator",ctr:"(^|[^a-z0-9])(media[-_. ]?preview[-_. ]?generator|plex[-_. ]?generate[-_. ]?vid[-_. ]?previews)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)(ffmpeg|mediainfo|ffprobe)(\\s|$)",say:"In the background, Media Preview Generator was examining a video, normally to make the preview pictures you see when you jump through it."},
   {when:"media_preview_generator|gunicorn",say:"Media Preview Generator was looking for videos without preview pictures, or saving its own data.",unclear:1},
  ]},
 // https://github.com/stephondoestech/unraid-config-guardian
 {app:"Unraid Config Guardian",ctr:"(^|[^a-z0-9])(unraid[-_. ]?config[-_. ]?guardian)([-_. ]?(docker|[0-9]))*$",prog:"src/unraid_config_guardian\\.py(\\s|$)",
  is:[
   {when:"health_check\\.py",say:"Unraid Config Guardian was testing whether it may write to its output folder. It does this again and again, all day.",todo:"In the container settings, set the folder that belongs to /output to one on an SSD pool."},
   {when:"unraid_config_guardian\\.py",say:"Unraid Config Guardian was saving a description of your server and its containers.",todo:"In the container settings, set the folder that belongs to /output to one on an SSD pool."},
   {when:"web_gui\\.py",say:"Unraid Config Guardian was saving a description of your server, or someone had its page open.",unclear:1},
  ]},
 // https://github.com/linuxserver/docker-tautulli
 {app:"Tautulli",ctr:"(^|[^a-z0-9])(tautulli)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])Tautulli\\.py(\\s|$)",
  is:[
   {when:"(^|[\\s/])Tautulli\\.py(\\s|$)",say:"Tautulli keeps statistics about Plex and normally needs no media folders, so this was most likely its own database, log or backup.",todo:"Keep its appdata folder on an SSD pool."},
  ]},
];
// Jobs of plugins, of Unraid and of other computers that a command, what started it, or a file tells apart. The first one counts.
//   who = type and name of the cause, as in Top causes; none = any that is not one of the apps above. Without "when" and "file" it always counts.
window.SpinupJobs=[
 // https://github.com/unraid/recycle.bin
 {who:"^plugin:recycle\\.bin$",when:"/recycle\\.bin/scripts/get_trashsizes|(^|/)du -sc /mnt/RecycleBin/",say:"Recycle Bin was adding up the size of the deleted files, which it does again and again in the background.",todo:"Settings > Recycle Bin: set \"Update Recycle Bin Size in Background\" to \"No\". Opening the Recycle Bin page can then wake the disks instead."},
 {who:"^plugin:recycle\\.bin$",when:"rc\\.recycle\\.bin (cron|purge|empty|share)",say:"Recycle Bin was removing deleted files that are older than the set number of days, or somebody emptied it."},
 // https://github.com/unraid/fix.common.problems
 {who:"^plugin:fix\\.common\\.problems$",when:"/scripts/extendedTest\\.php",say:"Fix Common Problems was running its Extended Test, which looks at every file and folder in your shares. Somebody starts this by hand."},
 {who:"^plugin:fix\\.common\\.problems$",file:"(^|/)\\d{6,}\\.tmp$",say:"Fix Common Problems wrote a small file to each disk, to test whether it can be written to, and deleted it again.",todo:"Settings > Fix Common Problems: set \"Avoid spinning up disks for tests\" to \"Skip tests on spun down disks\"."},
 // https://github.com/unraid/dynamix/tree/master/source/file-integrity
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/(integrity-check\\.sh|scripts/bunker -Vqj)",say:"File Integrity was doing its scheduled check: it reads all protected files of a disk and compares them with their checksums.",todo:"Settings > File Integrity > File Integrity Settings: change \"Disk verification schedule\". Damaged files are found later when it runs less often."},
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/scripts/(watcher|bunker -(aq1|Aq1|Vq1))",say:"File Integrity was reading a new or changed file completely to calculate its checksum. It does this for each file that is written, also by the mover.",todo:"Settings > File Integrity > File Integrity Settings: set \"Automatically protect new and modified files\" to \"Disabled\". New files then have no checksum until you start \"Build\" yourself."},
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/scripts/bunker -[aeCiR]qx",say:"File Integrity was doing a job that somebody started on its page, for example Build or Export."},
 // https://github.com/unraid/dynamix/blob/master/source/cache-dirs/scripts/cache_dirs
 {who:"^plugin:dynamix\\.cache\\.dirs$",say:"Folder Caching reads the lists of files in your folders again and again, to keep them in memory. When a list is no longer there, it has to be read from the disk.",todo:"Settings > Folder Caching: set \"Folder caching function\" to \"Disabled\". Opening a folder can then wake a disk more often."},
 // https://github.com/masterwishx/ca.mover.tuning
 {who:"^plugin:ca\\.mover\\.tuning$",when:"/ca\\.mover\\.tuning/age_mover",say:"Mover Tuning was looking for files to move, or moving them. For shares that move from the array to a pool, it goes through their folders on every array disk, even when there is nothing to move."},
 // https://github.com/Commifreak/unraid-appdata.backup
 {who:"^plugin:appdata\\.backup",when:"(^|/)tar .*--diff",say:"Appdata Backup was reading a finished archive again, to check that it matches the original files.",todo:"Settings > Backup/Restore Appdata: set \"Verify Backup?\" to \"No\". The backup is then shorter, but a damaged archive goes unnoticed."},
 {who:"^plugin:appdata\\.backup",when:"(^|/)tar .*-c(\\s|$)",say:"Appdata Backup was packing the data of a container into an archive."},
 // https://github.com/unraid/dynamix/blob/master/source/system-autofan/scripts/autofan
 {who:"^plugin:dynamix\\.system\\.autofan$",say:"Fan Auto Control asks the disks for their temperature to set the speed of a fan. It does not read your files, and current versions leave sleeping disks alone.",ask:1},
 // https://github.com/olehj/disklocation
 {who:"^plugin:disklocation",when:"(^|/)hdparm (--direct )?-t ",say:"Disk Location was measuring how fast the disks can be read."},
 {who:"^plugin:disklocation",when:"(^|/)smartctl\\s+(-x --json|-l farm)",say:"Disk Location was asking every disk for its details, also the sleeping ones. This usually happens after a click on one of its buttons.",ask:1},
 {who:"^plugin:disklocation",say:"Disk Location asks whether each disk is awake, and asks for its health only if it is. It does not read your files.",ask:1},
 // https://github.com/unraid/unassigned.devices
 {when:"(^|\\s)/tmp/unassigned\\.devices/scripts/",say:"This is a script that Unassigned Devices runs when a disk is connected or removed. Somebody set it for that disk."},
 {who:"^plugin:unassigned\\.devices\\.preclear$",say:"The Preclear plugin was testing a disk or writing zeros to all of it. Somebody starts this by hand, and it can take days."},
 // https://github.com/dlandon/file.activity
 {who:"^plugin:file\\.activity$",when:"inotifywait",say:"File Activity was going through all folders, which it does once when it starts watching them."},
 // https://github.com/IkerSaint/ZFS-Master-Unraid
 {who:"^plugin:zfs\\.master$",say:"ZFS Master reads the list of your ZFS datasets and snapshots for the Main tab. Part of that list is on the disks, so they have to spin.",todo:"Settings > ZFS Master: set \"Refresh Interval\" to \"No refresh\". The list on the Main tab is then only updated when you press its refresh button.",ask:1},
 // https://github.com/unraid/api; the disk list comes from https://github.com/sebhildebrandt/systeminformation (lib/filesystem.js)
 {who:"^plugin:unraid-api$",when:"(^|/)smartctl (-a -j|-H) ",say:"Another app or device, for example the Unraid integration of Home Assistant or a dashboard, asked Unraid for its list of disks. Unraid then checks the health of every disk, and that wakes sleeping ones.",ask:1},
 {who:"^plugin:unraid-api$",say:"The part of Unraid that answers apps and dashboards, such as the Unraid integration of Home Assistant.",ask:1},
 // https://github.com/kubedzero/unraid-snmp
 {who:"^plugin:snmp$",when:"(^|/)smartctl\\s+-A /dev/",say:"Another computer or a monitoring program asked this server for the temperature of its disks. The plugin then asked each disk, which can wake it.",todo:"Settings > SNMP: set \"Enable Unsafe Temperature Checking\" to \"No\". Disks that always say they are asleep then show no temperature.",ask:1},
 // https://github.com/ich777/unraid-prometheus_smartctl_exporter
 {who:"^plugin:prometheus_smartctl_exporter$",say:"It asks your disks about their health again and again, for a dashboard such as Grafana. It does not read your files, and it leaves sleeping disks alone.",ask:1},
 // https://github.com/unraid/webgui/blob/master/emhttp/plugins/dynamix/scripts/monitor
 {who:"^plugin:dynamix$",when:"(^|/)btrfs filesystem show [0-9a-f]{8}-",say:"Unraid was checking whether a btrfs pool is complete. If it cannot find the pool, it looks for it on all disks.",ask:1},
 {who:"^plugin:dynamix$",when:"(^|/)btrfs scrub start|/btrfs_scrub(\\s|$)",say:"Unraid was checking all files of a btrfs disk or pool for damage. It does this at the time that is set for it, or when somebody starts it."},
 {who:"^plugin:dynamix$",when:"(^|/)zpool scrub |/zfs_scrub(\\s|$)",say:"Unraid was checking all files of a ZFS disk or pool for damage. It does this at the time that is set for it, or when somebody starts it."},
 {who:"^plugin:dynamix$",when:"(^|/)btrfs balance start|/btrfs_balance(\\s|$)",say:"Unraid was rearranging the data of a btrfs disk or pool. It does this at the time that is set for it, or when somebody starts it."},
 // https://forums.unraid.net/topic/77621-every-minute-disk-activity-on-array-prevents-sleep-state/
 {who:"^(system:|unknown:|program:)",file:"/system/(docker/docker(-xfs)?\\.img|libvirt/libvirt\\.img)$",say:"Unraid was using the file in which it keeps your containers, or the settings of your virtual machines. It is on this disk, so the disk is used again and again.",todo:"Move the share system to an SSD pool, if there is room. Make a backup first: parity does not protect files on a pool. On the Shares tab, choose the pool as primary storage, the array as secondary storage and a mover action from the array to the pool. Turn off Docker and the VM manager in Settings, start the mover on the Main tab, and turn them on again when it has finished."},
 // https://github.com/hernandito/unCommander
 {who:"^plugin:uncommander$",when:"/uncommander/scripts/(purge-trash|daily)",say:"unCommander was looking for old files in its trash folders. It looks at all shares and disks, also when its trash is turned off."},
 // https://github.com/unraid/webgui/blob/master/emhttp/plugins/dynamix/SyslogSettings.page
 {who:"^program:.*rsyslogd",file:"(^|/)syslog-[^/]+\\.log(\\.\\d+)?$",say:"Unraid was saving log messages, its own or those of other devices, to a file in one of your shares. That happens again with each new message.",todo:"Settings > Syslog Server: set \"Local syslog folder\" to a share that is only on an SSD pool, or \"Local syslog server\" to Disabled. Unraid then no longer collects these logs."},
 // https://forums.unraid.net/topic/145886-opening-dashboard-vms-pages-causing-array-disks-to-spin-up-if-you-have-stopped-vms/
 {who:"^(web:|program:.*(libvirtd|qemu-img)|plugin:dynamix\\.vm\\.manager$)",file:"\\.iso$",say:"Unraid was looking up an installation file (ISO) that belongs to a virtual machine. It does this when somebody opens the Dashboard or the VMs page, even if the virtual machine is off.",todo:"Edit the virtual machine and remove the ISO. It is normally only needed to install the system."},
 {who:"^(web:|program:.*(libvirtd|qemu-img)|plugin:dynamix\\.vm\\.manager$)",file:"(^|/)vdisk\\d+\\.(img|qcow2)$",say:"Unraid was looking up a file that belongs to a virtual machine. It does this when somebody opens the Dashboard or the VMs page, even if the virtual machine is off."},
 // what other computers do on a share
 {who:"^program:smbd$",file:"(^|/)FileHistory/|/Configuration/(Config|Catalog)[12]\\.(xml|edb)$",say:"A Windows computer was saving its backup (File History) to this share. It also looks at the older files of the backup, even when new ones go to an SSD pool."},
 {who:"^program:smbd$",file:"\\.(sparsebundle|backupbundle)(/|$)",say:"A Mac was using its Time Machine backup on this share. It can also do this between two backups."},
 {who:"^program:smbd$",file:"(^|/)(desktop\\.ini|thumbs\\.db)$",say:"A Windows computer was showing a folder of this share. Windows looks for its own small helper files in each folder it shows."},
 // programs that say more by their arguments; https://restic.readthedocs.io, https://borgbackup.readthedocs.io, https://rclone.org/commands/rclone_mount/
 {when:"(^|/)smartctl --info --health --attributes --tolerance=verypermissive -n ",say:"Telegraf was asking your disks about their health and temperature, for a dashboard such as Grafana. It does not read your files.",todo:"In telegraf.conf, put a # before each line of the [[inputs.smart]] section, then restart it. Your dashboard then shows no disk health any more.",ask:1},
 {when:"(^|/)restic(_\\S*)? (.* )?check(\\s|$)",say:"restic was checking your backups for damage."},
 {when:"(^|/)restic(_\\S*)? (.* )?(prune|forget)(\\s|$)",say:"restic was removing old backups to free space."},
 {when:"(^|/)restic(_\\S*)? (.* )?backup(\\s|$)",say:"restic was making a backup."},
 {when:"(^|/)borg (.* )?check(\\s|$)",say:"Borg was checking your backups for damage. For that it reads them."},
 {when:"(^|/)borg (.* )?(prune|compact)(\\s|$)",say:"Borg was removing old backups to free space."},
 {when:"(^|/)borg (.* )?create(\\s|$)",say:"Borg was making a backup."},
 {when:"(^|/)rclone(orig)? (?=.*--cache-dir[= ]/mnt/(user0?|disk\\d+)/)(.* )?mount(\\s|$)",say:"rclone shows your cloud storage as a folder, and keeps copies of the files in its cache folder, which is in one of your shares.",todo:"Set the cache folder of rclone (--cache-dir; in the rclone_mount script: RcloneCacheShare) to a folder on an SSD pool, if it is not on one already, then mount again."},
 {when:"(^|/)rclone(orig)? (.* )?mount(\\s|$)",say:"rclone was showing your cloud storage as a folder."},
];
