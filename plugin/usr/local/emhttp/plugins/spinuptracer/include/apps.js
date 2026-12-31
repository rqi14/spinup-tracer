/* Common apps: how to know them, what their commands mean, and which of their settings lets the disks sleep.
 * Checked on 2026-12-31 against the source or the documentation of each app (links below). Used by words.js.
 *   app, ctr = name of the container or image, prog = command line or program name of the app itself
 *   is = what it was doing, when a command matches "when"; the first one counts. todo = the setting that changes just this; most have none
 *   play = somebody was using it; unclear = the record cannot tell, and "say" says so */
window.SpinupApps=[
 // https://support.plex.tv/articles/200289526-library/
 // https://support.plex.tv/articles/201553286-scheduled-tasks/
 // https://support.plex.tv/articles/201242707-plex-media-scanner-via-command-line/
 // https://forums.plex.tv/t/errors-detecting-credits/935640
 {app:"Plex",ctr:"(^|[^a-z0-9])(plex([-_. ]?(media[-_. ]?server|server|pass|ms|docker|[0-9]))*|pms([-_. ]?docker)?)$",prog:"Plex Media Serv|Plex Media Scan|Plex Transcoder|Plex Tuner Serv|^PMS ",
  is:[
   {when:"Plex Media Scanner.* --server-action \\S*(credits|voiceActivity|addetect|intro)|PlexCreditsDetection",say:"Plex was examining a video to find its intro, credits, ads or speech. This runs in the background, not because somebody was watching.",todo:"Settings > Server > Library: set \"Generate intro video markers\", \"Generate credits video markers\" and \"Generate ad video markers\" to \"never\" or \"as a scheduled task\". With \"never\" you lose the skip buttons for new videos."},
   {when:"Plex Media Scanner.* --analyze-deeply(\\s|$)",say:"Plex was reading a whole file to measure its bitrate, a nightly maintenance job.",todo:"Settings > Server > Scheduled Tasks: turn off \"Perform extensive media analysis during maintenance\". Plex then judges less exactly how much bandwidth a video needs."},
   {when:"Plex Media Scanner.* (--generate|-g|--index|-b|--chapter-thumbs-only)(\\s|$)",say:"Plex was making preview pictures from your videos. This runs in the background, not because somebody was watching.",todo:"Settings > Server > Library: set \"Generate video preview thumbnails\" and \"Generate chapter thumbnails\" to \"never\". New videos then have no pictures when you jump forward or choose a chapter."},
   {when:"Plex Media Scanner.* (--analyze|-a)(\\s|$)",say:"Plex was examining a media file (length, codec, pictures). This is background work, not someone watching."},
   {when:"Plex Media Scanner.* (--scan|-s|--refresh|-r)(\\s|$)",say:"Plex was looking through your library folders for new or changed files.",todo:"Settings > Server > Library: turn off \"Scan my library periodically\" or choose a longer \"Library scan interval\"; night jobs run at the \"Schedule Time\" under Settings > Server > Scheduled Tasks (default 3am to 6am). With fewer scans, new files appear in Plex later."},
   {when:"Plex Media Scan",say:"Plex was scanning or analysing your library in the background. This program is not used to play anything."},
   {when:"Plex Transcoder.* (-segment_list|-manifest_name|-f ssegment|-f dash)(\\s|$)",say:"Plex was converting a video or song while someone was playing it.",play:1},
   {when:"Plex Transcoder",say:"Plex was converting a file: usually for someone watching, but Plex uses the same program for some background analysis. The record does not show which.",unclear:1},
   {when:"Plex Media Serv|^PMS ",say:"The Plex server itself was reading: often someone watching without conversion (Direct Play), but the record cannot prove it.",unclear:1},
  ]},
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.MediaEncoding/Encoder/MediaEncoder.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.Controller/MediaEncoding/EncodingHelper.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/Emby.Server.Implementations/ConfigurationOptions.cs
 // https://github.com/jellyfin/jellyfin/blob/v12.4/MediaBrowser.MediaEncoding/Subtitles/SubtitleEncoder.cs
 {app:"Jellyfin",ctr:"(^|[^a-z0-9])(jellyfin)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)jellyfin(-ffmpeg/ff(mpeg|probe))?(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg -loglevel error ",say:"Jellyfin was making the small preview pictures you see when you move along the time bar (trickplay). This runs in the background, not because somebody was watching.",todo:"Dashboard > Libraries > Manage library: turn off \"Enable trickplay image extraction\"; the task \"Generate Trickplay Images\" (daily at 3:00 by default) then skips that library. You lose the preview pictures for new videos."},
   {when:"-threads \\d+ -v quiet -vframes 1",say:"Jellyfin was taking a still picture out of a video, for a chapter or as its cover. This runs in the background, not because somebody was watching.",todo:"Dashboard > Libraries > Manage library: turn off \"Enable chapter image extraction\"; the task \"Extract Chapter Images\" (daily at 2:00 by default) then skips that library. You lose the chapter pictures for new videos."},
   {when:"(^|/)ffmpeg -hide_banner (-threads \\d+ )?-loglevel ",say:"The Intro Skipper add-on of Jellyfin was examining a video to find its intro and credits. This runs in the background, not because somebody was watching.",todo:"Dashboard > Scheduled Tasks > \"Detect and Analyze Media Segments\": change its time (default midnight) or delete its schedule. Without it, new episodes get no skip button."},
   {when:"-af ebur128|(^|/)ffmpeg -hide_banner (-f concat -safe 0 )?-i ",say:"Jellyfin was measuring how loud your music is. This runs in the background, not because somebody was listening.",todo:"Dashboard > Libraries > Manage library: turn off \"Enable LUFS scan\" for the music library; the task \"Audio Normalization\" (every 24 hours by default) then skips it. New songs are no longer played at an even volume."},
   {when:"(^|/)ffmpeg (-nostdin -y -i |-dump_attachment)",say:"Jellyfin was pulling subtitles or fonts out of a video. This often happens when someone starts it, but an add-on can do it too.",unclear:1},
   {when:"ffprobe -fflags \\+genpts -v error -skip_frame nokey",say:"Jellyfin was indexing a video so that it can be cut into pieces for playing. Either someone started it or the task \"Keyframe Extractor\" ran.",unclear:1},
   {when:"(^|/)ffmpeg -analyzeduration \\S+ -probesize ",say:"Jellyfin was converting a video or song for someone who was playing it.",play:1},
   {when:"ffprobe(\\s|$)",say:"Jellyfin was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Jellyfin was working on a video, but the recorded part of the command does not show whether someone was watching.",unclear:1},
   {when:"(^|/)jellyfin(\\s|$)",say:"Jellyfin itself was reading: someone watching without conversion, or a library scan. The record does not show which.",unclear:1},
  ]},
 // https://emby.media/support/articles/Scheduled-Tasks.html
 // https://emby.media/support/articles/Intro-Skip.html
 // https://emby.media/community/topic/111254-thumbnail-extraction-bif-generated-for-movies-fails-for-tv-shows/
 // https://emby.media/community/topic/129502-4k-hevc-files-not-playing-since-upgrade-to-48/
 {app:"Emby",ctr:"(^|[^a-z0-9])(emby)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)EmbyServer(\\s|$|\\.dll)|/opt/emby-server/",
  is:[
   {when:"-print_graphs_file |ffmpeg-(transcode|remux|directstream)-",say:"Emby was converting a video for someone who was playing it.",play:1},
   {when:" -skip_interval \\d",say:"Emby was making the preview pictures you see when you jump through a video. This runs in the background, not because somebody was watching."},
   {when:" -skip_list \\d",say:"Emby was taking still pictures out of a video, for chapters or as its cover. This runs in the background, not because somebody was watching."},
   {when:"(^|/)ffprobe(\\s|$)",say:"Emby was reading the details of a file, normally because it is new or changed."},
   {when:"(^|/)ff(mpeg|detect)(\\s|$)",say:"Emby was working on a video, but the record does not show whether someone was watching.",unclear:1},
   {when:"EmbyServer",say:"Emby itself was reading: someone watching without conversion, or a library scan. The record does not show which.",unclear:1},
  ]},
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Sonarr/Sonarr/blob/v4.0.20.3014/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Sonarr",ctr:"(^|[^a-z0-9])(sonarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Sonarr(\\s|$)",
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Sonarr was opening a video file to read its resolution, length and codec, usually because the file is new or changed.",todo:"Settings > Media Management, click Show Advanced, then under File Management turn off \"Analyse video files\". Sonarr then no longer knows the resolution and codec of new files."},
   {when:"(^|/)Sonarr(\\s|$)",say:"Sonarr was working itself: checking your series folders, bringing in a finished download, or saving its own data. The record does not show which.",unclear:1},
  ]},
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Radarr/Radarr/blob/v7.1.2.11103/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Radarr",ctr:"(^|[^a-z0-9])(radarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Radarr(\\s|$)",
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Radarr was opening a video file to read its resolution, length and codec, usually because the file is new or changed.",todo:"Settings > Media Management, click Show Advanced, then under File Management turn off \"Analyze video files\". Radarr then no longer knows the resolution and codec of new files."},
   {when:"(^|/)Radarr(\\s|$)",say:"Radarr was working itself: checking your movie folders, bringing in a finished download, or saving its own data. The record does not show which.",unclear:1},
  ]},
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Localization/Core/en.json
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Jobs/TaskManager.cs
 // https://github.com/Lidarr/Lidarr/blob/v3.1.6.5079/src/NzbDrone.Core/Configuration/ConfigService.cs
 {app:"Lidarr",ctr:"(^|[^a-z0-9])(lidarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|4k|uhd|hd|anime|tv|movies|develop|nightly))*$",prog:"(^|/)Lidarr(\\s|$)",
  is:[
   {when:"(^|/)fpcalc(\\s|$)",say:"Lidarr was listening to a part of a music file to recognise the song.",todo:"Settings > Media Management, click Show Advanced, then set \"Allow Fingerprinting\" to \"Never\" (default: For new imports only). Lidarr then recognises badly named songs less well."},
   {when:"(^|/)Lidarr(\\s|$)",say:"Lidarr was working itself: checking your music folders, bringing in a finished download, or saving its own data. The record does not show which.",unclear:1},
  ]},
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/frontend/src/pages/Settings/Scheduler/index.tsx
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/frontend/src/Router/index.tsx
 // https://github.com/morpheus65535/bazarr/blob/v1.6.3/bazarr/app/config.py
 {app:"Bazarr",ctr:"(^|[^a-z0-9])(bazarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"/bazarr(/bin)?/(bazarr/)?(bazarr|main)\\.py",
  is:[
   {when:"(^|/)(ffprobe|mediainfo)(\\s|$)",say:"Bazarr was looking inside a video for the subtitles it already contains.",todo:"Settings > Application > Scheduler, section Disk Indexing: set \"Update All Episode Subtitles from Disk\" and \"Update All Movie Subtitles from Disk\" to Weekly or Manually (default: daily at 4:00), and keep \"Use cached embedded subtitles parser results\" on. Subtitle files you add by hand are then noticed later."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Bazarr was reading a video to take out subtitles or to adjust their timing. The record does not show which.",unclear:1},
   {when:"bazarr",say:"Bazarr was working itself: looking for subtitle files next to your videos, or saving its own data.",unclear:1},
  ]},
 // https://github.com/Prowlarr/Prowlarr/blob/v3.2.1.5871/README.md
 // https://github.com/Prowlarr/Prowlarr/blob/v3.2.1.5871/src/NzbDrone.Core/Jobs/TaskManager.cs
 {app:"Prowlarr",ctr:"(^|[^a-z0-9])(prowlarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Prowlarr(\\s|$)",
  is:[
   {when:"(^|/)Prowlarr(\\s|$)",say:"Prowlarr only manages search sites and has no media folders, so this was its own database, log or backup.",todo:"No setting in Prowlarr helps. Keep its appdata folder on an SSD pool instead of the array; you lose no function."},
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
   {when:"^immich(-api)?(\\s|$)",say:"Immich itself was reading: someone looking at photos, the nightly check of your files (3:00 by default), or the scan of external libraries (midnight by default). The time is a hint, not proof.",unclear:1},
  ]},
 // https://github.com/nextcloud/documentation/blob/stable35/admin_manual/configuration_server/background_jobs_configuration.rst
 // https://github.com/nextcloud/previewgenerator/blob/master/README.md
 {app:"Nextcloud",ctr:"(^|[^a-z0-9])(nextcloud)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|aio|fpm|apache|cron))*$",prog:"/nextcloud/(cron\\.php|occ)",
  is:[
   {when:"occ preview:",say:"Nextcloud was making preview pictures of your files, started by a schedule."},
   {when:"occ files:scan",say:"Nextcloud was looking through its folders for changed files, started by a schedule or by hand."},
   {when:"cron\\.php",say:"Nextcloud was doing its regular background work, normally every 5 minutes.",todo:"Do not turn the background job off. This means editing a text file: set \"maintenance_window_start\" in config/config.php to an hour (in UTC) when the disks are awake: heavy daily jobs then only run in the 4 hours after it, so clean-ups may happen later."},
   {when:"(^|/)(apache2|httpd|php-fpm|php)(\\s|$|:)",say:"Someone was using Nextcloud, or a phone or computer was syncing with it. The record does not show which.",unclear:1},
  ]},
 // https://github.com/qbittorrent/qBittorrent/blob/release-5.3.2/src/webui/www/private/views/preferences.html
 {app:"qBittorrent",ctr:"(^|[^a-z0-9])(qbittorrent|qbit)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|nox|official))*$",prog:"(^|/)qbittorrent(-nox)?(\\s|$)",
  is:[
   {when:"(^|/)qbittorrent(-nox)?(\\s|$)",say:"qBittorrent was sharing files with other people, downloading, or checking a finished download. Reading usually means sharing, writing means downloading.",unclear:1},
  ]},
 // https://github.com/transmission/transmission/blob/4.1.5/web/src/prefs-dialog.js
 // https://github.com/transmission/transmission/blob/4.1.5/web/src/overflow-menu.js
 {app:"Transmission",ctr:"(^|[^a-z0-9])(transmission)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|openvpn))*$",prog:"(^|/)transmission-daemon(\\s|$)|^transmission-da",
  is:[
   {when:"transmission-da",say:"Transmission was sharing files with other people, downloading, or checking a download. Reading usually means sharing, writing means downloading.",unclear:1},
  ]},
 // https://github.com/deluge-torrent/deluge/blob/deluge-2.2.0/deluge/ui/web/js/deluge-all/preferences/QueuePage.js
 {app:"Deluge",ctr:"(^|[^a-z0-9])(deluge)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)deluged(\\s|$)",
  is:[
   {when:"(^|/)deluged(\\s|$)",say:"Deluge was sharing files with other people, downloading, or checking a download. Reading usually means sharing, writing means downloading.",unclear:1},
  ]},
 // https://github.com/sabnzbd/sabnzbd/blob/5.2.1/sabnzbd/skintext.py
 // https://github.com/sabnzbd/sabnzbd/blob/5.2.1/sabnzbd/constants.py
 {app:"SABnzbd",ctr:"(^|[^a-z0-9])(sabnzbd|sab)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"SABnzbd(\\.py)?",
  is:[
   {when:"(^|/)(unrar|7zz?|par2)(\\s|$)",say:"SABnzbd was repairing or unpacking a finished download.",todo:"Config > Folders: put \"Temporary Download Folder\" on an SSD, and if \"Watched Folder\" is on a hard disk, raise \"Watched Folder Scan Speed\" (default: every 5 seconds). Files you drop into the watched folder then start later."},
   {when:"SABnzbd",say:"SABnzbd was downloading, or moving a finished download to its folder.",unclear:1},
  ]},
 // https://github.com/nzbgetcom/nzbget/blob/v26.3/nzbget.conf
 {app:"NZBGet",ctr:"(^|[^a-z0-9])(nzbget)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)nzbget(\\s|$)",
  is:[
   {when:"(^|/)(unrar|7zz?)(\\s|$)",say:"NZBGet was unpacking a finished download.",todo:"Settings > Paths: put \"InterDir\" on an SSD, and if \"NzbDir\" is on a hard disk, raise \"NzbDirInterval\" under Settings > Incoming NZBs (default: 5 seconds, 0 turns the check off). Files you drop into that folder then start later."},
   {when:"(^|/)nzbget(\\s|$)",say:"NZBGet was downloading, repairing or moving a download, or looking for new jobs in its incoming folder.",unclear:1},
  ]},
 // https://docs.syncthing.net/users/syncing.html
 // https://github.com/syncthing/syncthing/blob/v2.2.0/gui/default/syncthing/folder/editFolderModalView.html
 {app:"Syncthing",ctr:"(^|[^a-z0-9])(syncthing)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)syncthing(\\s|$)",
  is:[
   {when:"(^|/)syncthing(\\s|$)",say:"Syncthing was checking a folder for changes, which it does about every hour by default, or copying files to or from another device.",unclear:1},
  ]},
 // https://docs.tdarr.io/docs/library-setup/source-options/
 {app:"Tdarr",ctr:"(^|[^a-z0-9])(tdarr)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|node))*$",prog:"Tdarr_(Server|Node)",
  is:[
   {when:"(^|/)(ffprobe|mediainfo|exiftool)(\\s|$)",say:"Tdarr was reading the details of a video to decide whether it needs work.",todo:"In the library's Source tab: turn off \"Hourly Scan (Find new)\" and raise \"Folder watch scan interval\" (default 30 seconds). New files are then converted later."},
   {when:"(^|/)(ffmpeg|tdarr-ffmpeg|HandBrakeCLI)(\\s|$)",say:"Tdarr was converting a video or testing it for damage. This runs in the background, not because somebody was watching."},
   {when:"Tdarr_(Server|Node)",say:"Tdarr was looking through your library folders or moving a converted file.",unclear:1},
  ]},
 // https://github.com/Unmanic/unmanic-documentation/blob/master/docs/configuration/libraries/library_scanner.mdx
 // https://github.com/Unmanic/unmanic/blob/0.4.1/unmanic/config.py
 {app:"Unmanic",ctr:"(^|[^a-z0-9])(unmanic)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)unmanic(\\s|$)",
  is:[
   {when:"(^|/)ffprobe(\\s|$)",say:"Unmanic was reading the details of a video to decide whether it needs work.",todo:"Settings > Library: raise \"Library scan schedule in minutes\" (default 1440, once a day) or turn off \"Enable periodic library scans\". New files are then converted later, or only when you start a scan yourself."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Unmanic was converting a video. This runs in the background, not because somebody was watching."},
   {when:"(^|/)unmanic(\\s|$)",say:"Unmanic was looking through your library folders or moving a converted file.",unclear:1},
  ]},
 // https://docs.duplicati.com/getting-started/set-up-a-backup-in-the-ui
 // https://docs.duplicati.com/configuration-and-management/scheduling-and-running-backups-in-order
 {app:"Duplicati",ctr:"(^|[^a-z0-9])(duplicati)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)duplicati(-server|-cli)?(\\s|$)|^duplicati-serve",
  is:[
   {when:"duplicati",say:"Duplicati was working on a backup: looking for changed files, copying them, or checking or restoring a backup.",todo:"Edit the backup and go to the step \"Schedule\": choose a time when the disks are awake anyway, or fewer days. With fewer backups you can lose more recent changes if a disk fails."},
  ]},
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/docs/docs/configuration/record.md
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/frigate/record/record.py
 // https://github.com/blakeblackshear/frigate/blob/v0.18.4/frigate/record/maintainer.py
 {app:"Frigate",ctr:"(^|[^a-z0-9])(frigate)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)frigate[.:]|python3? .*-m frigate",
  is:[
   {when:"frigate\\.record|(^|/)ffmpeg -hide_banner -y -i ",say:"Frigate was saving camera recordings. It does this all the time while recording is on.",todo:"Settings > Global configuration > Recording: set \"Continuous retention > Retention days\" to 0 so that only motion or alerts are kept, or put the recordings on a disk that may always run. Video without any event is then not kept."},
   {when:"(^|/)ffmpeg(\\s|$)",say:"Frigate was receiving a camera picture or making a clip. The record does not show which.",unclear:1},
   {when:"frigate",say:"Frigate was saving, deleting or showing camera recordings. The record does not show which.",unclear:1},
  ]},
 // https://github.com/navidrome/website/blob/master/content/en/docs/usage/configuration/options.md
 // https://github.com/navidrome/navidrome/blob/v0.66.0/consts/consts.go
 {app:"Navidrome",ctr:"(^|[^a-z0-9])(navidrome)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)navidrome(\\s|$)",
  is:[
   {when:"(^|/)ffmpeg -ss \\S+ -i ",say:"Navidrome was converting a song for someone who was listening.",play:1},
   {when:" -map 0:v -map -0:V",say:"Navidrome was taking the cover picture out of a music file."},
   {when:"(^|/)(navidrome|ffmpeg|ffprobe)(\\s|$)",say:"Navidrome was playing a song without conversion or looking through your music folder. The record does not show which.",unclear:1},
  ]},
 // https://github.com/audiobookshelf/audiobookshelf-client-react/blob/HEAD/src/locales/en-us.json
 // https://github.com/advplyr/audiobookshelf/blob/v3.0.1/server/objects/Stream.js
 // https://github.com/advplyr/audiobookshelf/blob/v3.0.1/server/libs/nodeFfprobe/index.js
 {app:"Audiobookshelf",ctr:"(^|[^a-z0-9])(audiobookshelf|abs)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)audiobookshelf(/|\\s|$)",
  is:[
   {when:"(^|/)ffmpeg (.* )?(-seek_timestamp 1|-noaccurate_seek)(\\s|$)",say:"Audiobookshelf was converting a book or podcast for someone who was listening.",play:1},
   {when:"(^|/)ffprobe(\\s|$)",say:"Audiobookshelf was reading the details of an audio file, normally because it is new or changed."},
   {when:"(^|/)(ffmpeg|node)(\\s|$)",say:"Audiobookshelf was playing something, looking through your folders or changing a file. The record does not show which.",unclear:1},
  ]},
 // https://github.com/gotson/komga/blob/1.30.3/komga-webui/src/components/dialogs/LibraryEditDialog.vue
 // https://github.com/gotson/komga/blob/1.30.3/komga/src/main/kotlin/org/gotson/komga/domain/model/Library.kt
 {app:"Komga",ctr:"(^|[^a-z0-9])(komga)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"komga[^ ]*\\.jar|org\\.gotson\\.komga",
  is:[
   {when:"(^|/)java(\\s|$)|komga",say:"Komga was looking through your book folders or opening a book for a reader. The record does not show which.",unclear:1},
  ]},
 // https://github.com/Kareadita/Kavita/blob/v0.9.2/UI/Web/src/assets/langs/en.json
 // https://github.com/Kareadita/Kavita/blob/v0.9.2/Kavita.Database/Seed.cs
 {app:"Kavita",ctr:"(^|[^a-z0-9])(kavita)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)Kavita(\\s|$)",
  is:[
   {when:"(^|/)Kavita(\\s|$)",say:"Kavita was looking through your book folders or opening a book for a reader. The record does not show which.",unclear:1},
  ]},
 // https://docs.photoprism.app/getting-started/config-options/
 // https://github.com/photoprism/photoprism/blob/261223-0b3d1d45a/internal/config/flags.go
 {app:"PhotoPrism",ctr:"(^|[^a-z0-9])(photoprism)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)photoprism(\\s|$)",
  is:[
   {when:"(^|/)(photoprism|ffmpeg|exiftool|darktable-cli|rawtherapee-cli)(\\s|$)",say:"PhotoPrism was showing photos, taking in new ones, or doing its regular background work (every 15 minutes by default). The record does not show which.",unclear:1},
  ]},
 // https://docs.paperless-ngx.com/configuration/
 // https://github.com/paperless-ngx/paperless-ngx/blob/v3.6.3/src/documents/sanity_checker.py
 {app:"Paperless-ngx",ctr:"(^|[^a-z0-9])(paperless(-ngx)?)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|webserver|ngx))*$",prog:"--app paperless |manage\\.py document_consumer|paperless\\.asgi",
  is:[
   {when:"document_consumer",say:"Paperless was watching its inbox folder for new documents."},
   {when:"--app paperless ",say:"Paperless was doing background work: reading a new document, fetching mail, or its regular check of all documents. The record does not show which.",unclear:1},
   {when:"paperless|granian",say:"Someone was looking at documents in Paperless, or it was saving its own data.",unclear:1},
  ]},
 // https://github.com/AnalogJ/scrutiny/blob/v0.11.0/README.md
 // https://github.com/AnalogJ/scrutiny/blob/v0.11.0/rootfs/etc/cron.d/scrutiny
 {app:"Scrutiny",ctr:"(^|[^a-z0-9])(scrutiny)([-_. ]?(app|server|web|docker|main|vpn|[0-9]|omnibus|collector))*$",prog:"(^|/)scrutiny(-collector-metrics)?(\\s|$)|^scrutiny-collec",
  is:[
   {when:"(^|/)smartctl(\\s|$)|scrutiny-collec",say:"Scrutiny was asking your disks about their health, normally once a day at midnight. It does not read your files.",todo:"In the container settings, set COLLECTOR_CRON_SCHEDULE to an hour when the disks are awake anyway (default \"0 0 * * *\", midnight). You lose no function; keep its appdata folder on an SSD pool."},
   {when:"(^|/)(influxd|scrutiny)(\\s|$)",say:"Scrutiny was saving its own data. It does not read your files.",todo:"In the container settings, set COLLECTOR_CRON_SCHEDULE to an hour when the disks are awake anyway (default \"0 0 * * *\", midnight). You lose no function; keep its appdata folder on an SSD pool."},
  ]},
 // https://www.home-assistant.io/integrations/recorder/
 {app:"Home Assistant",ctr:"(^|[^a-z0-9])(home[-_. ]?assistant(-core|-container)?|hass)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|\\s)-m homeassistant(\\s|$)|(^|/)hass(\\s|$)",
  is:[
   {when:"homeassistant|(^|/)hass(\\s|$)",say:"Home Assistant was most likely saving its history, which it does every 5 seconds by default, but it can also be a backup or a camera recording.",unclear:1},
  ]},
 // https://github.com/netdata/netdata/blob/v2.13.2/src/database/README.md
 // https://github.com/netdata/netdata/blob/v2.13.2/src/go/plugin/go.d/collector/smartctl/metadata.yaml
 {app:"Netdata",ctr:"(^|[^a-z0-9])(netdata)([-_. ]?(app|server|web|docker|main|vpn|[0-9]))*$",prog:"(^|/)netdata(\\s|$)|(^|/)go\\.d\\.plugin(\\s|$)",
  is:[
   {when:"(^|/)smartctl(\\s|$)",say:"Netdata was asking your disks about their health. By default it leaves sleeping disks alone."},
   {when:"(^|/)netdata(\\s|$)",say:"Netdata was saving its measurements, which it does all the time.",todo:"Keep the folder with its data (/var/cache/netdata) on an SSD pool, not on the array. You lose no function."},
   {when:"\\.plugin(\\s|$)",say:"Netdata was measuring something on your server.",unclear:1},
  ]},
];
