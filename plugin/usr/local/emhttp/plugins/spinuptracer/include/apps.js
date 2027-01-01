/* Common apps: how to know them, what their commands mean, and which of their settings lets the disks sleep.
 * Checked on 2027-01-01 against the source or the documentation of each app (links below). Used by words.js.
 *   app, ctr = name of the container or image, prog = program of the app itself, without its arguments
 *   is = what it was doing, when a command matches "when"; the first one counts. todo = the setting that changes just this; most have none
 *   file = instead of "when": it used a file of this name, which says more than any command; ask = it asks the disk itself, so no reading is ever seen
 *   only = with "file": not when a file was used that does not match this
 *   own = it starts ffmpeg itself, so one that it did not start is the work of somebody else in its container
 *   prog "(?!)" = none of its own, known only by the name of the container
 *   read, wrote = with unclear: what to say instead when the record shows that it only read, or wrote
 *   play = somebody was using it; unclear = the record cannot tell, and "say" says so, a todo then counts only with "read"; reads = todo is about reading, not writing
 *   change = for a task of "tasks": the setting that makes it leave the disks alone; said when it was at work and the app only read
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
   {when:"Plex Media Scanner.* --server-action \\S*intro",say:"In the background, Plex was examining a video to find its intro.",todo:"Settings > Server > Library: set \"Generate intro video markers\" to \"never\" or \"as a scheduled task\". With \"never\", new videos have no button to skip the intro."},
   {when:"Plex Media Scanner.* --server-action \\S*credits",say:"In the background, Plex was examining a video to find its credits.",todo:"Settings > Server > Library: set \"Generate credits video markers\" to \"never\" or \"as a scheduled task\". With \"never\", new videos have no button to skip the credits."},
   {when:"Plex Media Scanner.* --server-action \\S*addetect",say:"In the background, Plex was examining a recording to find its ads.",todo:"Settings > Server > Library: set \"Generate ad video markers\" to \"never\" or \"as a scheduled task\". With \"never\", new recordings have no button to skip the ads."},
   {when:"Plex Media Scanner.* --server-action \\S*voiceActivity",say:"In the background, Plex was examining a video for speech, to match the subtitles to it.",todo:"Settings > Server > Library: set \"Generate voice activity data\" to \"never\". New videos then have no automatic matching of subtitles."},
   {when:"Plex Media Scanner.* --analyze-deeply(\\s|$)",say:"Plex was reading a whole file to measure how much bandwidth it needs, normally as part of its scheduled maintenance.",todo:"Settings > Server > Scheduled Tasks: turn off \"Perform extensive media analysis during maintenance\". Plex then judges less exactly how much bandwidth a video needs."},
   {when:"Plex Media Scanner -C -f |PlexCreditsDetection",say:"In the background, Plex was examining a video to find its credits.",todo:"Settings > Server > Library: set \"Generate credits video markers\" to \"never\" or \"as a scheduled task\". With \"never\", new videos have no button to skip the credits."},
   {when:"Plex Transcoder -y -threads 0 -skip_frame noref -ss ",say:"In the background, Plex was taking pictures from the end of a video to find its credits."},
   {when:"Plex Media Scanner.* (--server-action index|--index|-b)(\\s|$)|Plex Transcoder.*( -skip_frame:v nokey |/Contents/Indexes/)",say:"In the background, Plex was making the preview pictures you see when you jump through a video.",todo:"Settings > Server > Library: set \"Generate video preview thumbnails\" to \"never\". New videos then have no such pictures."},
   {when:"Plex Media Scanner.* (--chapter-thumbs-only|--server-action chapterThumbs)(\\s|$)",say:"In the background, Plex was making the pictures of the chapters.",todo:"Settings > Server > Library: set \"Generate chapter thumbnails\" to \"never\". New videos then have no pictures of their chapters."},
   {when:"Plex Media Scanner.* (--analyze-loudness|--server-action (chapterThumbs,)?analyzeLoudness)(\\s|$)|Plex Transcoder.* -af loudnorm=",say:"In the background, Plex was measuring how loud a file is.",todo:"Settings > Server > Library: set \"Analyze audio tracks for loudness\" to \"never\" or \"as a scheduled task\". With \"never\", new songs are not played at an even volume."},
   {when:"Plex Transcoder -i .* -ac 1 -ar 16000 -acodec pcm_s16le(\\s|$)",say:"In the background, Plex was analysing your music to find similar songs.",todo:"Settings > Server > Library: set \"Analyze audio tracks for sonic features\" to \"never\" or \"as a scheduled task\". With \"never\", new songs are left out of mixes of similar music."},
   {when:"Plex Media Fingerprinter .*\\.(flac|mp3|m4[ab]|aac|alac|ogg|opus|wma|wav|aiff?|ape|dsf)$",say:"Plex was listening to a song to recognise it, normally because it is new."},
   {when:"Plex Transcoder.*/Transcode/Detection/|Plex Media Fingerprinter",say:"In the background, Plex was listening to the sound of a video to find its intro or speech, or to a song to recognise it."},
   {when:"Plex Media Scanner.* (--generate|-g)(\\s|$)",say:"In the background, Plex was making pictures for your library."},
   {when:"Plex Media Scanner.* (--analyze|-a)(\\s|$)",say:"Plex was examining a media file (length, codec, pictures). This is background work, not someone watching."},
   {when:"Plex Media Scanner.* (--scan|-s)(\\s|$)",say:"Plex was looking through your library folders for new or changed files."},
   {when:"Plex Media Scanner.* (--refresh|-r)(\\s|$)",say:"Plex was updating the details of films, episodes or music in your library."},
   {when:"Plex Media Scan",say:"Plex was scanning or analysing your library in the background."},
   {when:"Plex Transcoder.* (-segment_list|-manifest_name|-f ssegment|-f dash)(\\s|$)",say:"Plex was converting or repackaging a video or song while someone was playing it.",play:1},
   {when:"Plex Transcoder",say:"Plex was converting a file for someone watching, or to look for intros or speech in the background.",unclear:1},
   {when:"Plex Media Serv|^PMS ",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Plex itself had a video open. That is most likely someone watching without conversion (Direct Play).",play:1},
   {when:"Plex Media Serv|^PMS ",say:"Plex was reading, often for someone watching without conversion (Direct Play) or only browsing, or it was saving or deleting files.",read:"Plex was reading, often for someone watching without conversion (Direct Play) or only browsing.",wrote:"Plex was saving files.",unclear:1},
  ]},
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.MediaEncoding/Encoder/MediaEncoder.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.Controller/MediaEncoding/EncodingHelper.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/Emby.Server.Implementations/ConfigurationOptions.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.MediaEncoding/Subtitles/SubtitleEncoder.cs
 {app:"Jellyfin",own:1,ctr:"(^|[^a-z0-9])(jellyfin)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)jellyfin(\\s|$)",
  tasks:{"RefreshLibrary":"Scan Media Library","RefreshChapterImages":"Extract Chapter Images","RefreshTrickplayImages":"Generate Trickplay Images","TaskExtractMediaSegments":"Media Segment Scan","KeyframeExtraction":"Keyframe Extractor","AudioNormalization":"Audio Normalization","DownloadLyrics":"Download missing lyrics","DownloadSubtitles":"Download missing subtitles"},
  is:[
   {when:"^(\\S*/)?jellyfin(\\s|$)",file:"\\.(jpe?g|png|webp)$",say:"Someone was looking through the library in Jellyfin, or it was scanning. It read a picture, for example a cover that is stored next to your videos.",wrote:"Jellyfin was saving a picture, for example a cover."},
   {when:"^(\\S*/)?jellyfin(\\s|$)",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Jellyfin itself had a video open. That is most likely someone watching without conversion (Direct Play).",play:1},
   {when:"^(\\S*/)?jellyfin(\\s|$)",say:"Jellyfin was reading for someone watching without conversion or only browsing, scanning the library, or saving or deleting files.",read:"Jellyfin was reading files: somebody was watching or browsing, or it was scanning the library.",wrote:"Jellyfin was saving files, for example pictures or details next to your videos.",unclear:1},
   {when:"(^|/)ffmpeg -loglevel error ",say:"In the background, Jellyfin was making the small preview pictures you see when you move along the time bar (trickplay).",todo:"Dashboard > Libraries > Manage library: turn off \"Enable trickplay image extraction\". You lose the preview pictures: Jellyfin makes no new ones, and the task \"Generate Trickplay Images\" also deletes the existing ones, unless they are saved next to the videos."},
   {when:"(^|/)ffmpeg (-f \\S+ )?(-skip_frame nokey )?-ss \\S+ -i |-threads \\d+ -v quiet -vframes 1",say:"In the background, Jellyfin was taking a picture out of a video or song, for a chapter or as its cover."},
   {when:"(^|/)ffmpeg -hide_banner (-threads \\d+ )?-loglevel ",say:"In the background, the Intro Skipper add-on of Jellyfin was examining a video to find its intro and credits.",todo:"Dashboard > Scheduled Tasks > \"Detect and Analyze Media Segments\": change its time. The add-on may also examine new videos when they are added; this does not change that."},
   {when:"-af ebur128|(^|/)ffmpeg -hide_banner (-f concat -safe 0 )?-i ",say:"In the background, Jellyfin was measuring how loud your music is.",todo:"Dashboard > Libraries > Manage library: turn off \"Enable LUFS scan\" for the music library; the task \"Audio Normalization\" then skips it. New songs may then play at different volumes."},
   {when:"(^|/)ffmpeg (-nostdin -y -i |-dump_attachment)",say:"Jellyfin was pulling subtitles or fonts out of a video. This often happens when someone starts it, but an add-on can do it too.",unclear:1},
   {when:"ffprobe -fflags \\+genpts -v error -skip_frame nokey",say:"Jellyfin was indexing a video so that it can be cut into pieces for playing. Either someone started it or the task \"Keyframe Extractor\" ran.",unclear:1},
   {when:"(^|/)ffmpeg -analyzeduration \\S+ -probesize ",say:"Jellyfin was converting or repackaging a video or song for someone who was playing it.",play:1},
   {when:"ffprobe (-analyzeduration |.*-print_format json)",say:"Jellyfin was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ffmpeg -async 1 ",say:"Jellyfin was recording a TV programme."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Jellyfin was working on a video, perhaps for someone watching.",unclear:1,any:1},
  ]},
 // https://emby.media/support/articles/Scheduled-Tasks.html
 // https://emby.media/support/articles/Intro-Skip.html
 // https://emby.media/community/topic/111254-thumbnail-extraction-bif-generated-for-movies-fails-for-tv-shows/
 // https://emby.media/community/topic/129502-4k-hevc-files-not-playing-since-upgrade-to-48/
 {app:"Emby",own:1,ctr:"(^|[^a-z0-9])(emby)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)EmbyServer(\\s|$|\\.dll)|/opt/emby-server/",
  is:[
   {when:"^(\\S*/)?(dotnet \\S*/)?EmbyServer",file:"\\.(jpe?g|png|webp)$",say:"Someone was looking through the library in Emby, or it was scanning. It read a picture, for example a cover that is stored next to your videos.",reads:1,wrote:"Emby was saving a picture, for example a cover.",todo:"Settings > Library, the \"...\" menu of the library: turn on \"Keep a cached copy of images in the server's metadata folder\". This takes more space there, and scans take longer."},
   {when:"^(\\S*/)?(dotnet \\S*/)?EmbyServer(\\.dll)?(\\s|$)",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Emby itself had a video open. That is most likely someone watching without conversion (Direct Play).",play:1},
   {when:"^(\\S*/)?(dotnet \\S*/)?EmbyServer(\\.dll)?(\\s|$)",say:"Emby was reading for someone watching without conversion or only browsing, scanning the library, or saving or deleting files.",read:"Emby was reading files: somebody was watching or browsing, or it was scanning the library.",wrote:"Emby was saving files, for example pictures or details next to your videos.",unclear:1},
   {when:"-t 00:10:00\\.000 -ac 1 |-f chromaprint",say:"In the background, Emby was examining an episode to find its intro.",todo:"Scheduled Tasks > \"Detect Episode Intros\": choose a time when the disks are awake anyway."},
   {when:"-print_graphs_file |ffmpeg-(transcode|remux|directstream)-",say:"Emby was converting or repackaging a video, normally for someone who was playing it.",play:1},
   {when:" -skip_interval \\d",say:"In the background, Emby was making the preview pictures you see when you jump through a video."},
   {when:" -skip_list \\d",say:"In the background, Emby was taking still pictures out of a video, for chapters or as its cover."},
   {when:"(^|/)ffprobe(\\s|$)",say:"Emby was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ff(mpeg|detect)(\\s|$)",say:"Emby was working on a video, perhaps for someone watching.",unclear:1,any:1},
  ]},
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Sonarr",ctr:"(^|[^a-z0-9])(sonarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Sonarr(\\s|$)",
  tasks:{"RefreshSeries":"Refresh Series","RescanSeries":"Rescan Series","CleanUpRecycleBin":"Clean Up Recycle Bin"},
  // src/NzbDrone.Core/Tv/RefreshSeriesService.cs
  change:{"RefreshSeries":"Settings > Media Management, click Show Advanced, then set \"Rescan Series Folder after Refresh\" to \"After Manual Refresh\". It then only notices what other programs add, change or delete when you refresh by hand."},
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Sonarr was opening a video file to read its resolution, length and codec, usually because the file is new or changed.",todo:"Settings > Media Management, click Show Advanced, then under File Management turn off \"Analyse video files\". Sonarr then no longer examines files that are already in your series folders. A new download is still examined when it is brought in."},
   {file:"(^|/)sonarr_write_test\\.txt$",say:"Sonarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Sonarr(\\s|$)",file:"(^|/)\\.plexmatch$",say:"Sonarr was writing a small file that tells Plex which series this is. Plex may then scan that folder.",read:"Sonarr was checking the small file that tells Plex which series this is.",writes:1,todo:"Settings > Metadata > Plex: turn off \"Series Plex Match File\". Plex then has to recognise new series by the names of their folders and files."},
   {when:"(^|/)Sonarr(\\s|$)",file:"\\.nfo$|(^|[-/])(poster|fanart|banner|thumb|clearlogo|landscape|season[^/]*)\\.(jpe?g|png)(\\.part)?$",say:"Sonarr was saving pictures or details next to your episodes, for a media player that reads them.",read:"Sonarr was checking the pictures and details that it saves next to your episodes.",todo:"Settings > Metadata: turn off what your media player does not use. Sonarr then no longer saves these files."},
   {when:"(^|/)Sonarr(\\s|$)",say:"Sonarr was checking your series folders, looking for new releases, bringing in a finished download, or saving its own data.",read:"Sonarr was checking your series folders, or reading a finished download.",wrote:"Sonarr was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Radarr",ctr:"(^|[^a-z0-9])(radarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Radarr(\\s|$)",
  tasks:{"RefreshMovie":"Refresh Movie","RescanMovie":"Rescan Movie","CleanUpRecycleBin":"Clean Up Recycle Bin"},
  // src/NzbDrone.Core/Movies/RefreshMovieService.cs
  change:{"RefreshMovie":"Settings > Media Management, click Show Advanced, then set \"Rescan Movie Folder after Refresh\" to \"After Manual Refresh\". It then only notices what other programs add, change or delete when you refresh by hand."},
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Radarr was opening a video file to read its resolution, length and codec, usually because the file is new or changed.",todo:"Settings > Media Management, click Show Advanced, then under File Management turn off \"Analyze video files\". Radarr then no longer examines files that are already in your movie folders. A new download is still examined when it is brought in."},
   {file:"(^|/)radarr_write_test\\.txt$",say:"Radarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Radarr(\\s|$)",file:"\\.nfo$|(^|[-/])(poster|fanart|banner|thumb|clearlogo|landscape|season[^/]*)\\.(jpe?g|png)(\\.part)?$",say:"Radarr was saving pictures or details next to your movies, for a media player that reads them.",read:"Radarr was checking the pictures and details that it saves next to your movies.",todo:"Settings > Metadata: turn off what your media player does not use. Radarr then no longer saves these files."},
   {when:"(^|/)Radarr(\\s|$)",say:"Radarr was checking your movie folders, looking for new releases, bringing in a finished download, or saving its own data.",read:"Radarr was checking your movie folders, or reading a finished download.",wrote:"Radarr was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Lidarr",ctr:"(^|[^a-z0-9])(lidarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Lidarr(\\s|$)",
  tasks:{"RefreshArtist":"Refresh Artist","RescanFolders":"Rescan Folders","CleanUpRecycleBin":"Clean Up Recycle Bin"},
  is:[
   {when:"(^|/)fpcalc(\\s|$)",say:"Lidarr was listening to a part of a music file to recognise the song.",todo:"Settings > Media Management, click Show Advanced, then set \"Allow Fingerprinting\" to \"Never\". Lidarr then recognises badly named songs less well."},
   {file:"(^|/)lidarr_write_test\\.txt$",say:"Lidarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Lidarr(\\s|$)",file:"\\.(flac|mp3|m4[ab]|aac|ogg|opus|wma|wav|aiff?|ape|dsf)$",say:"Lidarr was bringing in a music file, or reading or writing its details (artist, album, title)."},
   {when:"(^|/)Lidarr(\\s|$)",say:"Lidarr was checking your music folders, bringing in a finished download, or saving its own data.",read:"Lidarr was checking your music folders, or reading a finished download.",wrote:"Lidarr was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/frontend/src/pages/Settings/Scheduler/index.tsx
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/frontend/src/Router/index.tsx
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/bazarr/app/config.py
 {app:"Bazarr",ctr:"(^|[^a-z0-9])(bazarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"/bazarr(/bin)?/(bazarr/)?(bazarr|main)\\.py",
  tasks:{"DiskIndex.sonarr":"Update All Episode Subtitles from Disk","DiskIndex.radarr":"Update All Movie Subtitles from Disk"},
  // frontend/src/pages/Settings/Scheduler
  change:{"DiskIndex.sonarr":"Settings > Application > Scheduler: set \"Update All Episode Subtitles from Disk\" to \"Weekly\" or \"Manually\". Subtitles that you add or remove yourself are then noticed later, or only when you start this by hand.","DiskIndex.radarr":"Settings > Application > Scheduler: set \"Update All Movie Subtitles from Disk\" to \"Weekly\" or \"Manually\". Subtitles that you add or remove yourself are then noticed later, or only when you start this by hand."},
  is:[
   {when:"(^|/)(ffprobe|mediainfo)(\\s|$)",say:"Bazarr was looking inside a video for its subtitles and sound, normally because the file is new or changed."},
   {when:"subsync_worker\\.py|(^|/)ffmpeg .*-loglevel fatal -nostdin -i ",say:"Bazarr was reading a video to adjust the timing of its subtitles."},
   {when:"(^|/)ffmpeg (-y -v \\S+|-v \\S+ (-stats )?-y) -i ",say:"Bazarr was taking subtitles out of a video."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Bazarr was reading a video to copy out, time or create subtitles.",unclear:1},
   {file:"(^|/)\\.bazarr_write_test$",say:"Bazarr was testing whether it may write to your media folder. Older versions do this again and again by themselves, newer ones only when the folder does not seem to be writable.",todo:"Update Bazarr. If it is up to date, check that it may write to that folder."},
   {when:"bazarr/(bazarr|main)\\.py|/bazarr\\.py",file:"\\.(mkv|mp4|avi|m4v|ts|wmv|mov|webm)$",say:"Bazarr was reading a part of a video to search for its subtitles.",reads:1,wrote:"Bazarr was saving subtitles, or its own data.",todo:"Settings > Subtitles > Search: turn on \"Skip video file hash calculation\". Bazarr may then judge less well which subtitles fit."},
   {when:"bazarr/(bazarr|main)\\.py|/bazarr\\.py",file:"\\.(srt|ass|ssa|sub|vtt)$",say:"Bazarr was reading subtitle files next to your videos. This also happens when Sonarr or Radarr refresh their lists.",wrote:"Bazarr was saving subtitles next to your videos."},
   {when:"bazarr",say:"Bazarr was looking for subtitle files next to your videos, or saving its own data.",read:"Bazarr was looking for subtitle files next to your videos.",wrote:"Bazarr was saving subtitles, or its own data.",unclear:1},
  ]},
 // https://github.com/Prowlarr/Prowlarr/blob/v3.2.1.5871/README.md
 // https://github.com/Prowlarr/Prowlarr/blob/v3.2.1.5871/src/NzbDrone.Core/Jobs/TaskManager.cs
 {app:"Prowlarr",ctr:"(^|[^a-z0-9])(prowlarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Prowlarr(\\s|$)",
  is:[
   {when:"(^|/)Prowlarr(\\s|$)",say:"Prowlarr only manages search sites and has no media folders, so this was most likely its own database, log or backup.",todo:"Keep its appdata folder on an SSD pool instead of the array."},
  ]},
 // https://github.com/immich-app/immich/blob/v4.0.1/docs/docs/administration/system-integrity.md
 // https://github.com/immich-app/immich/blob/v4.0.1/docs/docs/features/libraries.md
 // https://github.com/immich-app/immich/blob/v4.0.1/docs/docs/install/config-file.md
 // https://github.com/immich-app/immich/blob/v4.0.1/server/src/utils/media.ts
 {app:"Immich",ctr:"(^|[^a-z0-9])(immich)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|api|microservices))*$",prog:"^immich(-api)?(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg (.* )?-nostdin -nostats -i ",say:"Immich was converting a video while someone was watching it.",play:1},
   {when:"(^|/)ffmpeg (-skip_frame nointra|-sws_flags accurate_rnd)",say:"Immich was making the preview picture of a video, normally because it is new."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Immich was converting a video so that most browsers can play it, normally because it is new."},
   {when:"(^|/)(ffprobe|exiftool)(\\s|$)",say:"Immich was reading or writing the details of a photo or video (date, place, size), normally because it is new."},
   {when:"(^|/)pg_dump(all)?(\\s|$)",say:"Immich was making a backup of its database, normally at the time set for it."},
   {when:"^immich-api(\\s|$)",say:"Most likely someone was looking at photos or videos, or a phone was uploading them, perhaps by itself.",read:"Most likely someone was looking at photos or videos in Immich.",wrote:"Most likely a phone or computer was uploading photos or videos, perhaps by itself.",unclear:1},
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
   {file:"(^|/)nextcloud\\.log(\\.\\d+)?$",only:"\\.(log|db)([-.]\\w+)?$|rootcerts",say:"Nextcloud was writing or reading its log file, which is in the folder with your files unless set otherwise. It did not need your files for this.",todo:"In Nextcloud's config.php, set 'logfile' to a file on an SSD pool, as a path inside the container that Nextcloud may write to, then restart the container."},
   {file:"(^|/)audit\\.log(\\.\\d+)?$",only:"\\.(log|db)([-.]\\w+)?$|rootcerts",say:"Nextcloud was writing or reading its audit log, which is in the folder with your files unless set otherwise.",todo:"In Nextcloud's config.php, set 'logfile_audit' to a file on an SSD pool, as a path inside the container that Nextcloud may write to, then restart the container."},
   {file:"(^|/)files_external/rootcerts\\.crt$",only:"\\.(log|db)([-.]\\w+)?$|rootcerts",say:"Nextcloud was reading its list of trusted certificates, which it keeps in the folder with your files. It did not need your files for this."},
   {when:"/memories/bin-ext/go-vod",say:"The Memories app of Nextcloud was converting a video for playing."},
   {when:"/memories/bin-ext/(?!exiftool)",say:"The Memories app of Nextcloud was working with a photo or video."},
   {when:"/memories/bin-ext/|exiftool\\S* -stay_open|occ memories:index",say:"The Memories app of Nextcloud was reading the details of your photos, normally in the background.",todo:"Administration settings > Memories: choose \"Disable background indexing\". New photos then do not appear in Memories until you run its index command yourself."},
   {when:"/recognize/src/classifier_\\w+\\.js",say:"In the background, the Recognize app of Nextcloud was looking at photos, videos or music to add tags or find faces."},
   {when:"(^|/)ffmpeg .*-f mjpeg -vframes 1",say:"Nextcloud was making the preview picture of a video, for someone who opened the folder or in the background.",unclear:1},
   {when:"occ preview:(pre-)?generate",say:"Nextcloud was making preview pictures of your files, started by a schedule or by hand."},
   {when:"occ files:scan",say:"Nextcloud was looking through its folders for changed files, started by a schedule or by hand."},
   {when:"cron\\.php",say:"Nextcloud was doing its regular background work."},
   {when:"(^|[\\s/])occ(\\s|$)",say:"Nextcloud was running one of its maintenance commands, started by a schedule, by hand, or because the container was starting."},
   {when:"(^|/)(apache2|httpd|php-fpm|php)(\\s|$|:)",say:"Someone was using Nextcloud, a phone or computer was syncing with it, or it was doing work in the background.",unclear:1},
  ]},
 // https://github.com/qbittorrent/qBittorrent/blob/release-5.3.2/src/webui/www/private/views/preferences.html
 {app:"qBittorrent",ctr:"(^|[^a-z0-9])(qbittorrent|qbit)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|nox|official))*$",prog:"(^|/)qbittorrent(-nox\\S*)?(\\s|$)",
  is:[
   {file:"/BT_backup/.*\\.(fastresume|torrent)$",only:"/BT_backup/|\\.(conf|log|lock|dat)$",say:"qBittorrent was saving or loading its list of torrents and their progress. It did not need the downloaded files for this.",todo:"Keep its appdata folder on an SSD pool."},
   {when:"(^|/)qbittorrent(-nox\\S*)?(\\s|$)",say:"qBittorrent was sharing files with other people, downloading, or checking a download.",read:"qBittorrent was sharing files with other people, or checking a download.",wrote:"qBittorrent was downloading, or saving its own data.",unclear:1},
  ]},
 // https://github.com/transmission/transmission/blob/4.1.5/web/src/prefs-dialog.js
 // https://github.com/transmission/transmission/blob/4.1.5/web/src/overflow-menu.js
 {app:"Transmission",ctr:"(^|[^a-z0-9])(transmission)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|openvpn))*$",prog:"(^|/)transmission-daemon(\\s|$)|^transmission-da",
  is:[
   {when:"transmission-da",say:"Transmission was sharing files with other people, downloading, or checking a download.",read:"Transmission was sharing files with other people, or checking a download.",wrote:"Transmission was downloading, or saving its own data.",unclear:1},
  ]},
 // https://github.com/deluge-torrent/deluge/blob/deluge-2.2.0/deluge/ui/web/js/deluge-all/preferences/QueuePage.js
 {app:"Deluge",ctr:"(^|[^a-z0-9])(deluge)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)deluged(\\s|$)",
  is:[
   {when:"(^|/)deluged(\\s|$)",say:"Deluge was sharing files with other people, downloading, or checking a download.",read:"Deluge was sharing files with other people, or checking a download.",wrote:"Deluge was downloading, or saving its own data.",unclear:1},
  ]},
 // https://github.com/sabnzbd/sabnzbd/blob/5.2.1/sabnzbd/skintext.py
 // https://github.com/sabnzbd/sabnzbd/blob/5.2.1/sabnzbd/constants.py
 {app:"SABnzbd",ctr:"(^|[^a-z0-9])(sabnzbd|sab)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"SABnzbd(\\.py)?",
  is:[
   {when:"(^|/)(unrar|7zz?|par2)(\\s|$)",reads:1,say:"SABnzbd was checking, repairing or unpacking a download.",todo:"When nothing is in the queue: Config > Folders: put \"Temporary Download Folder\" on an SSD. The finished files are still written to their own folder."},
   {when:"SABnzbd",say:"SABnzbd was downloading, checking or repairing a download, or moving a finished one to its folder.",unclear:1},
  ]},
 // https://github.com/nzbgetcom/nzbget/blob/v26.3/nzbget.conf
 {app:"NZBGet",ctr:"(^|[^a-z0-9])(nzbget)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)nzbget(\\s|$)",
  is:[
   {when:"(^|/)(unrar|7zz?)(\\s|$)",reads:1,say:"NZBGet was unpacking a download.",todo:"Settings > Paths: put \"InterDir\" on an SSD, unless you use \"HardLinking\", which needs \"InterDir\" and \"DestDir\" on the same disk. The finished files are still written to their own folder."},
   {when:"(^|/)nzbget(\\s|$)",say:"NZBGet was downloading, repairing or moving a download, or looking for new jobs in its incoming folder.",unclear:1},
  ]},
 // https://docs.syncthing.net/users/syncing.html
 // https://github.com/syncthing/syncthing/blob/v2.2.0/gui/default/syncthing/folder/editFolderModalView.html
 {app:"Syncthing",ctr:"(^|[^a-z0-9])(syncthing)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)syncthing(\\s|$)",
  is:[
   {file:"(^|/)\\.stversions(/|$)",say:"Syncthing was saving, restoring or removing old versions of your files."},
   {when:"(^|/)syncthing(\\s|$)",say:"Syncthing was checking a folder for changes or copying files to or from another device.",unclear:1},
  ]},
 // https://docs.tdarr.io/docs/library-setup/source-options/
 {app:"Tdarr",ctr:"(^|[^a-z0-9])(tdarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|node))*$",prog:"Tdarr_(Server|Node)",
  is:[
   {when:"(^|/)(ffprobe|mediainfo|exiftool)(\\s|$)|/run-scanner-tool\\.js",say:"Tdarr was reading the details of a video to decide whether it needs work.",todo:"In the library's Source tab: raise \"Folder watch scan interval\". New files are then found later."},
   {when:"(^|/)(ffmpeg|tdarr-ffmpeg|HandBrakeCLI)(\\s|$)",say:"In the background, Tdarr was converting a video or testing it for damage."},
   // https://docs.tdarr.io/docs/library-setup/source-options
   {when:"Tdarr_(Server|Node)",say:"Tdarr was looking through your library folders or moving a converted file.",read:"Tdarr was looking through your library folders, or reading a file to copy it.",unclear:1,todo:"In the library's Source tab: turn on \"Folder watch\" and \"Folder watch: Use file system events\". When you have seen that Tdarr finds new files this way, turn off \"Hourly Scan (Find new)\". Tdarr then no longer looks through the whole library again and again, but it may miss files that come from another computer or are written directly to a disk."},
  ]},
 // https://github.com/Unmanic/unmanic-documentation/blob/master/docs/configuration/libraries/library_scanner.mdx
 // https://github.com/Unmanic/unmanic/blob/0.4.1/unmanic/config.py
 {app:"Unmanic",ctr:"(^|[^a-z0-9])(unmanic)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)unmanic(\\s|$)",
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Unmanic was reading the details of a video to decide whether it needs work.",todo:"If \"Enable periodic library scans\" is on in Settings > Library, raise \"Library scan schedule in minutes\" there. New files are then found later."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"In the background, Unmanic was converting a video."},
   {when:"(^|/)unmanic(\\s|$)",say:"Unmanic was looking through your library folders or moving a converted file.",unclear:1},
  ]},
 // https://docs.duplicati.com/getting-started/set-up-a-backup-in-the-ui
 // https://docs.duplicati.com/configuration-and-management/scheduling-and-running-backups-in-order
 {app:"Duplicati",ctr:"(^|[^a-z0-9])(duplicati)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)duplicati(-server|-cli)?(\\s|$)|^duplicati-serve",
  is:[
   {file:"\\.d(block|index|list)\\.(zip|7z)(\\.(aes|gpg))?$",say:"Duplicati was working on its backup files: saving, checking or restoring a backup, or removing old versions."},
   {when:"duplicati",say:"Duplicati was making, checking or restoring a backup, or saving its own data.",unclear:1},
  ]},
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/docs/docs/configuration/record.md
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/frigate/record/record.py
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/frigate/record/maintainer.py
 {app:"Frigate",ctr:"(^|[^a-z0-9])(frigate)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)frigate[.:]|python3? .*-m frigate",
  is:[
   {file:"(^|/)frigate\\.db(-wal|-shm|-journal)?$",say:"Frigate was using its database, the list of what it recorded.",todo:"If the file is on the array and not yet in the config folder: stop Frigate, move frigate.db and all files whose names begin with frigate.db- to its config folder on an SSD pool, and set database > path to /config/frigate.db in Frigate's config file. Without the move, Frigate starts with an empty list of recordings."},
   {when:"frigate\\.record|(^|/)ffmpeg -hide_banner -y -i ",say:"Frigate was saving camera recordings, or deleting old ones."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Frigate was receiving a camera picture or making a clip.",unclear:1},
   {when:"^nginx: worker",say:"Someone, or another app, was using the web page of Frigate, for example to watch recordings."},
   {when:"frigate",say:"Frigate was saving, deleting or showing camera recordings.",unclear:1},
  ]},
 // https://github.com/navidrome/website/blob/master/content/en/docs/usage/configuration/options.md
 // https://github.com/navidrome/navidrome/blob/v0.66.0/consts/consts.go
 {app:"Navidrome",ctr:"(^|[^a-z0-9])(navidrome)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)navidrome(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg (-ss \\S+ )?-i .* -map 0:a:0(\\s|$)|(^|/)ffmpeg -ss \\S+ -i ",say:"Navidrome was converting a song for someone who was listening or downloading.",play:1},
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
   {when:"(^|/)ffmpeg (-f mp4 )?(-safe 0 -f concat )?-i .* -y -f mp4 -map 0:a -acodec ",say:"Audiobookshelf was making one M4B file of a book, which somebody started on its page."},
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
   {file:"/(storage|backup)/albums/.*\\.yml$",say:"In the background, PhotoPrism was saving a copy of your album details.",read:"PhotoPrism was reading the saved copy of your album details.",writes:1,todo:"In the container settings, set PHOTOPRISM_BACKUP_ALBUMS to false. Album details are then no longer saved outside the database."},
   {file:"(^|/)config/hub\\.yml$",only:"/config/",say:"PhotoPrism was using its settings for the world map. It did not need your photos for this."},
   {when:"(^|/)(heif-dec|heif-convert|darktable-cli|rawtherapee-cli)(\\s|$)|(^|/)ffmpeg -hide_banner -loglevel error -y -strict -2 -hwaccel none -err_detect ignore_err ",say:"PhotoPrism was making a preview picture of a photo or video, normally because it is new."},
   {when:"(^|/)exiftool(\\s|$)",say:"PhotoPrism was reading the details of a photo or video (date, place, size), normally because it is new."},
   {when:"(^|/)photoprism (index|import)(\\s|$)",say:"PhotoPrism was looking through your photos, or importing new ones, started by a schedule or by hand."},
   {when:"(^|/)(photoprism|ffmpeg|exiftool|darktable-cli|rawtherapee-cli)(\\s|$)",say:"PhotoPrism was showing photos, taking in new ones, or doing its regular background work.",unclear:1},
  ]},
 // https://docs.paperless-ngx.com/configuration/
 // https://github.com/paperless-ngx/paperless-ngx/blob/v3.6.3/src/documents/sanity_checker.py
 {app:"Paperless-ngx",ctr:"(^|[^a-z0-9])(paperless(-ngx)?)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|webserver|ngx))*$",prog:"paperless\\.asgi",
  is:[
   {when:"document_consumer",say:"Paperless was watching its inbox folder for new documents."},
   {when:"\\[celery beat\\]|paperless beat(\\s|$)",say:"Paperless was using the timetable of its background jobs. It did not need your documents for this."},
   {when:"manage\\.py document_exporter(\\s|$)",say:"Paperless was exporting its database, normally with a copy of all your documents. A schedule or somebody started this."},
   {when:"manage\\.py (?!document_consumer)\\w",say:"Paperless was running one of its maintenance commands, started by a schedule, by hand, or because the container was starting."},
   {when:"--app paperless |\\[celeryd:",say:"Paperless was reading a new document, or doing its regular background work, such as fetching mail, learning how you sort documents, or checking them all.",unclear:1},
   {when:"paperless|granian",say:"Someone was looking at documents in Paperless, or it was saving its own data.",unclear:1},
  ]},
 // https://github.com/AnalogJ/scrutiny/blob/v0.11.0/README.md
 // https://github.com/AnalogJ/scrutiny/blob/v0.11.0/rootfs/etc/cron.d/scrutiny
 {app:"Scrutiny",ctr:"(^|[^a-z0-9])(scrutiny)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|omnibus|collector))*$",prog:"(^|/)scrutiny(-collector-metrics)?(\\s|$)|^scrutiny-collec",
  is:[
   {when:"(^|/)smartctl (--json )?--scan",say:"Scrutiny was looking for disks to monitor.",ask:1},
   {when:"(^|/)smartctl(\\s|$)|scrutiny-collec",say:"Scrutiny was asking your disks about their health, which it does at set times. It does not read your files.",ask:1,todo:"In the container settings, add two variables: COLLECTOR_COMMANDS_METRICS_SMART_ARGS with the value --xall --json -n standby, and COLLECTOR_COMMANDS_METRICS_INFO_ARGS with --info --json -n standby. Sleeping disks are then skipped and keep their last values. Or set COLLECTOR_CRON_SCHEDULE to a time when the disks are awake anyway: 0 18 * * * is every day at 18:00."},
   {when:"(^|/)(influxd|scrutiny)(\\s|$)",say:"Scrutiny was using its own data. It does not read your files.",todo:"Keep its appdata folder on an SSD pool."},
  ]},
 // https://www.home-assistant.io/integrations/recorder/
 {app:"Home Assistant",ctr:"(^|[^a-z0-9])(home[-_. ]?assistant(-core|-container)?|hass)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|\\s)-m homeassistant(\\s|$)|(^|/)hass(\\s|$)",
  is:[
   {file:"/backups?/[^/]+\\.tar$",say:"Home Assistant was making, reading or removing a backup of itself."},
   {file:"\\.mp4(\\.tmp)?$",say:"Home Assistant was saving a camera recording, or someone was watching a video from its media folder.",unclear:1},
   {file:"(^|/)home-assistant_v2\\.db(-wal|-shm|-journal)?$",say:"Home Assistant was saving its history, which it does all the time.",read:"Home Assistant was reading its history, for example to show a graph.",todo:"Keep the folder that belongs to /config on an SSD pool."},
   {when:"homeassistant|(^|/)hass(\\s|$)",say:"Home Assistant was most likely saving its history, but it can also be a backup or a camera recording.",unclear:1},
  ]},
 // https://github.com/netdata/netdata/blob/v2.13.2/src/database/README.md
 // https://github.com/netdata/netdata/blob/v2.13.2/src/go/plugin/go.d/collector/smartctl/metadata.yaml
 {app:"Netdata",ctr:"(^|[^a-z0-9])(netdata)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)netdata(\\s|$)|(^|/)go\\.d\\.plugin(\\s|$)",
  is:[
   // src/go/plugin/go.d/collector/smartctl
   {when:"(^|/)smartctl .*--nocheck[= ]standby(\\s|$)",ask:1,say:"Netdata was asking for the health of the disks that are awake. It leaves sleeping ones alone, so most likely something else woke this disk."},
   {when:"(^|/)smartctl .*--nocheck[= ]never(\\s|$)",ask:1,say:"Netdata was asking your disks about their health, also the sleeping ones.",todo:"In go.d/smartctl.conf, set no_check_power_mode to standby. Sleeping disks are then skipped."},
   {when:"(^|/)smartctl (--json )?--scan",say:"Netdata was looking for disks to monitor.",ask:1},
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
   {when:"cps\\.py",say:"Calibre-Web was reading or changing your book library, for someone who opened it or for its own work.",unclear:1},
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
   {when:"/medusa/|(^|[\\s/])start\\.py(\\s|$)",say:"Medusa was checking your series folders, bringing in a finished download, or saving its own data.",read:"Medusa was checking your series folders, or reading a finished download.",wrote:"Medusa was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 {app:"MeTube",ctr:"(^|[^a-z0-9])(metube)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)metube(\\s|$)",
  is:[
   {file:"/\\.metube(/|$)",only:"/\\.metube(/|$)",say:"MeTube was using its own lists (queue, history, subscriptions), which are in the download folder unless set otherwise.",todo:"Stop MeTube, move the folder .metube from your download folder to an SSD pool, add a path to it in the container settings, for example /state, and set STATE_DIR to that. Without the move, MeTube starts with an empty queue and no subscriptions."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"MeTube was saving a video or song from the internet, or joining its parts, because someone asked for it or MeTube follows the channel or playlist."},
   {when:"app/main\\.py",say:"MeTube was saving a video from the internet, or someone had opened its page or a saved video.",unclear:1},
  ]},
 {app:"HandBrake",ctr:"(^|[^a-z0-9])(handbrake)([-_. ]?(for[-_. ]nvidia|nvenc|docker|[0-9]))*$",prog:"(^|/)ghb(\\s|$)",
  is:[
   {when:"(^|/)HandBrakeCLI(\\s|$)",say:"HandBrake was checking or converting a video from its watch folder."},
   {when:"(^|/)find .*-printf %T@:%s:%p:%m",say:"HandBrake was looking for new videos in its watch folder.",todo:"Put the watch folder on an SSD pool. Or set AUTOMATED_CONVERSION_CHECK_INTERVAL in the container settings to more seconds: new videos are then converted later."},
   {when:"(^|/)ghb(\\s|$)",say:"Someone was using HandBrake, or it was converting a video that someone had added."},
  ]},
 {app:"Stash",ctr:"(^|[^a-z0-9])(stash)([-_. ]?(s6|app|docker|[0-9]))*$",prog:"(^|/)stash(\\s|$)",
  is:[
   {play:1,when:"(^|/)ffmpeg -hide_banner -v error ",say:"Stash was converting a video for someone who was playing it."},
   {when:"(^|/)ffmpeg -v error -y ",say:"In the background, Stash was making preview pictures, a fingerprint or a converted copy of a video."},
   {when:"(^|/)ffprobe -v quiet -print_format json",say:"Stash was reading the details of a video, normally because it is new or changed."},
   {when:"^(\\S*/)?stash(\\s|$)",file:"\\.(mkv|mp4|m4v|avi|m?ts|m2ts|mov|wmv|webm|mpe?g|iso)$",say:"Stash was reading a video, for someone who was watching it, or to recognise it during a scan.",play:1},
   {when:"(^|/)(stash|ffmpeg|ffprobe)(\\s|$)",say:"Stash was looking through your folders, making preview pictures, or playing a video.",unclear:1},
  ]},
 {app:"Readarr",ctr:"(^|[^a-z0-9])(readarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Readarr(\\s|$)",
  is:[
   {file:"(^|/)readarr_write_test\\.txt$",say:"Readarr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)Readarr(\\s|$)",say:"Readarr was checking your book folders, bringing in a finished download, or saving its own data.",read:"Readarr was checking your book folders, or reading a finished download.",wrote:"Readarr was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/influxdata/telegraf/blob/master/plugins/inputs/smart/smart.go
 // https://github.com/influxdata/telegraf/blob/master/plugins/inputs/smart/smart.go
 {app:"Telegraf",ctr:"(^|[^a-z0-9])(telegraf|grafana[-_. ]?unraid[-_. ]?stack)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)telegraf(\\s|$)",
  is:[
   {when:"(^|/)smartctl --scan",say:"Telegraf was looking for disks to monitor.",ask:1},
   {when:"(^|/)smartctl .*-n standby(\\s|$)",say:"Telegraf was asking for the health of the disks that are awake. It leaves sleeping ones alone, so most likely something else woke this disk.",ask:1},
   {when:"(^|/)smartctl(\\s|$)",say:"Telegraf was asking your disks about their health and temperature, for a dashboard such as Grafana. It does not read your files.",todo:"In telegraf.conf, under [[inputs.smart]], set nocheck = \"standby\", then restart the container. Sleeping disks are then skipped.",ask:1},
  ]},
 // https://github.com/MauriceNino/dashdot/blob/main/apps/server/src/data/storage/static.ts
 {app:"Dash.",ctr:"(^|[^a-z0-9])(dash(dot|\\.))([-_. ]?(nvidia|docker|[0-9]))*$",prog:"(^|/)server/dist/index\\.cjs(\\s|$)",
  is:[
   {when:"(^|/)(smartctl|lsblk|df)(\\s|$)",say:"Dash. was looking up your disks and how full they are, to show it on its page. It does this in the background too, when nobody has the page open.",todo:"In dashdot.yaml, under server, set enable_background_stats_collection to false (before version 7: DASHDOT_DISABLE_BACKGROUND_STATS_COLLECTION to true in the container settings). Then restart the container. Dash. then collects numbers only while its page is open, so its graphs start empty.",ask:1},
  ]},
 // https://github.com/henrygd/beszel/blob/main/agent/smart.go
 {app:"Beszel",ctr:"(^|[^a-z0-9])(beszel[-_. ]agent)([-_. ]?(alpine|nvidia|intel|[0-9]))*$",prog:"(^|/)beszel-agent(\\s|$)",
  is:[
   {when:"(^|/)smartctl (--json )?--scan",say:"Beszel was looking for disks to monitor.",ask:1},
   {when:"(^|/)smartctl(\\s|$)",say:"Beszel was asking your disks about their health. It leaves sleeping disks alone, except for one first reading of each after the agent starts.",todo:"In the settings of the agent container, set EXCLUDE_SMART to this disk, for example /dev/sda. Beszel then no longer shows the health of that disk.",ask:1},
  ]},
 // https://github.com/prometheus-community/smartctl_exporter/blob/master/readjson.go
 {app:"smartctl exporter",ctr:"(^|[^a-z0-9])(smartctl[-_. ]exporter)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)smartctl_exporter(\\s|$)",
  is:[
   // readjson.go, main.go
   {when:"(^|/)smartctl .*--nocheck[= ]standby(\\s|$)",say:"The smartctl exporter was asking for the health of the disks that are awake. It leaves sleeping ones alone, so most likely something else woke this disk.",ask:1},
   {when:"(^|/)smartctl .*--nocheck[= ]never(\\s|$)",say:"The smartctl exporter was asking your disks about their health, also the sleeping ones. It does not read your files.",todo:"Start the container with --smartctl.powermode-check=standby. Sleeping disks are then skipped.",ask:1},
   {when:"(^|/)smartctl (--json )?--scan",say:"The smartctl exporter was looking for disks to monitor.",ask:1},
   {when:"(^|/)smartctl(\\s|$)",say:"The smartctl exporter was asking your disks about their health, for a dashboard such as Grafana. It does not read your files.",ask:1},
  ]},
 // https://github.com/nicolargo/glances/blob/master/glances/plugins/smart/data.py
 {app:"Glances",ctr:"(^|[^a-z0-9])(glances)([-_. ]?(full|docker|[0-9]))*$",prog:"(^|\\s)-m glances(\\s|$)|(^|/)glances(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",say:"Glances was asking your disks about their health, without checking first whether a disk is asleep.",todo:"Start Glances without --enable-plugin smart, or set disable=True under [smart] in glances.conf. Glances then no longer shows disk health.",ask:1},
  ]},
 // https://github.com/jbartlett777/DiskSpeed
 {app:"DiskSpeed",ctr:"(^|[^a-z0-9])(diskspeed)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)(dd if=/dev/|hdparm )",say:"DiskSpeed was measuring how fast your disks are, or looking for disks. Somebody starts this by hand on its page.",ask:1},
  ]},
 // https://github.com/minio/minio/blob/master/docs/config/README.md
 {app:"MinIO",ctr:"(^|[^a-z0-9])(minio)([-_. ]?(server|docker|[0-9]))*$",prog:"(^|/)minio(\\s|$)",
  is:[
   {file:"/\\.minio\\.sys/(multipart/|tmp/.*/part\\.\\d)",say:"MinIO was storing a file that an app or a person sent to it, or repairing one, or removing an unfinished upload."},
   {file:"/\\.minio\\.sys/tmp(/|$)",say:"MinIO was checking its storage, which it does all the time, or storing a small file.",unclear:1},
   {file:"/\\.minio\\.sys(/|$)",only:"/\\.minio\\.sys(/|$)",say:"MinIO was using its own data or checking its storage, which it does all the time, even when nobody uses it."},
   {when:"(^|/)minio(\\s|$)",say:"MinIO was checking its storage, or storing or reading files for an app that uses it.",unclear:1},
  ]},
 // https://github.com/kopia/kopia/blob/master/cli/command_server_start.go
 {app:"Kopia",ctr:"(^|[^a-z0-9])(kopia)([-_. ]?(ui|server|docker|[0-9]))*$",prog:"(^|/)kopia(\\s|$)",
  is:[
   {file:"(^|/)kopia\\.(repository|blobcfg|maintenance)\\.f$",when:"(^|/)kopia (.* )?server(\\s|$)",say:"Kopia was checking or tidying up its backup folder, which it also does between backups."},
   {when:"(^|/)kopia (.* )?restore(\\s|$)",say:"Kopia was getting files back from a backup."},
   {when:"(^|/)kopia (.* )?snapshot create(\\s|$)",say:"Kopia was making a backup."},
   {when:"(^|/)kopia (.* )?snapshot verify(\\s|$)",say:"Kopia was checking that your backups are complete."},
   {when:"(^|/)kopia (.* )?maintenance run(\\s|$)",say:"Kopia was tidying up its backup folder."},
   {when:"(^|/)kopia(\\s|$)",say:"Kopia was making a backup, checking its backup folder, or getting files back from it.",unclear:1},
  ]},
 // https://github.com/rakshasa/rtorrent/wiki
 {app:"rTorrent",ctr:"(^|[^a-z0-9])(rtorrent|rutorrent)([-_. ]?(rutorrent|flood|docker|vpn|[0-9]))*$",prog:"(^|/)rtorrent(\\s|$)",
  is:[
   {file:"(^|/)[0-9A-F]{40}\\.torrent(\\.\\w+)*$|(^|/)rtorrent\\.dht_cache(\\.new)?$",say:"rTorrent was saving or loading its own data, such as its list of torrents. It saves it regularly, even when nothing is downloading.",todo:"Stop rTorrent, move its session folder to an SSD pool, and set session.path.set in its config file to the new place."},
   {when:"(^|/)rtorrent(\\s|$)",say:"rTorrent was sharing files with other people, downloading, or checking a download.",read:"rTorrent was sharing files with other people, or checking a download.",wrote:"rTorrent was downloading, or saving its own data.",unclear:1},
  ]},
 // https://github.com/uroni/urbackup-server-docker/blob/master/entrypoint.sh
 {app:"UrBackup",ctr:"(^|[^a-z0-9])(urbackup)([-_. ]?(server|docker|[0-9]))*$",prog:"(^|/)urbackupsrv(\\s|$)",
  is:[
   {file:"(^|/)backup_server(_\\w+)?\\.(db|lmdb)([-_]\\w+)?$",say:"UrBackup was using its own database, which it does all the time, or saving a copy of it.",todo:"Keep the folder that belongs to /var/urbackup on an SSD pool. The backups themselves can stay on the array; a copy of the database is also saved there."},
   {when:"(^|/)urbackupsrv(\\s|$)",say:"UrBackup was backing up a computer, tidying up old backups, or saving its own data.",unclear:1},
  ]},
 // https://github.com/gilbertchen/duplicacy/wiki
 {app:"Duplicacy",ctr:"(^|[^a-z0-9])(duplicacy)([-_. ]?(web|cli|docker|[0-9]))*$",prog:"(^|/)duplicacy(_web)?(_linux_\\w+?_[\\d.]+)?(\\s|$)",
  is:[
   {when:"(^|/)duplicacy\\S* (-\\S+ )*backup(\\s|$)",say:"Duplicacy was making a backup."},
   {when:"(^|/)duplicacy\\S* (-\\S+ )*check(\\s|$)",say:"Duplicacy was checking that your backups are complete."},
   {when:"(^|/)duplicacy\\S* (-\\S+ )*prune(\\s|$)",say:"Duplicacy was removing old backups, or looking for ones to remove."},
   {when:"(^|/)duplicacy\\S* (-\\S+ )*restore(\\s|$)",say:"Duplicacy was getting files back from a backup."},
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
   {when:"(^|/)seafserv-gc(\\s|$)",say:"Seafile was looking for data that is no longer needed, and removing it."},
   {when:"(^|/)seaf-fsck .*(--export|-E)(\\s|$)",say:"Seafile was exporting files."},
   {when:"(^|/)seaf-fsck(\\s|$)",say:"Seafile was checking its data for damage."},
   {when:"(^|/)seaf",say:"Seafile was syncing files with a device, showing or storing files for someone, or doing its own work in its data folder.",unclear:1},
  ]},
 // https://github.com/ZoneMinder/zoneminder/blob/master/scripts/zmpkg.pl.in
 {app:"ZoneMinder",ctr:"(^|[^a-z0-9])(zoneminder)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)(zmc|zmaudit\\.pl|zmfilter\\.pl)(\\s|$)",
  is:[
   {when:"(^|/)zmaudit\\.pl(\\s|$)",say:"ZoneMinder was comparing its list of recordings with the files on the disk.",todo:"ZoneMinder > Options > System: turn off RUN_AUDIT, but only if OPT_FAST_DELETE is off as well, or deleted recordings stay and fill the disk. ZoneMinder then no longer repairs its list of recordings by itself."},
   {when:"(^|/)zmfilter\\.pl(\\s|$)",say:"ZoneMinder was applying your filters, for example to delete old recordings."},
   {when:"(^|/)zmc(\\s|$)",say:"ZoneMinder was receiving the picture of a camera, and recording it if that is set."},
   {when:"(^|/)(apache2|nph-zms|zms)(\\s|$)",say:"Someone, or another app, was using the web page of ZoneMinder, for example to watch a camera or a recording."},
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
   {when:"(^|/)minidlnad (.* )?-R(\\s|$)",say:"MiniDLNA was going through all your media again, because it is set to do that at each start, or a TV or another player was using it.",unclear:1},
   {when:"(^|/)minidlnad(\\s|$)",say:"MiniDLNA was looking through your media folders, or a TV or another player was using it.",unclear:1},
  ]},
 // https://help.roonlabs.com/portal/en/kb/articles/roon-server-on-linux
 {app:"Roon",ctr:"(^|[^a-z0-9])((docker[-_. ]?)?roon)([-_. ]?(server|core|docker|[0-9]))*$",prog:"(^|/)Roon(Server|Appliance)(\\s|$)|Roon(Server|Appliance)\\.(dll|exe)|/RAATServer",
  is:[
   {when:"Roon|RAATServer",say:"Roon was playing music, watching your music folders for new albums, or listening to songs in the background to work out how loud they are.",unclear:1},
  ]},
 // https://github.com/tquizzle/clamav-alpine/blob/HEAD/scan.sh
 {app:"ClamAV",ctr:"(^|[^a-z0-9])(clamav)([-_. ]?(alpine|docker|daemon|[0-9]))*$",prog:"(^|/)(clamscan|clamdscan|clamd)(\\s|$)",
  is:[
   {file:"\\.(cvd|cld|cdiff)$",only:"\\.(cvd|cld|cdiff|sign|dat)$|/tmp\\.",say:"ClamAV was loading or updating its list of known viruses. It did not need your files for this.",todo:"Keep the folder that belongs to /var/lib/clamav on an SSD pool."},
   {when:"(^|/)freshclam(\\s|$)",say:"ClamAV was looking for updates of its list of known viruses."},
   {when:"(^|/)(clamscan|clamdscan|clamd)(\\s|$)",say:"ClamAV was reading your files to check them for viruses. With many files this takes hours."},
  ]},
 // https://github.com/hotio/whisparr
 {app:"Whisparr",ctr:"(^|[^a-z0-9])(whisparr)([-_. ]?(app|server|web|docker|main|vpn|v?[0-9]|nightly|develop))*$",prog:"(^|/)Whisparr(\\s|$)",
  is:[
   {file:"(^|/)whisparr_write_test\\.txt$",say:"Whisparr was testing whether it may write to a folder. It does this regularly for its recycling bin, and once when you add or change a folder."},
   {when:"(^|/)ffprobe(\\s|$)",say:"Whisparr was opening a video file to read its resolution, length and codec, usually because the file is new or changed."},
   {when:"(^|/)Whisparr(\\s|$)",say:"Whisparr was checking your video folders, looking for new releases, bringing in a finished download, or saving its own data.",read:"Whisparr was checking your video folders, or reading a finished download.",wrote:"Whisparr was bringing in a finished download, or saving its own data.",unclear:1},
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
   {file:"/Metadata/.*frames\\.parquet(\\.meta\\.json)?$",say:"Channels DVR was checking its data on commercials in your recordings, which it does in the background."},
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
   {when:"ErsatzTV\\.Scanner(\\.dll)? scan-",say:"ErsatzTV was looking for changes in your libraries.",todo:"Settings > Scanner: set \"Library Refresh Interval\" to more hours, or to 0 for never. New files then show up later; with 0, only when you start a scan yourself."},
   {when:"(^|/)ffprobe(\\s|$)",say:"ErsatzTV was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)(ErsatzTV|ffmpeg)",say:"ErsatzTV was playing one of its channels, or saving its own data.",unclear:1},
  ]},
 // https://github.com/StuffAnThings/qbit_manage
 {app:"qBit Manage",ctr:"(^|[^a-z0-9])(qbit[-_. ]?manage)([-_. ]?(docker|[0-9]))*$",prog:"(^|[\\s/])qbit_manage\\.py(\\s|$)",
  is:[
   {when:"qbit_manage",say:"qBit Manage was tidying up your torrents, for example by looking through the download folders for files that no longer belong to one."},
  ]},
 // https://github.com/stevezau/media_preview_generator
 {app:"Media Preview Generator",ctr:"(^|[^a-z0-9])(media[-_. ]?preview[-_. ]?generator|plex[-_. ]?generate[-_. ]?vid[-_. ]?previews)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)(ffmpeg|mediainfo|ffprobe)(\\s|$)",say:"In the background, Media Preview Generator was examining a video, for example to make preview pictures or to find its intro."},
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
 // https://github.com/linuxserver/docker-calibre/blob/master/root/defaults/autostart
 // https://github.com/kovidgoyal/calibre/blob/master/manual/gui.rst
 // https://github.com/kovidgoyal/calibre/blob/master/src/calibre/db/backup.py
 // https://github.com/kovidgoyal/calibre/blob/master/src/calibre/db/fts/pool.py
 {app:"calibre",ctr:"(^|[^a-z0-9])(calibre)([-_. ]?(app|server|desktop|docker|main|vpn|[0-9]))*$",prog:"(^|/)calibre(-parallel|-server)?(\\s|$)",
  is:[
   {when:"calibre-parallel .*calibre\\.db\\.fts",say:"In the background, calibre was reading a book to make its text searchable."},
   {when:"(^|/)calibre-parallel(\\s|$)",say:"calibre was working on a book, for example converting it or reading its title and author.",unclear:1},
   {when:"(^|/)calibre(-server)?(\\s|$)",say:"calibre was opening, adding or changing books, or saving the details of a book next to it.",read:"calibre was opening your library or a book in it.",wrote:"calibre was saving a book, its details or its own data.",unclear:1},
  ]},
 // https://github.com/slskd/slskd/blob/master/docs/config.md
 // https://github.com/slskd/slskd/blob/master/src/slskd/Application.cs
 {app:"slskd",ctr:"(^|[^a-z0-9])(slskd)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)slskd(\\s|$)",
  is:[
   {when:"(^|/)slskd(\\s|$)",say:"slskd was sending a file to someone, looking through the folders you share, downloading, or saving its own data.",read:"slskd was sending a file to someone, looking through the folders you share, or reading its own data.",wrote:"slskd was downloading, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Kometa-Team/Kometa/blob/master/docs/config/settings.md
 // https://github.com/Kometa-Team/Kometa/blob/master/modules/overlays.py
 {app:"Kometa",ctr:"(^|[^a-z0-9])(kometa)([-_. ]?(docker|nightly|develop|[0-9]))*$",prog:"(^|[\\s/])kometa\\.py(\\s|$)",
  is:[
   {when:"kometa\\.py",say:"Kometa was using its settings or pictures for your collections and posters, or saving its own data.",read:"Kometa was reading its settings, its own data, or pictures for your collections and posters.",wrote:"Kometa was saving pictures for your collections and posters, or its own data.",unclear:1},
  ]},
 // https://github.com/jlesage/docker-makemkv/blob/master/README.md
 // https://github.com/jlesage/docker-makemkv/blob/master/rootfs/opt/makemkv/bin/autodiscripper
 {app:"MakeMKV",ctr:"(^|[^a-z0-9])(makemkv)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)makemkv(con)?(\\s|$)",
  is:[
   {when:"(^|/)makemkvcon .*(mkv|backup) (disc|dev):",say:"MakeMKV was copying a DVD or Blu-ray to your disks."},
   {when:"(^|/)makemkvcon .*info disc:9999",say:"MakeMKV was checking whether a disc is in the drive."},
   {when:"(^|/)makemkv(con)?(\\s|$)",say:"MakeMKV was opening a video or a copy of a disc, or saving a video.",read:"MakeMKV was opening a video or a copy of a disc, or showing your folders to someone.",wrote:"MakeMKV was saving a video, or its own data.",unclear:1},
  ]},
 // https://github.com/tubearchivist/tubearchivist/blob/develop/docker_assets/run.sh
 // https://github.com/tubearchivist/tubearchivist/blob/develop/backend/video/views.py
 // https://github.com/tubearchivist/tubearchivist/blob/develop/backend/video/src/index.py
 // https://github.com/tubearchivist/tubearchivist/blob/develop/backend/task/src/task_config.py
 {app:"TubeArchivist",ctr:"(^|[^a-z0-9])(tube[-_. ]?archivist)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])backend_start\\.py(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg .* -skip_frame nokey .*image2pipe",say:"TubeArchivist was making the small preview pictures for the time bar, normally because someone had opened a video."},
   {when:"(^|/)ffprobe(\\s|$)",say:"TubeArchivist was reading the details of a video, normally because it is new."},
   {when:"(^|[\\s/])celery(\\s|$)|(^|/)ffmpeg(\\s|$)",say:"In the background, TubeArchivist was saving or checking videos, or backing up or restoring its database.",read:"In the background, TubeArchivist was checking the videos and pictures it has saved, or reading a backup of its database.",wrote:"In the background, TubeArchivist was saving a video, a picture or a backup of its database.",unclear:1},
   {when:"backend_start\\.py|multiprocessing",say:"Someone was watching a video in TubeArchivist or using its page, or it was starting.",unclear:1},
  ]},
 // https://github.com/Difegue/LANraragi/blob/dev/lib/Shinobu.pm
 // https://github.com/Difegue/LANraragi/blob/dev/lib/LANraragi/Utils/Minion.pm
 {app:"LANraragi",ctr:"(^|[^a-z0-9])(lanraragi)([-_. ]?(app|server|web|docker|main|vpn|nightly|[0-9]))*$",prog:"/lanraragi(\\s|/|$)|(^|[\\s/])Shinobu\\.pm(\\s|$)",
  is:[
   {when:"Shinobu\\.pm",say:"LANraragi was looking for new or changed comics in your folder."},
   {when:"lanraragi|launcher\\.pl",say:"LANraragi was opening a comic for a reader, making cover pictures, or saving a new comic.",read:"LANraragi was opening a comic, for a reader or to make pictures of its pages.",wrote:"LANraragi was saving pictures of pages, a new comic, or its own data.",unclear:1},
  ]},
 // https://github.com/rommapp/romm/tree/master/docker/s6-overlay/s6-rc.d
 // https://github.com/rommapp/romm/blob/master/docker/nginx/templates/default.conf.template
 // https://github.com/rommapp/romm/blob/master/backend/adapters/services/rahasher.py
 {app:"RomM",ctr:"(^|[^a-z0-9])(romm)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)RAHasher(\\s|$)",say:"RomM was reading a game file to recognise the game."},
   {when:"(^|[\\s/])rq worker .*\\sscans(\\s|$)",say:"RomM was looking through your game folders, or saving covers and details of the games it found.",read:"RomM was looking through your game folders.",wrote:"RomM was saving covers or other details of your games.",unclear:1},
   {when:"^nginx: worker",say:"Most likely someone was using RomM: looking at the games, or downloading or playing one."},
   {when:"(^|[\\s/])sync_watcher\\.py",say:"RomM was looking for changes in the folder where it syncs saved games."},
   {when:"(^|[\\s/])watcher\\.py",say:"RomM was looking for changes in your folder of games."},
   {when:"(^|[\\s/])(gunicorn|rq)(:|\\s|$)",say:"RomM was showing your games to someone, or doing its own work in the background.",unclear:1},
  ]},
 // https://github.com/mylar3/mylar3/blob/master/mylar/PostProcessor.py
 // https://github.com/mylar3/mylar3/blob/master/mylar/updater.py
 // https://github.com/mylar3/mylar3/blob/master/mylar/cmtagmylar.py
 // https://github.com/mylar3/mylar3/blob/master/mylar/opds.py
 {app:"Mylar3",ctr:"(^|[^a-z0-9])(mylar3?)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])Mylar\\.py(\\s|$)",
  is:[
   {when:"comictagger\\.py",say:"Mylar3 was converting a comic file, or writing its details into it, normally because it is new."},
   {when:"Mylar\\.py",say:"Mylar3 was checking your comic folders, opening a comic for a reader, bringing in a finished download, or saving its own data.",read:"Mylar3 was checking your comic folders, reading a finished download, or opening a comic for a reader.",wrote:"Mylar3 was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Casvt/Kapowarr/blob/main/backend/features/tasks.py
 // https://github.com/Casvt/Kapowarr/blob/main/backend/implementations/converters.py
 {app:"Kapowarr",ctr:"(^|[^a-z0-9])(kapowarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])Kapowarr\\.py(\\s|$)",
  is:[
   {when:"(^|/)rar_linux_64(\\s|$)",say:"Kapowarr was packing or unpacking a comic, normally because it is new or is being converted."},
   {when:"Kapowarr\\.py|multiprocessing",say:"Kapowarr was checking your comic folders, bringing in a finished download, or saving its own data.",read:"Kapowarr was checking your comic folders, or reading a finished download.",wrote:"Kapowarr was bringing in a finished download, changing a comic, or saving its own data.",unclear:1},
  ]},
 // https://github.com/beetbox/beets/blob/master/docs/reference/cli.rst
 // https://github.com/beetbox/beets/blob/master/beetsplug/web/__init__.py
 // https://github.com/beetbox/beets/blob/master/beetsplug/replaygain.py
 // https://github.com/beetbox/beets/blob/master/beetsplug/convert.py
 {app:"beets",ctr:"(^|[^a-z0-9])(beets)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])beet(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg .*ebur128",say:"beets was measuring how loud a song is, so that all songs can be played at an even volume."},
   {when:"(^|/)ffmpeg .*-i ",say:"beets was converting a song."},
   {when:"(^|[\\s/])beet( -\\S+( /\\S+)?)* (import|imp|im)(\\s|$)",say:"beets was adding music to your library, or updating its details."},
   {when:"(^|[\\s/])beet( -\\S+( /\\S+)?)* (update|upd|up)(\\s|$)",say:"beets was updating its library after changes to your songs. It may move or rename files."},
   {when:"(^|[\\s/])beet( -\\S+( /\\S+)?)* web(\\s|$)",say:"Someone was using the web page of beets, for example to play a song, or that page was starting.",unclear:1},
   {when:"(^|[\\s/])beet( -\\S+( /\\S+)?)* (remove|rm)(\\s|$)",say:"beets was removing music from its library, which does not always delete the files."},
   {when:"(^|[\\s/])beet( -\\S+( /\\S+)?)* (move|mv)(\\s|$)",say:"beets was moving or copying files of your music library."},
   {when:"(^|[\\s/])beet(\\s|$)",say:"beets was working on your music library.",unclear:1},
  ]},
 // https://github.com/ShokoAnime/ShokoServer/tree/master/Shoko.Server/Scheduling/Jobs/Shoko
 // https://github.com/ShokoAnime/ShokoServer/blob/master/Shoko.Server/MediaInfo/MediaInfoUtility.cs
 // https://github.com/ShokoAnime/ShokoServer/blob/master/Shoko.Server/API/v3/Controllers/FileController.cs
 {app:"Shoko Server",ctr:"(^|[^a-z0-9])(shoko)([-_. ]?(anime|app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Shoko\\.(CLI|Server)(\\s|$)",
  is:[
   {when:"(^|/)mediainfo(\\s|$)",say:"Shoko was reading the details of a video, normally because it is new or changed."},
   {when:"(^|/)Shoko\\.(CLI|Server)(\\s|$)",say:"Shoko was looking through your folders, reading a video to recognise it or to play it, or moving a file.",read:"Shoko was looking through your folders, or reading a video to recognise it or to play it.",wrote:"Shoko was moving a file to another folder, or saving its own data.",unclear:1},
  ]},
 // https://github.com/SickGear/SickGear/blob/main/sickgear/show_updater.py
 // https://github.com/SickGear/SickGear/blob/main/sickgear/auto_media_process.py
 {app:"SickGear",ctr:"(^|[^a-z0-9])(sickgear)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])sickgear\\.py(\\s|$)",
  is:[
   {when:"sickgear\\.py",say:"SickGear was checking your series folders, bringing in a finished download, or saving its own data.",read:"SickGear was checking your series folders, or looking for finished downloads.",wrote:"SickGear was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/CouchPotato/CouchPotatoServer/blob/master/couchpotato/core/plugins/renamer.py
 // https://github.com/CouchPotato/CouchPotatoServer/blob/master/couchpotato/core/plugins/manage.py
 {app:"CouchPotato",ctr:"(^|[^a-z0-9])(couch[-_. ]?potato)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])CouchPotato\\.py(\\s|$)",
  is:[
   {when:"CouchPotato\\.py",say:"CouchPotato was checking your movie folders, bringing in a finished download, or saving its own data.",read:"CouchPotato was checking your movie folders, or looking for finished downloads.",wrote:"CouchPotato was bringing in a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/airsonic-advanced/airsonic-advanced/blob/master/airsonic-main/src/main/java/org/airsonic/player/service/SettingsService.java
 // https://github.com/airsonic-advanced/airsonic-advanced/blob/master/airsonic-main/src/main/java/org/airsonic/player/service/metadata/FFmpegParser.java
 // https://github.com/airsonic-advanced/airsonic-advanced/blob/master/airsonic-main/src/main/java/org/airsonic/player/service/MediaScannerService.java
 // https://github.com/airsonic/airsonic/blob/master/airsonic-main/src/main/java/org/airsonic/player/service/SettingsService.java
 {app:"Airsonic",ctr:"(^|[^a-z0-9])(airsonic)([-_. ]?(advanced|app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])airsonic[^\\s/]*\\.war(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg .*-f mjpeg ",say:"Airsonic was taking a still picture out of a video."},
   {when:"(^|/)ffprobe(\\s|$)",say:"Airsonic was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ffmpeg .*(-f (mp3|wav|mp4|mpegts|s16be) |-hls_time )",say:"Airsonic was converting a song or video for someone who was playing it.",play:1},
   {when:"airsonic|(^|/)java(\\s|$)",say:"Airsonic was playing something, looking through your music folders, or saving a podcast or its own data.",read:"Airsonic was playing something without conversion, or looking through your music folders.",wrote:"Airsonic was saving a podcast or its own data.",unclear:1},
  ]},
 // https://github.com/IrosTheBeggar/mStream/blob/master/src/db/task-queue.js
 // https://github.com/IrosTheBeggar/mStream/blob/master/src/util/worker-process.js
 // https://github.com/IrosTheBeggar/mStream/blob/master/src/api/transcode.js
 // https://github.com/IrosTheBeggar/mStream/blob/master/src/db/waveform-lib.js
 // https://github.com/IrosTheBeggar/mStream/blob/master/src/db/audio-analysis-lib.js
 // https://github.com/IrosTheBeggar/mStream/blob/master/src/backup/worker.mjs
 {app:"mStream",ctr:"(^|[^a-z0-9])(mstream)([-_. ]?(app|server|web|docker|main|vpn|music|[0-9]))*$",prog:"(^|[\\s/])mstream(/|\\s|$)",
  is:[
   {when:"(^|/)rust-parser\\S* --waveform-scan|(^|/)ffmpeg .*-f u8 ",say:"mStream was reading a song to draw its waveform, the curve of loud and quiet parts in the player."},
   {when:"(^|/)rust-parser\\S* --fingerprint",say:"In the background, mStream was listening to a song to recognise it."},
   {when:"(^|/)ffmpeg .*-f f32le ",say:"In the background, mStream was analysing a song, for example to work out its tempo."},
   {when:"(^|/)rust-parser|/db/scanner\\.mjs|--mstream-worker=scanner",say:"mStream was looking through your music folders for new or changed songs."},
   {when:"/backup/worker\\.mjs|--mstream-worker=backup",say:"mStream was comparing your music with its backup folder, and updating the backup if needed."},
   {when:"(^|/)ffmpeg .*(-acodec \\S+ -ab |-nostdin -ss .*-f mp3 )",say:"mStream was converting a song, for someone who was listening or downloading, or for an export."},
   {when:"mstream|(^|/)ffmpeg(\\s|$)",say:"mStream was playing a song without conversion, saving a file, or doing its own work in the background.",unclear:1},
  ]},
 // https://github.com/gerbera/gerbera/blob/master/doc/config-import.rst
 // https://github.com/gerbera/gerbera/blob/master/doc/transcoding.rst
 {app:"Gerbera",ctr:"(^|[^a-z0-9])(gerbera)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)gerbera(\\s|$)",
  is:[
   {when:"(^|/)(ffmpeg|c?vlc)(\\s|$)",say:"Gerbera was converting a file for someone who was playing it.",play:1},
   {when:"(^|/)gerbera(\\s|$)",say:"Gerbera was sending a file to a TV or player, looking through your folders, or saving its own data.",read:"Gerbera was sending a file to a TV or player, or looking through your folders.",wrote:"Gerbera was saving its own data.",unclear:1},
  ]},
 // http://wiki.serviio.org/doku.php?id=library_scanning_mechanism
 // https://serviio.org/features
 // https://github.com/linuxserver-archive/docker-serviio
 {app:"Serviio",ctr:"(^|[^a-z0-9])(serviio)([-_. ]?(app|server|web|docker|main|vpn|pro|[0-9]))*$",prog:"/serviio/(lib|config)/",
  is:[
   {when:"(^|/)ffmpeg(\\s|$)",say:"Serviio was making a preview picture, or converting a file for someone who was playing it.",unclear:1},
   {when:"serviio",say:"Serviio was sending a file to a TV or player, looking through your folders, or saving its own data.",read:"Serviio was sending a file to a TV or player, or looking through your folders.",wrote:"Serviio was saving its own data.",unclear:1},
  ]},
 // https://github.com/chrisbenincasa/tunarr/blob/main/Dockerfile, types/src/schemas/settingsSchemas.ts
 {app:"Tunarr",ctr:"(^|[^a-z0-9])(tunarr)([-_. ]?(docker|edge|[0-9]))*$",prog:"(^|/)tunarr(\\s|$)",
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Tunarr was reading the details of a video, normally because it is new."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Tunarr was playing one of its channels for someone, or copying subtitles out of a video.",unclear:1},
   {when:"(^|/)tunarr(\\s|$)",say:"Tunarr was looking through your video or music folders, or saving its own data.",read:"Tunarr was looking through your video or music folders, or reading its own data.",wrote:"Tunarr was saving its own data.",unclear:1,todo:"Settings > Scanner > Scheduled scans: choose a time when the disks are awake anyway. With \"Off\", new videos are only found when you start a scan yourself, and synced playlists and collections are no longer updated."},
  ]},
 // https://github.com/garethgeorge/backrest/blob/main/README.md
 // https://github.com/garethgeorge/backrest/blob/main/pkg/restic/restic.go
 {app:"Backrest",ctr:"(^|[^a-z0-9])(backrest)([-_. ]?(app|server|web|docker|main|[0-9]))*$",prog:"(^|/)backrest(\\s|$)",
  is:[
   {when:"(^|/)restic\\S* (-\\S+ ([^-\\s]\\S* )?)*backup(\\s|$)",say:"Backrest was making a backup."},
   {when:"(^|/)restic\\S* (-\\S+ ([^-\\s]\\S* )?)*check(\\s|$)",say:"Backrest was checking a backup folder for damage."},
   {when:"(^|/)restic\\S* (-\\S+ ([^-\\s]\\S* )?)*(prune|forget)(\\s|$)",say:"Backrest was removing old backups, or clearing up the space they used."},
   {when:"(^|/)restic\\S* (-\\S+ ([^-\\s]\\S* )?)*(restore|dump)(\\s|$)",say:"Backrest was getting files back from a backup."},
   {when:"(^|/)restic\\S* (-\\S+ ([^-\\s]\\S* )?)*stats(\\s|$)",say:"Backrest was measuring how much space your backups take."},
   {when:"(^|/)restic\\S*(\\s|$)",say:"Backrest was looking up which backups there are, looking into one, or changing its details.",unclear:1},
   {when:"(^|/)backrest(\\s|$)",say:"Backrest was using its own data, for example its record of past backups.",unclear:1},
  ]},
 // https://github.com/restic/rest-server/blob/master/repo/repo.go
 // https://restic.readthedocs.io/en/stable/100_references.html#locks
 {app:"restic rest-server",ctr:"(^|[^a-z0-9])(rest[-_. ]?server|restic[-_. ]?server)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)rest-server(\\s|$)",
  is:[
   {when:"(^|/)rest-server(\\s|$)",say:"Another computer or app was using the restic backups stored here: making a backup, checking or tidying up older ones, or getting files back.",read:"Another computer or app was reading the restic backups stored here. That happens before a new backup, for a check, and to get files back.",wrote:"Another computer or app was saving a restic backup here, tidying up older ones, or marking them as in use.",unclear:1},
  ]},
 // https://github.com/Nold360/docker-borgserver/blob/master/data/run.sh
 {app:"borgserver",ctr:"(^|[^a-z0-9])(borg[-_. ]?(backup[-_. ]?)?server)([-_. ]?(docker|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)borg (-\\S+ )*serve(\\s|$)",say:"Another computer or app was using the Borg backups stored here: making a backup, checking or tidying up older ones, or getting files back.",unclear:1},
   {when:"(^|/)chown -R borg",say:"borgserver was starting. Each time it starts, it goes through all files of the backups to set their owner."},
  ]},
 // https://github.com/boredazfcuk/docker-icloudpd/blob/master/sync-icloud.sh
 // https://github.com/boredazfcuk/docker-icloudpd/blob/master/launcher.sh
 {app:"iCloud Photos Downloader",ctr:"(^|[^a-z0-9])(icloudpd|icloud[-_. ]?photos[-_. ]?downloader)([-_. ]?(docker|[0-9]))*$",prog:"(^|[\\s/])icloudpd(\\s|$)",
  is:[
   {when:"(^|/)icloudpd .*--only-print-filenames",say:"iCloud Photos Downloader was checking which of your iCloud photos are not saved here yet."},
   {when:"(^|/)find .*-exec (chown|chgrp|chmod) ",say:"iCloud Photos Downloader was starting. Each time it starts, it goes through all downloaded photos to check their owner and permissions."},
   {when:"(^|/)icloudpd(\\s|$)",say:"iCloud Photos Downloader was checking for new photos in iCloud, or saving photos and videos here.",read:"iCloud Photos Downloader was checking which of your iCloud photos are already saved here.",wrote:"iCloud Photos Downloader was saving photos or videos from iCloud, or its own data.",unclear:1},
   {when:"sync-icloud\\.sh|(^|/)find ",say:"iCloud Photos Downloader was going through its folders, before or after a download.",unclear:1},
  ]},
 // https://github.com/abraunegg/onedrive/blob/master/docs/application-config-options.md#monitor_interval
 {app:"OneDrive client",ctr:"(^|[^a-z0-9])(onedrive)([-_. ]?(client|docker|[0-9]))*$",prog:"(^|/)onedrive(\\s|$)",
  is:[
   {when:"(^|/)onedrive(\\s|$)",say:"The OneDrive client was looking for changed files, or copying files to or from OneDrive.",read:"The OneDrive client was looking through your folder for new or changed files, or sending files to OneDrive.",wrote:"The OneDrive client was saving files from OneDrive, or its own data.",unclear:1},
  ]},
 // https://github.com/AlistGo/alist/blob/main/drivers/local/driver.go
 // https://github.com/AlistGo/alist/blob/main/internal/search/build.go
 {app:"AList",ctr:"(^|[^a-z0-9])(alist)([-_. ]?(aria2|docker|[0-9]))*$",prog:"(^|/)alist(\\s|$)",
  is:[
   {when:"(^|/)ff(mpeg|probe)(\\s|$)",say:"AList was making a small preview picture for someone who was looking through a folder."},
   {when:"(^|/)aria2c(\\s|$)",say:"AList was downloading files, or checking a download."},
   {when:"(^|/)alist(\\s|$)",say:"AList was showing, sending or saving files for someone, or making its search list.",read:"AList was showing or sending files to someone, or looking through your folders to make its search list.",wrote:"AList was saving files for someone, or its own data.",unclear:1},
  ]},
 // https://github.com/OpenListTeam/OpenList/blob/main/drivers/local/driver.go
 // https://github.com/OpenListTeam/OpenList/blob/main/internal/search/build.go
 {app:"OpenList",ctr:"(^|[^a-z0-9])(openlist)([-_. ]?(aria2|docker|[0-9]))*$",prog:"(^|/)openlist(\\s|$)",
  is:[
   {when:"(^|/)ff(mpeg|probe)(\\s|$)",say:"OpenList was making a preview picture or converting a video, for someone who was using it."},
   {when:"(^|/)aria2c(\\s|$)",say:"OpenList was downloading files, or checking a download."},
   {when:"(^|/)openlist(\\s|$)",say:"OpenList was showing, sending or saving files for someone, or making its search list.",read:"OpenList was showing or sending files to someone, or looking through your folders to make its search list.",wrote:"OpenList was saving files for someone, or its own data.",unclear:1},
  ]},
 // https://github.com/9001/copyparty/blob/hovudstraum/README.md#file-indexing
 // https://github.com/9001/copyparty/blob/hovudstraum/scripts/docker/README.md
 // https://github.com/9001/copyparty/blob/hovudstraum/copyparty/th_srv.py
 {app:"copyparty",ctr:"(^|[^a-z0-9])(copyparty)([-_. ]?(ac|dj|im|iv|min|docker|[0-9]))*$",prog:"(^|[\\s/])copyparty(-sfx|-en)?(\\.pyz?)?(\\s|$)",
  is:[
   {file:"/\\.hist/(th|ac)(/|$)",only:"/\\.hist(/|$)",say:"copyparty was making, showing or tidying up its previews and converted songs. It keeps them in a folder named .hist next to your files.",todo:"In copyparty.conf, add the line \"hist: /cfg/hists/\" under [global], and keep the folder that belongs to /cfg on an SSD pool. New previews and the list of your files are then stored there."},
   {file:"/\\.hist(/|$)",only:"/\\.hist(/|$)",say:"copyparty was using its list of your files, or older versions of text files. It keeps them in a folder named .hist next to your files.",todo:"In copyparty.conf, add the line \"hist: /cfg/hists/\" under [global], and keep the folder that belongs to /cfg on an SSD pool. New previews and the list of your files are then stored there."},
   {when:"(^|/)ffmpeg .*-frames:v 1(\\s|$)",say:"copyparty was making a preview picture of a file."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"copyparty was making a preview of a file, or converting a song for someone.",unclear:1},
   {when:"(^|/)ffprobe(\\s|$)",say:"copyparty was reading the details of a media file, for its list or a preview."},
   {when:"copyparty",say:"copyparty was showing, sending or saving files for someone, or looking through your folders for new files.",read:"copyparty was showing or sending files to someone, or looking through your folders for new files.",wrote:"copyparty was saving files for someone, or its own data.",unclear:1},
  ]},
 // https://github.com/jlesage/docker-cloudberry-backup/blob/master/README.md
 // https://help.msp360.com/cloudberry-backup-mac-linux/backup/file-backup-nbf
 // https://help.msp360.com/cloudberry-backup-mac-linux/backup/about/mandatory-consistency-check
 {app:"CloudBerry Backup",ctr:"(^|[^a-z0-9])(cloudberry([-_. ]?backup)?|msp360([-_. ]?backup)?)([-_. ]?(docker|[0-9]))*$",prog:"/(MSP360|CloudBerry) Backup/bin/",
  is:[
   {when:"/(MSP360|CloudBerry) Backup/bin/",say:"CloudBerry Backup was making or checking a backup, getting files back, or showing your folders in its window.",unclear:1},
  ]},
 // https://github.com/pyload/pyload/blob/main/Dockerfile
 // https://github.com/pyload/pyload/blob/main/src/pyload/plugins/extractors/UnRar.py
 // https://github.com/pyload/pyload/blob/main/src/pyload/plugins/addons/HotFolder.py
 {app:"pyLoad",ctr:"(^|[^a-z0-9])(pyload)([-_. ]?(ng|app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])pyload(\\s|$)",
  is:[
   {when:"(^|/)(7zz?|7za|unrar|rar)(\\s|$)",say:"pyLoad was unpacking a finished download, or checking it before that."},
   {when:"(^|[\\s/])pyload(\\s|$)",say:"pyLoad was downloading, unpacking, looking for new download links in a folder, or saving its own data.",unclear:1},
  ]},
 // https://github.com/rogerfar/rdt-client/blob/main/README.md
 // https://github.com/rogerfar/rdt-client/blob/main/server/RdtClient.Service/BackgroundServices/WatchFolderChecker.cs
 // https://github.com/rogerfar/rdt-client/blob/main/server/RdtClient.Service/Services/UnpackClient.cs
 {app:"rdt-client",ctr:"(^|[^a-z0-9])(rdt[-_. ]?client|real[-_. ]?debrid[-_. ]?client)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|[\\s/])RdtClient\\.Web",
  is:[
   {when:"(^|/)chown -R \\S+ /app /data(\\s|$)",say:"rdt-client was starting. Each time it starts, it goes through its data folder, normally with your downloads in it, to set the owner of the files.",todo:"In the container settings, add the variable SKIP_CHOWN with the value true. If rdt-client can then no longer save files, remove it again."},
   {when:"RdtClient\\.Web",say:"rdt-client was downloading, unpacking a finished download, looking in its watch folder, or saving its own data.",read:"rdt-client was unpacking a finished download, looking in its watch folder for something new to download, or reading its own data.",wrote:"rdt-client was downloading, unpacking a finished download, or saving its own data.",unclear:1},
  ]},
 // https://github.com/photoview/photoview/tree/master/api/scanner
 // https://github.com/photoview/photoview/blob/master/api/graphql/models/media.go
 {app:"Photoview",ctr:"(^|[^a-z0-9])(photoview)([-_. ]?(app|server|web|docker|main|[0-9]))*$",prog:"(^|/)photoview(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg .*-vframes 1(\\s|$)",say:"Photoview was making a preview picture of a video, normally because it is new."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Photoview was converting a video so that it can be played in a browser, normally because it is new."},
   {when:"(^|/)(exiftool|ffprobe)(\\s|$)",say:"Photoview was reading the details of a photo or video, normally because it is new."},
   {when:"(^|/)photoview(\\s|$)",say:"Photoview was looking through your folders for new photos and videos, or showing them to someone.",unclear:1,wrote:"Photoview was saving preview pictures, or its own data."},
  ]},
 // https://github.com/bpatrik/pigallery2/blob/master/src/backend/model/database/GalleryManager.ts
 // https://github.com/bpatrik/pigallery2/tree/master/src/backend/model/jobs/jobs
 {app:"PiGallery2",ctr:"(^|[^a-z0-9])(pi[-_. ]?gallery[-_. ]?2?)([-_. ]?(app|server|web|docker|main|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)ff(mpeg|probe)(\\s|$)",say:"PiGallery2 was working on a video: reading its details, making a preview picture, or converting it.",unclear:1},
   {when:"src/backend/index",say:"Someone was looking at photos in PiGallery2, or it was doing one of its jobs, such as looking for new photos.",wrote:"PiGallery2 was saving preview pictures, or its own data.",unclear:1},
  ]},
 // https://github.com/Piwigo/piwigo-docker/blob/main/config/init-script.sh
 // https://github.com/Piwigo/Piwigo/blob/master/admin/include/functions_upload.inc.php
 // https://github.com/Piwigo/Piwigo/blob/master/i.php
 {app:"Piwigo",ctr:"(^|[^a-z0-9])(piwigo)([-_. ]?(app|server|web|docker|main|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)find /var/www/html/piwigo/? ",say:"Piwigo was starting. Each time it starts, it goes through all its files, including your photos, to check their owner."},
   {when:"(^|/)(magick|convert|identify|ffmpeg|ffprobe|exiftool)(\\s|$)",say:"Piwigo was making smaller copies of a photo, taking a preview picture from a video, or reading the details of a file."},
   {when:"(^|/)(php-fpm\\S*|nginx)(:|\\s|$)",say:"Piwigo was most likely showing photos to someone, or taking in new ones.",read:"Piwigo was most likely showing photos to someone.",wrote:"Piwigo was saving new photos, smaller copies of them, or its own data.",unclear:1},
  ]},
 // https://github.com/LycheeOrg/Lychee/blob/master/docker/scripts/05-permissions-check.sh
 // https://github.com/LycheeOrg/Lychee/blob/master/docker/scripts/entrypoint.sh
 // https://github.com/LycheeOrg/Lychee/blob/master/docker-compose.yaml
 {app:"Lychee",ctr:"(^|[^a-z0-9])(lychee)([-_. ]?(app|api|server|web|worker|docker|main|[0-9]))*$",prog:"(?!)",
  is:[
   {when:"(^|/)find /app/public/uploads ",say:"Lychee was starting. Each time it starts, it goes through all your photos to check their owner and permissions.",todo:"If Lychee can read and save your photos, set SKIP_PERMISSIONS_CHECKS to yes in the container settings."},
   {when:"(^|/)(ffmpeg|ffprobe|exiftool)(\\s|$)",say:"Lychee was reading the details of a photo or video, or making a preview picture, normally because it is new."},
   {when:"artisan lychee:sync(\\s|$)",say:"Lychee was taking in photos from a folder. A script or somebody starts this."},
   {when:"artisan queue:work(\\s|$)",say:"In the background, Lychee was working on photos, for example making smaller copies of new ones.",unclear:1},
   {when:"(^|/)(php|php-fpm\\S*|nginx|frankenphp)(:|\\s|$)",say:"Lychee was most likely showing photos to someone, or taking in new ones.",read:"Lychee was most likely showing photos to someone.",wrote:"Lychee was saving new photos, smaller copies of them, or its own data.",unclear:1},
  ]},
 // https://photostructure.com/server/tools/
 // https://github.com/photostructure/photostructure-for-servers/blob/main/defaults.env (PS_SYNC_CRON)
 {app:"PhotoStructure",ctr:"(^|[^a-z0-9])(photostructure)([-_. ]?(app|server|web|docker|main|[0-9]))*$",prog:"/photostructure(/|\\s|$)",
  is:[
   {when:"(^|/)sync\\.js(\\s|$)",say:"PhotoStructure was looking through your folders for new or changed photos and videos.",todo:"In the container settings, set PS_SYNC_CRON to a time when the disks are awake anyway (0 18 * * * is every day at 18:00), or to \"disabled\". With \"disabled\", no sync starts at a set time any more: start one yourself to find new photos."},
   {when:"(^|/)web\\.js(\\s|$)",say:"PhotoStructure was most likely showing photos or videos to someone.",wrote:"PhotoStructure was saving its own data.",unclear:1},
   {when:"photostructure|(^|/)(ffmpeg|ffprobe|exiftool)(\\s|$)",say:"PhotoStructure was showing photos to someone, or working on new photos and videos in the background.",unclear:1},
  ]},
 // https://github.com/lancachenet/monolithic/tree/master/overlay
 // https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_cache_path
 {app:"LanCache",ctr:"(^|[^a-z0-9])(lancache([-_. ]?(monolithic|bundle|cache|docker|[0-9]))*|monolithic)$",prog:"(?!)",
  is:[
   {file:"(^|/)logs/(stream-)?access\\.log$",only:"(^|/)logs/[^/]*\\.log$",say:"LanCache was noting a request in its log. It also does this from time to time when nobody downloads anything.",todo:"In the container settings, set the folder that belongs to /data/logs to one on an SSD pool."},
   {when:"nginx: cache loader",say:"LanCache had just started and was going through all stored downloads to know what it has."},
   {when:"nginx: cache manager",say:"LanCache was looking after its stored downloads, and removing some when it needs room."},
   {when:"(^|/)find /data",say:"LanCache was starting and checking the permissions of its stored downloads."},
   {when:"nginx",say:"A device in your network was downloading a game or an update through LanCache.",read:"A device in your network was downloading a game or an update that LanCache had already stored.",wrote:"A device in your network was downloading a game or an update, and LanCache was storing it or noting it in its log.",unclear:1},
  ]},
 // https://github.com/automatic-ripping-machine/automatic-ripping-machine/tree/main/arm/ripper
 {app:"Automatic Ripping Machine",ctr:"(^|[^a-z0-9])(automatic[-_. ]?ripping[-_. ]?machine)([-_. ]?(docker|[0-9]))*$|^arm([-_. ]?rippers?)?$",prog:"/arm/(ripper/main|runui)\\.py(\\s|$)",
  is:[
   {when:"(^|/)makemkvcon(\\s|$)|(^|/)dd if=",say:"Automatic Ripping Machine was checking a disc, or copying it to your server."},
   {when:"(^|/)abcde(\\s|$)",say:"Automatic Ripping Machine was copying a music CD to your server."},
   {when:"(^|/)(HandBrakeCLI|ffmpeg)(\\s|$)",say:"Automatic Ripping Machine was examining or converting a video from a disc."},
   {when:"/ripper/main\\.py(\\s|$)",say:"Automatic Ripping Machine was working on a disc: getting it ready, or moving the finished files."},
   {when:"/runui\\.py(\\s|$)",say:"Someone had the page of Automatic Ripping Machine open, or it was saving its own data.",unclear:1},
  ]},
 // https://github.com/jlesage/docker-filebot/blob/master/README.md
 // https://github.com/jlesage/docker-filebot/blob/master/rootfs/etc/services.d/amc/run
 {app:"FileBot",ctr:"(^|[^a-z0-9])(filebot)([-_. ]?(docker|[0-9]))*$",prog:"/filebot(\\.jar)?(\\s|$)",
  is:[
   {when:"(^|/)(find .* -follow -type f|ls -1qA )",say:"FileBot was checking its watch folder for new files. It does this again and again, even when nothing is new.",todo:"In the container settings, set AMC_ENABLED to 0 if you only use FileBot by hand, or raise AMC_INTERVAL so that it looks less often."},
   {when:"(^|\\s)fn:amc(\\s|$)",say:"FileBot was sorting and renaming new files from its watch folder."},
   {when:"filebot\\.jar",say:"FileBot was most likely showing, renaming or moving files for someone."},
  ]},
 // https://github.com/binhex/arch-krusader/blob/master/README.md
 // https://docs.kde.org/stable5/en/krusader/krusader/features.html
 {app:"Krusader",ctr:"(^|[^a-z0-9])(krusader)([-_. ]?(docker|[0-9]))*$",prog:"(^|/)krusader(\\s|$)",
  is:[
   {when:"(^|/)(krusader|kio\\S*)(\\s|$)",say:"Krusader was most likely showing, searching or copying files for someone."},
  ]},
];
// Jobs of plugins, of Unraid and of other computers that a command, what started it, or a file tells apart. The first one counts.
//   who = type and name of the cause, as in Top causes; none = any that is not one of the apps above. Without "when" and "file" it always counts.
//   look = only when nothing was written
window.SpinupJobs=[
 // Unraid: webGui/scripts/flash_backup, also started by Appdata Backup
 {who:"^script:flash_backup$",say:"Unraid was making a backup of its flash drive. Appdata Backup can start this too, as part of its own backup."},
 // https://ffmpeg.org/ffprobe.html -count_frames, -count_packets; the same for every program that starts it
 {when:"(^|/)ffprobe .*-count_(packets|frames)",say:"A whole video was read to count its pictures. Converting tools do this to check that the new file is complete."},
 {when:"(^|/)ffmpeg .*-f null",say:"A video was read without saving a new one. This is done to check it for errors, or to measure something."},
 // https://github.com/unraid/fix.common.problems include/tests.php (hdparm -W on all disks, hdparm -N on parity), scripts/scan.php; skipped for sleeping disks with this setting
 {who:"^plugin:fix\\.common\\.problems$",when:"(^|/)hdparm -[WN] /dev/",say:"Fix Common Problems was asking your disks about one of their settings, as part of its scan. It did not read your files.",todo:"Settings > Fix Common Problems: set \"Avoid spinning up disks for tests\" to \"Skip tests on spun down disks\".",ask:1},
 // https://github.com/unraid/fix.common.problems DockerSafeNewPerms.page, scripts/newperms.php
 {when:"/fix\\.common\\.problems/scripts/newperms\\.(php|sh)",say:"Docker Safe New Perms, a tool of Fix Common Problems, was setting the permissions of the files in your shares, normally except the folders of your containers. Somebody starts this by hand."},
 // https://github.com/Commifreak/unraid-appdata.backup src/include/http.php, src/scripts/restore.php, verify.php
 // https://github.com/alturismo/unraid-cache-mover scripts/cache_mover3 (Cache Cleaner), cache_mover1 and cache_mover2
 {who:"^plugin:cache-mover$",when:"/cache-mover/scripts/cache_mover3",say:"Cache Mover was looking for copies on the pool that are old enough to be removed. For that it compares the sizes of folders with those on the array."},
 {who:"^plugin:cache-mover$",when:"(^|/)rsync ",say:"Cache Mover was copying a file that is being used, or its folder, from the array to a pool. It does this by itself when a file stays open for some time."},
 {who:"^plugin:cache-mover$",when:"(^|/)find /mnt/disk",say:"Cache Mover was looking on all array disks for a film or episode that is being played, to copy it to a pool."},
 // https://github.com/alturismo/unraid-simple-mover simple-mover.page, scripts/simple_mover.sh, simple_mover_I.sh
 {who:"^plugin:simple-mover$",when:"(^|/)rsync (.* )?--dry-run(\\s|$)",say:"Simple Mover was comparing a share on a pool with the array, without moving anything: it is set to a test run."},
 {who:"^plugin:simple-mover$",when:"(^|/)rsync ",say:"Simple Mover was moving files from a pool to the array."},
 // https://github.com/EideardVMR/unraid-easybackup src/job.php
 {who:"^plugin:easybackup$",when:"/easybackup/job\\.php cleanup",say:"Easy Backup was looking for old backups, and removing those that are due."},
 {who:"^plugin:easybackup$",when:"/easybackup/job\\.php backup",say:"Easy Backup was making a backup. A script, a schedule that somebody made, or a click on its page starts this."},
 // https://github.com/strike84/unraid-disk.space.management engine.php, run_handler.php, scripts/disk_space_management.sh
 {who:"^plugin:DiskSpaceManagement$",when:"(^|/)rsync ",say:"Disk Space Management was moving files from a disk that is nearly full to another one.",todo:"Settings > Disk Space Management: set \"Scheduler\" to \"Disabled\". Files are then no longer moved away from nearly full disks."},
 {who:"^plugin:DiskSpaceManagement$",when:"/disk_space_management\\.sh",say:"Disk Space Management was checking how full your disks are, and which folders it could move.",todo:"Settings > Disk Space Management: set \"Scheduler\" to \"Disabled\". Files are then no longer moved away from nearly full disks."},
 // https://github.com/rizowski/unraid-docker-folders scripts/run-schedule.php, run-schedules.php
 {who:"^plugin:unraid-docker-folders-modern$",when:"(^|/)tar -?czf ",say:"Docker Folders was packing the data of a container into a backup. It does this by a schedule that somebody made on its page."},
 // https://github.com/jamesfreeman959/unraid-duc DiskUsageSettings.page, scripts/duc-index, scripts/apply-settings, include/api.php
 {who:"^plugin:duc$",when:"/duc-index cron",say:"Disk Usage was adding up the sizes of files and folders, as it does at the time set for it. For that it has to wake the disks.",todo:"Settings > Disk Usage > Settings: set \"Schedule\" to \"Disabled (manual only)\". The sizes shown are then those of the last time somebody started it."},
 {who:"^plugin:duc$",when:"/duc-index manual",say:"Disk Usage was adding up the sizes of files and folders, because somebody started it on its page."},
 // https://github.com/Mainfrezzer/unraid-scrubber event/started
 {who:"^plugin:scrubber$",say:"BTRFS Scrubber was checking a pool for damage, because the server was not shut down properly the last time. It does this by itself when the array starts."},
 // https://github.com/alexphillips-dev/Appdata-Cleanup-Plus scripts/scheduled-purge.php, include/helpers.php (/etc/cron.daily)
 {who:"^plugin:appdata\\.cleanup\\.plus$",when:"/scripts/scheduled-purge\\.php",say:"Appdata Cleanup Plus was looking whether folders that were set aside are due to be deleted. It does this once a day."},
 // https://github.com/chodeus/ZFS-Master-NG scripts/alerts.php, schedule.php, replicate.php, replica-serve.php, rewrite.php, ZFSMasterSettings.page
 {who:"^plugin:zfs\\.master$",when:"/zfs\\.master/scripts/alerts\\.php",say:"ZFS Master was checking the health of your ZFS pools, as it does at the time set for it. It did not read your files.",todo:"Settings > ZFS Master NG: set \"Pool Health Alerts\" to \"Off\". ZFS Master then no longer warns you about a pool with a problem.",ask:1},
 {who:"^plugin:zfs\\.master$",when:"/zfs\\.master/scripts/schedule\\.php (now|called) ",say:"ZFS Master was making or removing snapshots, or copying them. Somebody or a script started one of its schedules."},
 {who:"^plugin:zfs\\.master$",when:"/zfs\\.master/scripts/schedule\\.php",say:"ZFS Master was making or removing snapshots, or copying them, by a schedule that somebody made on its page."},
 {who:"^plugin:zfs\\.master$",when:"/zfs\\.master/scripts/replicate\\.php",say:"ZFS Master was copying a ZFS dataset to another place. Somebody or one of its schedules started this."},
 {who:"^plugin:zfs\\.master$",when:"/zfs\\.master/scripts/replica-serve\\.php",say:"Another server was sending a copy of its ZFS data to this one, or looking up which copies are here."},
 {when:"/zfs\\.master/scripts/zfs_dataset_(create_snapshot|destroy|destroy_snapshot|promote|rename_snapshot)\\.lua",say:"Somebody made, removed or changed a ZFS snapshot or dataset on the page of ZFS Master."},
 {who:"^plugin:zfs\\.master$",when:"/zfs\\.master/scripts/rewrite\\.php",say:"ZFS Master was writing the files of a dataset or folder again, so that changed settings also apply to old files. Somebody starts this by hand."},
 // https://github.com/desertwitch/SnapRAID-on-unRAID dwsnapSettings.page, /usr/bin/snapraid-cron, /usr/bin/snapraid-runner. No who: the cause is script:snapraid-cron or script:snapraid-runner.
 {when:"(^|/)snapraid (.* )?sync(\\s|$)",say:"SnapRAID was reading new and changed files and updating its parity with them. For that it needs all its disks."},
 {when:"(^|/)snapraid (.* )?scrub(\\s|$)",say:"SnapRAID was reading a part of your files and the parity, to check them for damage."},
 {when:"(^|/)snapraid (.* )?fix(\\s|$)",say:"SnapRAID was repairing or restoring files. Somebody starts this by hand."},
 {when:"(^|/)snapraid (.* )?check(\\s|$)",say:"SnapRAID was reading your files and the parity, to check them for damage. Nothing is changed."},
 {when:"(^|/)snapraid (.* )?touch(\\s|$)",say:"SnapRAID was changing the times of some files by less than a second, to recognise moved and copied files later."},
 {when:"(^|/)snapraid (.* )?diff(\\s|$)",say:"SnapRAID was looking through all folders for files that are new or changed."},
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?snapraid-cron(\\s|$)",say:"SnapRAID was doing its maintenance: it updates its parity and checks a part of your files."},
 // ncdu: a program for the terminal
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?ncdu(\\s|$)",say:"ncdu was adding up the sizes of all files in a folder. Somebody starts this by hand."},
 // https://rclone.org/commands; the plugin's /usr/sbin/rclone runs rcloneorig
 {when:"(^|/)rclone(orig)? (-\\S+ ([^-\\s]\\S* )?)*(sync|bisync|copy|copyto|move|moveto)(\\s|$)",say:"rclone was comparing two folders, usually one of yours and one in your cloud storage, to copy, move or delete what is different."},
 {when:"(^|/)rclone(orig)? (-\\S+ ([^-\\s]\\S* )?)*(check|cryptcheck|hashsum|md5sum|sha1sum)(\\s|$)",say:"rclone was checking whether files are the same or intact. For that it may read them completely. A script or somebody starts this."},
 {when:"(^|/)rclone(orig)? (-\\S+ ([^-\\s]\\S* )?)*(rcd|serve)(\\s|$)",say:"rclone was running its web page, making files available to others, or doing what another program told it to. Who used it is not known."},
 // https://github.com/unraid/cache_dirs scripts/cache_dirs, FolderCaching.page; https://github.com/dlandon/cache.dirs (same folder and script name)
 {who:"^plugin:dynamix\\.cache\\.dirs$",say:"Folder Caching reads the lists of files in your folders again and again, to keep them in memory. When a list is no longer there, it may have to be read from the disk.",todo:"Update the plugin first: before version 2026.12.27 it could wake sleeping disks without need on Unraid 7. If it still happens: Settings > Folder Caching: turn off \"Folder Caching\". Opening a folder can then wake a disk more often."},
 // https://github.com/dkaser/unraid-fileactivity scripts/rc.file.activity, FileActivitySettings.page, locales/en_US.json; inotifywait = the version before
 {when:"(^|/)fileactivity-watcher(\\s|$)",say:"File Activity notes which files other programs use. It does not go through your folders, so most likely another program used the disk at the same moment."},
 {who:"^plugin:file\\.activity$",when:"inotifywait",say:"File Activity was going through all folders, which it does once when it starts watching them."},
 // https://github.com/unraid/dynamix/blob/master/source/system-autofan/scripts/autofan
 {who:"^plugin:dynamix\\.system\\.autofan$",say:"Fan Auto Control asks the disks for their temperature to set the speed of a fan. It does not read your files, and current versions leave sleeping disks alone."},
 // https://github.com/olehj/disklocation pages/benchmark.php, pages/page_benchmark.php
 {when:"/disklocation/pages/benchmark\\.php auto",say:"Disk Location was measuring how fast the disks can be read. It does this by itself once a month.",todo:"On the page of Disk Location, tab Benchmark: untick \"Run monthly auto benchmark\". You can still start it there yourself."},
 {who:"^(plugin:disklocation|web:)",when:"(^|/)hdparm (--direct )?-t ",say:"Disk Location was measuring how fast the disks can be read, because somebody pressed \"Start benchmark\" on its page."},
 // https://github.com/olehj/disklocation pages/cronjob.php, pages/hddcheck.php
 {who:"^plugin:disklocation",when:"/cronjob\\.php start syslogread|(^|/)smartctl\\s+-x --json --quietmode=silent",say:"Disk Location asked a disk for its health. By itself it does that shortly after Unraid did the same, when the disk is normally awake already. Its button \"Check Seagate HDDs\" also wakes sleeping disks.",ask:1},
 {who:"^(plugin:disklocation|web:)",when:"(^|/)smartctl\\s+(.*)?-l farm",say:"Disk Location was asking every disk for its details, also the sleeping ones. It does this after a click on one of its buttons, and when the server has just started.",ask:1},
 {who:"^(plugin:disklocation|web:)",when:"(^|/)smartctl\\s+-x --json",say:"Disk Location was asking every disk for its details, also the sleeping ones. It does this after a click on one of its buttons, and when the server has just started.",ask:1},
 // https://github.com/olehj/disklocation pages/locate.php, scripts/smartlocate
 {when:"(^|/)smartlocate\\s",say:"Disk Location was making the light of a disk blink, because somebody pressed \"Locate\" on its page. For that it asks the disk something again and again until it is stopped.",ask:1},
 {who:"^plugin:disklocation",say:"Disk Location asks whether each disk is awake, and asks for its health only if it is. It does not read your files."},
 // https://github.com/unraid/unassigned.devices.preclear scripts/rc.diskinfo; not part of a preclear, its page starts it
 {who:"^(plugin:unassigned\\.devices|web:|program:|script:)",when:"/rc\\.diskinfo(\\s|$)|(^|/)smartctl --info --attributes ",say:"The Preclear plugin was looking up the details of the disks that are not in the array or a pool. It does this when the server starts, after a disk was plugged in or removed, and when its page is open.",ask:1},
 // https://github.com/Commifreak/unraid-appdata.backup scripts/verify.php, scripts/restore.php (both versions of the plugin)
 {when:"/appdata\\.backup[^/]*/scripts/verify\\.php",say:"Appdata Backup was reading a backup to check that it is not damaged. Somebody started this on its Restore tab."},
 {when:"/appdata\\.backup[^/]*/scripts/restore\\.php",say:"Appdata Backup was putting back data from a backup. Somebody started this on its Restore tab."},
 {who:"^plugin:appdata\\.backup\\.beta$",when:"(^|/)tar .*--diff",say:"Appdata Backup was reading a finished archive again, to check that it matches the original files.",todo:"Settings > Backup/Restore Appdata BETA: set \"Verify Backup?\" to \"No\". The backup then takes less time, but a damaged archive may go unnoticed."},
 // https://github.com/unraid/appdata.cleanup.ng include/helpers.php, CleanUpAppdata.page
 {who:"^(web:|plugin:appdata\\.cleanup)",when:"(^|/)du -sb ['\"]?/mnt/",say:"A page of Unraid was adding up the size of a folder. Plugins that look for leftover appdata folders do this when somebody opens their page."},
 // ZFS Buddy Backup, scripts/rc.buddybackup, deps/syncoid, deps/restrict_zfs, deps/sanoid
 {when:"/rc\\.buddybackup(\\.php)? restore_snapshot",say:"ZFS Buddy Backup was putting back data from a backup. Somebody started this."},
 {when:"/buddybackup/deps/restrict_zfs",say:"ZFS Buddy Backup on another server was connected to this one, to store its backup here or to look at it."},
 {when:"/rc\\.buddybackup(\\.php)? (send_backup|send_local_backup|create_snapshot_and_send)|/buddybackup/deps/syncoid",say:"ZFS Buddy Backup was copying your data to another server or another pool."},
 {who:"^plugin:buddybackup$",say:"ZFS Buddy Backup checks every minute whether it is time to make a snapshot or remove an old one. For that it reads the list of ZFS snapshots, and part of that list is on the disks.",ask:1},
 // https://github.com/jimsalterjrs/sanoid; the plugin itself sets no schedule
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?sanoid(\\s|$)",say:"Sanoid was making ZFS snapshots, removing old ones or checking them, normally by a schedule that somebody made."},
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?syncoid(\\s|$)",say:"Syncoid was copying ZFS data to another pool or server. A script, a schedule or somebody starts this."},
 // Checkmk agent, /usr/bin/check_mk_agent
 {who:"check_mk_agent",when:"(^|/)(zfs get|zpool (status|list)) ?",say:"Your Checkmk server asked this server how it is doing, which it does again and again. For that it looks up the state of your ZFS disks, and part of that is on the disks.",ask:1},
 // https://github.com/unraid/dynamix source/file-manager nchan/file_manager; its commands run on in the background, without the plugin above them
 {who:"^(program:|web:|plugin:dynamix)",when:"(^|/)rsync -ahPIX.*--out-format=%f --info=flist0,misc0,stats0,name1,progress2",say:"Files were being copied or moved in the file manager of Unraid's web interface. Somebody started this there."},
 {who:"^(program:|web:|plugin:dynamix)",when:"(^|/)find .* -name ['\"]?\\*['\"]? -print -delete",say:"Files were being deleted in the file manager of Unraid's web interface. Somebody started this there."},
 {when:"/nchan/file_manager(\\s|$)",say:"The file manager of Unraid's web interface was doing a job that somebody started, such as copying, moving, deleting or searching."},
 // the same plugin, include/Browse.php and include/Control.php; Browse.php is also part of Unraid
 {who:"^(web:|plugin:dynamix)",when:"(^|/)stat -L -c['\"]?%F\\|%U|(^|/)getfattr .*-n system\\.LOCATIONS|(^|/)rsync --stats -naI ",say:"Somebody opened a folder in the file browser of Unraid's web interface, or was about to copy or delete something there."},
 // https://github.com/ich777/unraid-lxc-plugin lxc_scripts/lxc-autobackup, lxc-autosnapshot, lxc-startup.sh, include/Container.php
 {when:"(^|/)lxc-autobackup\\s(.*\\s)?(-r|--restore)(\\s|$)",say:"The LXC plugin was putting back an LXC container from a backup. Somebody started this."},
 {when:"(^|/)lxc-autobackup\\s",say:"The LXC plugin was making a backup of an LXC container. Somebody started this, or a script that runs on a schedule."},
 {when:"(^|/)lxc-autosnapshot\\s",say:"The LXC plugin was making a snapshot of an LXC container. Somebody started this, or a script that runs on a schedule."},
 {when:"/lxc-startup\\.sh|(^|/)lxc-autostart(\\s|$)",say:"The LXC plugin was starting your LXC containers, which it does when the array starts."},
 {who:"^(web:|plugin:lxc$)",when:"(^|/)lxc-(ls|info|snapshot)(\\s|$)",say:"Somebody opened the LXC page of Unraid, or changed something there. It then looks up your LXC containers and their snapshots."},
 // Encrypted Drive Manager, scripts/manage_events.sh, luks_info_viewer.sh, luks_management.sh, luks_headers_backup.sh
 {who:"^plugin:encrypted-drive-manager$",say:"Encrypted Drive Manager was reading or changing the encryption details at the start of a disk. Somebody opened its page, or it was unlocking disks by itself at the start.",ask:1},
 // https://github.com/SimonFair/Snapshots include/snapping.php, include/lib.php
 {who:"^plugin:snapshots$",when:"/snapshots/include/snapping\\.php",say:"The Snapshots plugin was making or removing a snapshot, or copying one to another place."},
 {who:"^(web:|plugin:snapshots$)",when:"(^|/)btrfs (subvolume list\\s+-s?pu?[a-z]*R|property get )",say:"Somebody opened the page of the Snapshots plugin. It then looks for snapshots on every btrfs disk."},
 // SwapFile, scripts/rc.swapfile
 {who:"^(plugin:swapfile|script:rc\\.swapfile)$",say:"The SwapFile plugin was creating the swap file, or turning it on or off. It does this when the array starts or stops, or after a click on its page."},
 // RAM-Disk for Docker logs, event/starting; it puts these lines into Unraid's own scripts, so the cause is not the plugin
 {when:"(^|/)rsync -aH --delete --exclude=\\S*-json\\.log\\S* /var/lib/docker/containers/",say:"The plugin RAM-Disk for Docker logs was saving the settings of your containers from memory to the Docker storage. It does this every minute, because \"Force Integrity Sync\" is turned on."},
 {when:"(^|/)rsync -aH --delete .*/var/lib/docker/containers/? \\S*/containers(_backup)?/?(\\s|$)",say:"The plugin RAM-Disk for Docker logs was saving the logs of your containers from memory to the Docker storage. It does this again and again."},
 // https://github.com/ruaan-deysel/unraid-management-agent daemon/services/collectors/zfs.go, unraid-management-agent.page
 {who:"^plugin:unraid-management-agent$",when:"(^|/)(zfs|zpool) (list|get|status)",say:"Unraid Management Agent looks up the state of your ZFS pools and snapshots again and again, for Home Assistant or another app. Part of that is on the disks.",todo:"Settings > Unraid Management Agent: set the interval of \"ZFS Pools\" to \"Disabled\". Your app then no longer shows the ZFS pools.",ask:1},
 // U-Manager Files, README.md, u-manager-files.page (the program itself is not open source)
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?umfiles(\\s|$)",say:"U-Manager Files gives the U-Manager app and your browser access to your files. Usually somebody was looking at a folder or using a file there."},
 // https://github.com/oetiker/znapzend, started by unRAID6-ZnapZend.plg
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?znapzend([\\s:]|$)",say:"ZnapZend was making or removing ZFS snapshots, or copying them to another place. It does this by itself, as set in its backup plan."},
 // https://github.com/pkolaczk/fclones
 {when:"(^|/)fclones\\s+group(\\s|$)",say:"fclones was looking for duplicate files. For that it goes through whole folders and reads files that may be the same. Somebody started this, or a script."},
 {when:"(^|/)fclones\\s+(remove|link|dedupe|move)(\\s|$)",say:"fclones was removing, linking, merging or moving duplicate files. Somebody started this, or a script."},
 // https://www.gnu.org/software/ddrescue/, packed by the plugin ddrescue
 {when:"(^|/)ddrescue\\s",say:"ddrescue was copying a disk or a file, which is usually done to save data from a failing disk. Somebody starts this by hand, and it can take days."},
 // https://github.com/trapexit/mergerfs
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?mergerfs(\\s|$)",who:"^program:",say:"mergerfs shows several folders or disks as one. Some program used a file there; which one is not known."},
 // https://github.com/masterwishx/ca.mover.tuning (also the older one of hugenbd); share_mover = the "Move Now" button of a share.
 // No "who": both scripts call themselves "mover", and after a click the plugin is no longer seen as the cause.
 {when:"/ca\\.mover\\.tuning/share_mover",say:"Mover Tuning was moving the files of one share. Somebody started this with the button \"Move Now\" of that share."},
 {who:"^plugin:ca\\.mover\\.tuning$",when:"(^|/)rsync .*(--archive|-a)|/unraid/move(\\s|$)|(^|/)cp -a --remove-destination",say:"Mover Tuning was moving or copying files between the array and your pools."},
 {when:"/ca\\.mover\\.tuning/age_mover",say:"Mover Tuning was looking for files to move, or moving them. For shares that move from the array to a pool, it goes through their folders on every array disk, even when there is nothing to move."},
 // https://github.com/unraid/recycle.bin scripts/rc.recycle.bin, scripts/inotify.recycle.activity
 {who:"^plugin:recycle\\.bin$",when:"rc\\.recycle\\.bin cron",say:"Recycle Bin was removing deleted files that are older than the set number of days. It does this by itself.",todo:"Settings > Recycle Bin: set \"Remove Aged Files on Schedule\" to \"Weekly\". Deleted files then take up space a few days longer."},
 {who:"^plugin:recycle\\.bin$",when:"rc\\.recycle\\.bin (purge|empty|share)",say:"Recycle Bin was removing deleted files, because somebody clicked one of its buttons."},
 {who:"^(plugin:recycle\\.bin|script:inotify\\.recycle\\.activity)$",when:"/scripts/inotify\\.recycle\\.activity",say:"Recycle Bin was going through the folders with deleted files, to keep a log of what is deleted. It does this each time it starts, for example with the array.",todo:"Settings > Recycle Bin: set \"Log Deleted Files\" to \"No\". You then no longer see in the log which files were deleted."},
 {who:"^plugin:recycle\\.bin$",when:"rc\\.recycle\\.bin (start|restart|buttonstart|update|refresh)",say:"Recycle Bin was looking for its folders on all disks. It does this when it starts, and when somebody changes its settings or presses a button."},
 // https://github.com/unraid/dynamix source/file-integrity: scripts/watcher (find only when folders are excluded; inotifywait -d leaves its parents), scripts/corzation
 {when:"(^|/)inotifywait .*/var/run/hash\\.pipe\\.",say:"File Integrity was going through all folders of a disk, to notice new and changed files from then on. It does this when the array starts and when its settings are saved.",todo:"Settings > File Integrity > File Integrity Settings: set \"Automatically protect new and modified files\" to \"Disabled\". New and changed files then get no checksum until you start \"Build\" yourself."},
 {who:"^(plugin:dynamix\\.file\\.integrity|script:watcher|program:)",when:"(^|/)find /mnt/disk\\d+ -mindepth 1 -type d -printf",say:"File Integrity was going through all folders of a disk, to notice new and changed files from then on. It does this when the array starts and when its settings are saved.",todo:"Settings > File Integrity > File Integrity Settings: set \"Automatically protect new and modified files\" to \"Disabled\". New and changed files then get no checksum until you start \"Build\" yourself."},
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/scripts/corzation",say:"File Integrity was making checksum files for each folder, which somebody started on its page."},
 // https://github.com/olehj/disklocation (branch devel) disklocation-devel.plg, pages/benchmark.php, pages/cronjob.php
 // https://github.com/unraid/unassigned.devices scripts/rc.unassigned, scripts/get_ud_stats
 {when:"(^|\\s)/tmp/unassigned\\.devices/scripts/",say:"This is a script that Unassigned Devices runs when a disk is connected or removed. Somebody set it for that disk."},
 {when:"/rc\\.unassigned (mount|umount)(\\s|$)",say:"Unassigned Devices was connecting or disconnecting a disk or network share. It does this when the array starts or stops, when a disk is plugged in, or after a click on the Main tab."},
 {who:"^plugin:unassigned\\.devices$",when:"/get_ud_stats df_status",say:"Unassigned Devices was looking up how full its disks are. It does this while the Main tab is open."},
 // https://github.com/unraid/unassigned.devices include/fsck.php; runs inside the web server. Unraid's own checks come from plugin:dynamix.
 {who:"^web:",when:"(^|/)(xfs_repair -[ne]|btrfs scrub start|zpool scrub|fsck\\.\\w+)(\\s|$)",say:"Somebody started a check or repair of a disk on the Main tab."},
 // https://github.com/IkerSaint/ZFS-Master-Unraid nchan/zfs_master
 {who:"^plugin:zfs\\.master$",say:"ZFS Master reads the list of your ZFS datasets and snapshots again and again while the Main tab is open. Part of that list is on the disks, so they have to spin.",todo:"Settings > ZFS Master (or ZFS Master NG): set \"Refresh Interval\" to \"No refresh\". The list on the Main tab is then only updated when you press its refresh button or change something in it.",ask:1},
 // https://github.com/JTok/unraid.vmbackup : runscript.php copies its script to /tmp/vmbackup/scripts/<config>/user-script.sh, so the cause is "script:user-script.sh"
 {when:"/tmp/vmbackup/scripts/|/vmbackup/runscript\\.php run_backup",say:"VM Backup was making a backup of your virtual machines, removing old backups or repairing snapshots."},
 // https://github.com/sasa-fajkovic/unraid-rsync scripts/runner.php
 {who:"^plugin:unraid\\.rsync$",when:"/runner\\.php .*--trigger=schedule",say:"Unraid Rsync was copying new and changed files to another place. This is a job that runs by itself at a set time."},
 {who:"^plugin:unraid\\.rsync$",when:"/runner\\.php .*--trigger=manual",say:"Unraid Rsync was copying new and changed files to another place. Somebody started this job by hand."},
 // https://github.com/Teknicallity/easy-rsync scripts/rsync_backup.php: the same command for its schedule and its button
 {who:"^plugin:easy\\.rsync$",say:"Easy Rsync was copying new and changed files to your backup, or showing what it would copy."},
 // https://github.com/mstrhakr/compose_plugin scripts/backup_cron.sh, scripts/compose.sh, include/AutoUpdateRunner.php
 {who:"^plugin:compose\\.manager$",when:"/scripts/backup_cron\\.sh",say:"Compose Manager was making a backup of its project files. It does this by itself at a set time."},
 // https://github.com/Lazaros-Chalkidis/unraid-filesviewer include/filesviewer_worker.php; its timed script (filesviewer_recycle_cron.php) only looks at disks that are awake
 {who:"^plugin:filesviewer$",when:"/filesviewer_worker\\.php",say:"Files Viewer was doing a job on your files, for example copying, moving, searching or deleting. Somebody started this on its page."},
 // https://github.com/donimax/unraid-check-mk-agent : xinetd runs it when the Checkmk server asks; df, zfs get, zpool status
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?check_mk(_caching)?_agent(\\s|$)",say:"Your Checkmk server asked this server how it is doing, for example how full its disks are. It asks this again and again, and does not read your files."},
 // https://github.com/johnpwhite/unraid-plg-aicliagents src/scripts/storage/backup_home.sh, scripts/storage/*.sh, scripts/aicli-shell.sh
 {who:"^plugin:unraid-aicliagents$",when:"(^|/)rsync -a (--numeric-ids|--dry-run --checksum) ",say:"AI CLI Agents was making or checking a backup of the files of its agents, or putting one back."},
 {who:"^(plugin:unraid-aicliagents$|system:|unknown:|program:)",file:"/(home|agent)_[^/]+\\.sqsh$",say:"AI CLI Agents was using the files in which it keeps its agents and their data. They are on this disk.",todo:"Settings > AI CLI Agents > Configuration: at \"Where homes are stored\" and \"Where agents are stored\", press \"Change\", choose an SSD pool, then press \"Move storage here\"."},
 {who:"^plugin:unraid-aicliagents$",say:"AI CLI Agents runs AI helpers such as Claude Code on this server. One of them was working, or the plugin was looking after its own files."},
 // https://github.com/desertwitch/nwipe-unRAID : started in a terminal; it reads disk details with smartctl before anything is erased
 {when:"^(\\S*/)?((perl|python3?|bash|sh)\\s+(-\\S+\\s+)*)?(\\S*/)?nwipe(-bin)?(\\s|$)",say:"Somebody started nwipe, a program that can erase whole disks. At the start it only looks up the details of the disks.",ask:1},
 // https://github.com/unraid/recycle.bin
 {who:"^plugin:recycle\\.bin$",when:"/recycle\\.bin/scripts/get_trashsizes|(^|/)du -sc /mnt/RecycleBin/",say:"Recycle Bin was adding up the size of the deleted files. It does this every few minutes, or, if that is turned off, when its page is opened or files are removed.",todo:"Settings > Recycle Bin: set \"Update Recycle Bin Size in Background\" to \"No\". Opening the Recycle Bin page can then wake the disks instead."},
 // https://github.com/unraid/fix.common.problems
 {who:"^plugin:fix\\.common\\.problems$",when:"/scripts/extendedTest\\.php",say:"Fix Common Problems was running its Extended Test, which looks at every file and folder in your shares. Somebody starts this by hand."},
 {who:"^plugin:fix\\.common\\.problems$",file:"(^|/)\\d+\\.tmp~?$",say:"Fix Common Problems was testing whether each disk can be written to, with a small file that it deletes again.",todo:"Settings > Fix Common Problems: set \"Avoid spinning up disks for tests\" to \"Skip tests on spun down disks\"."},
 // https://github.com/unraid/dynamix/tree/master/source/file-integrity
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/(integrity-check\\.sh|scripts/bunker -Vqj)",say:"File Integrity was doing its scheduled check: it reads all protected files of a disk and compares them with their checksums.",todo:"Settings > File Integrity > File Integrity Settings: change \"Disk verification schedule\". Damaged files are found later when it runs less often."},
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/scripts/(watcher|bunker -(aq1|Aq1|Vq1))",say:"File Integrity was reading a new or changed file completely to calculate its checksum. It does this for each file that is written, also by the mover.",todo:"Settings > File Integrity > File Integrity Settings: set \"Automatically protect new and modified files\" to \"Disabled\". New and changed files then get no checksum until you start \"Build\" yourself."},
 {who:"^plugin:dynamix\\.file\\.integrity$",when:"/dynamix\\.file\\.integrity/scripts/bunker -[aeCiR]qx",say:"File Integrity was doing a job that somebody started on its page, for example Build or Export."},
 // https://github.com/unraid/dynamix/blob/master/source/cache-dirs/scripts/cache_dirs
 // https://github.com/masterwishx/ca.mover.tuning
 // https://github.com/Commifreak/unraid-appdata.backup
 {who:"^plugin:appdata\\.backup",when:"(^|/)tar .*--diff",say:"Appdata Backup was reading a finished archive again, to check that it matches the original files.",todo:"Settings > Backup/Restore Appdata: set \"Verify Backup?\" to \"No\". The backup then takes less time, but a damaged archive may go unnoticed."},
 {who:"^plugin:appdata\\.backup",when:"(^|/)tar .*-c(\\s|$)",say:"Appdata Backup was packing the data of a container into an archive."},
 // https://github.com/unraid/dynamix/blob/master/source/system-autofan/scripts/autofan
 // https://github.com/olehj/disklocation
 // https://github.com/unraid/unassigned.devices
 {who:"^plugin:unassigned\\.devices\\.preclear$",say:"The Preclear plugin was testing a disk or writing zeros to all of it. Somebody starts this by hand, and it can take days."},
 // https://github.com/dlandon/file.activity
 // https://github.com/IkerSaint/ZFS-Master-Unraid
 // https://github.com/unraid/api; the disk list comes from https://github.com/sebhildebrandt/systeminformation (lib/filesystem.js)
 // https://github.com/unraid/api/pull/2091 (temperatures), issues/2018 (the list of disks, still open)
 {who:"^plugin:unraid-api$",when:"(^|/)smartctl (-a -j|-H) ",say:"Another app or device, for example the Unraid integration of Home Assistant or a dashboard, asked Unraid for its list of disks. Unraid then checks the health of every disk, which can wake sleeping ones.",todo:"Update to Unraid 7.4.0 or later: before that, asking for temperatures had the same effect. If it still happens, let that app or device ask less often, or turn it off.",ask:1},
 {who:"^plugin:unraid-api$",say:"The part of Unraid that answers apps and dashboards, such as the Unraid integration of Home Assistant.",ask:1},
 // https://github.com/kubedzero/unraid-snmp
 {who:"^plugin:snmp$",when:"(^|/)smartctl\\s+-A /dev/",say:"Another computer or a monitoring program asked this server for the temperature of its disks. The plugin then asked each disk, which can wake it.",todo:"Settings > SNMP: set \"Enable Unsafe Temperature Checking\" to \"No\". Disks that always say they are asleep then show no temperature.",ask:1},
 // https://github.com/ich777/unraid-prometheus_smartctl_exporter
 {who:"^plugin:prometheus_smartctl_exporter$",say:"It asks your disks about their health again and again, for a dashboard such as Grafana. It does not read your files, and it leaves sleeping disks alone."},
 // https://github.com/unraid/webgui/blob/master/emhttp/plugins/dynamix/scripts/monitor
 {who:"^plugin:dynamix$",when:"(^|/)btrfs filesystem show [0-9a-f]{8}-",say:"Unraid was checking whether a btrfs pool is complete. If it cannot find the pool, it looks for it on all disks.",ask:1},
 {who:"^(plugin:dynamix$|web:)",when:"/(btrfs_scrub|zfs_scrub|btrfs_balance|btrfs_check)\\s+status(\\s|$)",say:"Unraid was asking how far a check of a disk or pool is. It does this when somebody opens the page of that disk."},
 {who:"^plugin:dynamix$",when:"(^|/)btrfs scrub start|/btrfs_scrub(\\s|$)",say:"Unraid was checking a btrfs disk or pool for damage (scrub)."},
 {who:"^(script:|program:)",when:"(^|/)btrfs scrub start|/btrfs_scrub(\\s|$)",say:"A btrfs disk or pool was being checked for damage (scrub)."},
 {who:"^plugin:dynamix$",when:"(^|/)zpool scrub |/zfs_scrub(\\s|$)",say:"Unraid was checking a ZFS disk or pool for damage (scrub)."},
 {who:"^plugin:dynamix$",when:"(^|/)btrfs balance start|/btrfs_balance(\\s|$)",say:"Unraid was rearranging the data of a btrfs disk or pool."},
 // https://forums.unraid.net/topic/77621-every-minute-disk-activity-on-array-prevents-sleep-state/
 {who:"^(system:|unknown:|program:)",file:"/system/(docker/docker(-xfs)?\\.img|libvirt/libvirt\\.img)$",say:"Unraid was using the file in which it keeps your containers, or the settings of your virtual machines. It is on this disk, so the disk is used again and again.",todo:"Move the share system to an SSD pool, if there is room. Make a backup first: parity does not protect files on a pool. On the Shares tab, choose the pool as primary storage, the array as secondary storage and a mover action from the array to the pool. Turn off Docker and the VM manager in Settings, start the mover on the Main tab, and turn them on again when it has finished."},
 // https://github.com/hernandito/unCommander
 {who:"^plugin:uncommander$",when:"/uncommander/scripts/(purge-trash|daily)",say:"unCommander was looking for old files in its trash folders. It looks at all shares and disks, also when its trash is turned off."},
 // https://github.com/unraid/webgui/blob/master/emhttp/plugins/dynamix/SyslogSettings.page
 {who:"^program:.*rsyslogd",file:"(^|/)syslog-[^/]+\\.log(\\.\\d+)?$",say:"Unraid was saving log messages, its own or those of other devices, to a file in one of your shares. That happens again with each new message.",todo:"Settings > Syslog Server: set \"Local syslog folder\" to a share that is only on an SSD pool. Or set \"Local syslog server\" to Disabled: Unraid then no longer collects these logs."},
 // https://forums.unraid.net/topic/145886-opening-dashboard-vms-pages-causing-array-disks-to-spin-up-if-you-have-stopped-vms/
 {who:"^(web:|program:.*(libvirtd|qemu-img)|plugin:dynamix\\.vm\\.manager$)",look:1,file:"\\.iso$",say:"Unraid was looking up an installation file (ISO), normally one that belongs to a virtual machine. It does this when somebody opens the Dashboard or the VMs page, even if the virtual machine is off.",todo:"If the virtual machine no longer needs it, edit the machine and remove the ISO. It is normally only needed to install the system."},
 {who:"^(web:|program:.*(libvirtd|qemu-img)|plugin:dynamix\\.vm\\.manager$)",look:1,file:"(^|/)vdisk\\d+\\.(img|qcow2)$",say:"Unraid was looking up a file that belongs to a virtual machine. It does this when somebody opens the Dashboard or the VMs page, even if the virtual machine is off."},
 // what other computers do on a share
 {who:"^program:smbd$",file:"(^|/)FileHistory/|/Configuration/(Config|Catalog)[12]\\.(xml|edb)$",say:"A Windows computer was using its backup (File History) on this share, normally to save new files. It also looks at the older files of the backup, even when new ones go to an SSD pool.",todo:"On that computer: Control Panel > File History > Advanced settings: choose a longer time for \"Save copies of files\". You can then lose more work when something goes wrong."},
 {who:"^program:smbd$",file:"\\.(sparsebundle|backupbundle)(/|$)",say:"A Mac was most likely using its Time Machine backup on this share. It can also do this between two backups.",todo:"On the Mac: System Settings > General > Time Machine > Options: choose a longer \"Back up frequency\". You can then lose more work when something goes wrong."},
 // https://support.apple.com/en-us/102064
 {who:"^program:smbd$",file:"(^|/)\\.DS_Store$",say:"A Mac was showing a folder of this share. It keeps its own small file in each folder, with the way the folder is shown."},
 {who:"^program:smbd$",file:"(^|/)(desktop\\.ini|thumbs\\.db)$",say:"A Windows computer was showing a folder of this share. Windows looks for its own small helper files in each folder it shows."},
 // programs that say more by their arguments; https://restic.readthedocs.io, https://borgbackup.readthedocs.io, https://rclone.org/commands/rclone_mount/
 {when:"(^|/)smartctl --info --health --attributes --tolerance=verypermissive -n ",say:"Telegraf was asking your disks about their health and temperature, for a dashboard such as Grafana. It does not read your files.",todo:"In telegraf.conf, put a # before each line of the [[inputs.smart]] section, then restart it. Your dashboard then shows no disk health any more.",ask:1},
 {when:"(^|/)restic(_\\S*)? (-\\S+ ([^-\\s]\\S* )?)*check(\\s|$)",say:"restic was checking your backups for damage."},
 {when:"(^|/)restic(_\\S*)? (-\\S+ ([^-\\s]\\S* )?)*(prune|forget)(\\s|$)",say:"restic was removing old backups, or clearing up the space they used."},
 {when:"(^|/)restic(_\\S*)? (-\\S+ ([^-\\s]\\S* )?)*backup(\\s|$)",say:"restic was making a backup."},
 {when:"(^|/)borg (-\\S+ ([^-\\s]\\S* )?)*check(\\s|$)",say:"Borg was checking your backups for damage. For that it reads them."},
 {when:"(^|/)borg (-\\S+ ([^-\\s]\\S* )?)*(prune|compact)(\\s|$)",say:"Borg was removing old backups, or clearing up the space they used."},
 {when:"(^|/)borg (-\\S+ ([^-\\s]\\S* )?)*create(\\s|$)",say:"Borg was making a backup."},
 {when:"(^|/)rclone(orig)? (?=.*--cache-dir[= ]/mnt/(user0?|disk\\d+)/)(.* )?mount(\\s|$)",say:"rclone shows your cloud storage as a folder, and can keep copies of the files in its cache folder, which is in one of your shares.",todo:"Set the cache folder of rclone (--cache-dir; in the rclone_mount script: RcloneCacheShare) to a folder on an SSD pool, if it is not on one already: wait until all uploads are done, unmount, change it and mount again."},
 {when:"(^|/)rclone(orig)? (.* )?mount(\\s|$)",say:"rclone was showing your cloud storage as a folder."},
];
