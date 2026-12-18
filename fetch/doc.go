// Package fetch gets a Bible's text, audio and verse timestamps from Bible Brain, the Digital
// Bible Platform API (https://4.dbt.io/api), for a request that names a bible_id.
//
// The controller runs it before the input step:
//
//  1. [APIDBPClient.BibleInfo] gets the Bible's language, version, books and filesets.
//  2. [APIDBPClient.FindFilesets] picks, for each testament the request asks for, the filesets
//     that match the request's text_data and audio_data bible_brain settings: plain text or USX,
//     and audio by codec and bitrate, preferring the request's audio type, then plain audio, then
//     drama.
//  3. [APIDownloadClient.Download] downloads them into FCBH_DATASET_FILES/{bible_id}, text first,
//     so that a Bible whose text is not open to Arti fails before its audio is downloaded. A
//     file already downloaded, with the expected size, is not downloaded again.
//  4. [APIDBPClient.UpdateIdent] records the language and fileset ids in the database's ident
//     row.
//
// Package input then finds the downloaded files there (input.DBPDirectory).
//
// When the request asks for Bible Brain timestamps, [APIDBPTimestamps] gets the verse start
// times of each chapter of the audio fileset and stores them as the verses' times. A verse ends
// where the next one starts.
//
// The API key is the FCBH_DBP_KEY secret (see package secret).
package fetch
