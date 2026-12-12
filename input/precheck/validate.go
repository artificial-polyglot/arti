package precheck

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/artificial-polyglot/arti/books"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// Input is the bucket word for the job's input bucket, which the browser uploads a dropped
// directory to (see the drop handler in web-cloudflare/runner); arti replaces it with the bucket.
const artiInputBucket = "s3://Input/"

// ValidateFilesWASM takes the relative file paths found in a dropped
// directory (root directory name included as the prefix, matching what
// gets uploaded to the arti-input bucket), JSON-encoded as an array of
// strings (parsed by parseJSONStringArray below rather than
// encoding/json+reflect, to keep the WASM build's binary size down - see
// json_map.go in request/validate for the same pattern). An earlier
// version NUL-joined the paths instead; that was dropped after confirming
// (via a real browser session vs. an identical wasm binary run under
// Node) that an embedded NUL byte in the JS string does not reliably
// survive the syscall/js crossing in at least one real browser, even
// though it round-trips fine through pure JS join/split on the JS side.
// JSON's \uXXXX-style escaping avoids embedding any raw control byte in
// the string that crosses the boundary. isSFM selects which text format
// to look for (.sfm files when true, .usx when false), mirroring the
// form's text_format_sfm/text_format_usx radio choice.
//
// It checks that each filename is recognized - setMediaType identifies
// the media type from its name/extension, and parseFilenames confirms the
// naming convention parses (book id, chapter, etc.) - without looking at
// file contents, using req.Testament to prune books the request didn't
// ask for. On success it writes a glob pattern covering the matched files
// (e.g. s3://Input/MyFolder/audio/*.mp3) into req.AudioData.AWSS3
// and req.TextData.AWSS3; the full InputFile-level processing this
// package also does (unzip, setMediaType, parseFilenames) happens again
// for real once the files are uploaded and the server picks up the
// request.
//
// Returns one message per problem file; an empty slice means every file
// in the tree was understood.
func ValidateFilesWASM(req request.Request, filePaths []string, isSFM bool) []string {
	if len(filePaths) == 0 {
		return []string{"There are no upload files to process."}
	}
	//if paths == "" {
	//	return nil
	//}
	//filePaths := parseJSONStringArray(paths)
	ctx := context.Background()
	var errs []string
	var usx, sfm, mp3, wav []generic.InputFile
	for _, p := range filePaths {
		file := generic.InputFile{
			Filename:  filepath.Base(p),
			Directory: filepath.Dir(p),
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".usx":
			usx = append(usx, file)
		case ".sfm", ".usfm":
			sfm = append(sfm, file)
		case ".mp3":
			mp3 = append(mp3, file)
		case ".wav":
			wav = append(wav, file)
		}
	}

	textData := usx
	if len(sfm) > len(usx) {
		textData = sfm
	} else if len(sfm) == len(usx) && isSFM {
		textData = sfm
	}
	textData, status := ValidateFiles(ctx, req.Testament, textData)
	if status != nil {
		errs = append(errs, status.Message)
	} //else if len(textData) > 0 {
	//	req.TextData.AWSS3 = globFor(textData)
	//}

	audioData := mp3
	if len(wav) > len(mp3) {
		audioData = wav
	}
	audioData, status = ValidateFiles(ctx, req.Testament, audioData)
	if status != nil {
		errs = append(errs, status.Message)
	} //else if len(audioData) > 0 {
	//	req.AudioData.AWSS3 = globFor(audioData)
	//}

	return errs
}

/*
// globFor builds an S3 glob pattern covering every file in files, assuming
// - as a dropped directory naturally produces - they all share one
// directory and extension.
func globFor(files []generic.InputFile) string {
	dir := files[0].Directory
	ext := filepath.Ext(files[0].Filename)
	return artiInputBucket + dir + "/*" + ext
}
*/
// parseJSONStringArray parses a minimal JSON array of strings (e.g.
// ["a","b\"c"]), handling the standard escapes JSON.stringify produces
// (\", \\, \/, \n, \t, \r, \uXXXX). It exists to avoid pulling
// encoding/json + reflect into the WASM build, mirroring jsonToMap in
// request/validate/json_map.go.
/*
func parseJSONStringArray(s string) []string {
	var result []string
	i, n := 0, len(s)
	for i < n && s[i] != '[' {
		i++
	}
	i++ // skip '['
	for i < n {
		for i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == ',') {
			i++
		}
		if i >= n || s[i] != '"' {
			break
		}
		i++ // skip opening quote
		var sb strings.Builder
		start := i
		for i < n && s[i] != '"' {
			if s[i] == '\\' && i+1 < n {
				sb.WriteString(s[start:i])
				i++
				switch s[i] {
				case 'n':
					sb.WriteByte('\n')
				case 't':
					sb.WriteByte('\t')
				case 'r':
					sb.WriteByte('\r')
				case '"':
					sb.WriteByte('"')
				case '\\':
					sb.WriteByte('\\')
				case '/':
					sb.WriteByte('/')
				case 'u':
					if i+4 < n {
						if r, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
							sb.WriteRune(rune(r))
							i += 4
						}
					}
				default:
					sb.WriteByte(s[i])
				}
				i++
				start = i
				continue
			}
			i++
		}
		sb.WriteString(s[start:i])
		if i < n {
			i++ // skip closing quote
		}
		result = append(result, sb.String())
	}
	return result
}
*/
func ValidateFiles(ctx context.Context, testament request.Testament, files []generic.InputFile) ([]generic.InputFile, *log.Status) {
	var status *log.Status
	files, status = unzip(ctx, files)
	if status != nil {
		return files, status
	}
	for i := range files {
		if files[i].MediaType == "" {
			status = setMediaType(ctx, &files[i])
			if status != nil {
				return files, status
			}
		}
		status = parseFilenames(ctx, &files[i])
		if status != nil {
			return files, status
		}
	}
	files = pruneBooksByRequest(files, testament)
	return files, nil
}

func unzip(ctx context.Context, files []generic.InputFile) ([]generic.InputFile, *log.Status) {
	var results []generic.InputFile
	if len(files) == 1 && filepath.Ext(files[0].Filename) == `.zip` {
		r, err := zip.OpenReader(files[0].FilePath())
		if err != nil {
			return results, log.Error(ctx, 500, err, "Error opening zip file:", files[0].FilePath())
		}
		defer r.Close()
		dest := files[0].Directory
		for _, f := range r.File {
			if f.FileInfo().Name()[0] == '.' {
				continue
			}
			rc, err2 := f.Open()
			if err2 != nil {
				return results, log.Error(ctx, 500, err2, "Error opening entry inside zip:", f.FileInfo().Name())
			}
			defer rc.Close()
			if f.FileInfo().IsDir() {
				dest = filepath.Join(dest, f.FileInfo().Name())
				err = os.MkdirAll(dest, f.Mode())
				if err != nil {
					return results, log.Error(ctx, 500, err, "Error creating directory during zip extraction:", dest)
				}
				continue
			}
			path := filepath.Join(dest, f.FileInfo().Name())
			outFile, err3 := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
			if err3 != nil {
				return results, log.Error(ctx, 500, err3, "Error creating file during zip extraction:", path)
			}
			defer outFile.Close()
			_, err = io.Copy(outFile, rc)
			_ = rc.Close()
			if err != nil {
				return results, log.Error(ctx, 500, err, "Error extracting file from zip:", f.FileInfo().Name())
			}
			results = append(results, generic.InputFile{Filename: f.FileInfo().Name(), Directory: dest})
		}
		sort.Slice(results, func(i, j int) bool {
			return results[i].Filename < results[j].Filename
		})
	} else {
		results = files
	}
	return results, nil
}

// setMediaType function looks at names and sets the Media Type
func setMediaType(ctx context.Context, file *generic.InputFile) *log.Status {
	fN := file.Filename
	fNLower := strings.ToLower(fN)
	if strings.HasSuffix(fN, `_ET`) || strings.HasSuffix(fN, `_ET.json`) {
		file.MediaType = request.TextPlainEdit
	} else if strings.HasSuffix(fNLower, `.json`) {
		file.MediaType = request.TextPlain
	} else if strings.HasSuffix(fNLower, `usx`) {
		file.MediaType = request.TextUSXEdit
	} else if strings.HasSuffix(fNLower, `.sfm`) || strings.HasSuffix(fNLower, `.usfm`) {
		file.MediaType = request.TextUSFMEdit
	} else if (fN[0] == 'A' || fN[0] == 'B') && (fN[1] >= '0' && fN[1] <= '9') {
		file.MediaType = request.Audio
	} else if strings.HasSuffix(fNLower, `.xlsx`) || strings.HasSuffix(fNLower, `.xlsm`) {
		file.MediaType = request.TextScript
	} else if strings.HasSuffix(fNLower, `.csv`) {
		file.MediaType = request.TextCSV
	} else if (fN[0] == 'N' || fN[0] == 'O' || fN[0] == 'P') && fN[1] == '1' && fN[2] == '_' {
		file.MediaType = request.Audio
	} else if (fN[0] == 'N' || fN[0] == 'O' || fN[0] == 'P') && fN[1] == '2' && fN[2] == '_' {
		file.MediaType = request.AudioDrama
	} else if strings.HasSuffix(fNLower, `.mp3`) || strings.HasSuffix(fNLower, `.wav`) {
		file.MediaType = request.Audio
	} else {
		parts := strings.Split(fN, `_`)
		if len(parts) > 2 {
			ord := parts[1]
			if (ord[0] == 'A' || ord[0] == 'B') && (ord[1] >= '0' && ord[1] <= '9') {
				file.MediaType = request.Audio
			}
		}
	}
	if file.MediaType == `` {
		return log.ErrorNoErr(ctx, 400, `Could not identify media type from filename for:`, file.Filename)
	}
	return nil
}

func parseFilenames(ctx context.Context, file *generic.InputFile) *log.Status {
	var status *log.Status
	if file.MediaType == request.TextPlain || file.MediaType == request.TextPlainEdit ||
		file.MediaType == request.TextCSV {
		file.MediaId = strings.Split(file.Filename, `.`)[0]
		test := file.Filename[6]
		if test == 'O' {
			file.Testament = `OT`
		} else if test == 'N' {
			file.Testament = `NT`
		}
		file.FileExt = filepath.Ext(file.Filename)
	} else if file.MediaType == request.TextUSXEdit || file.MediaType == request.TextUSFMEdit {
		parts := strings.Split(file.Directory, `/`)
		file.MediaId = parts[len(parts)-1]
		file.BookId = findTextBookId(file.Filename)
		if file.BookId == "" {
			return log.ErrorNoErr(ctx, 400, "Unable to find bookId in", file.Filename)
		}
		seq, found := books.BookSeqMap[file.BookId]
		if found {
			file.BookSeq = strconv.Itoa(seq)
		}
		file.Testament = books.Testament(file.BookId)
		file.FileExt = filepath.Ext(file.Filename)
	} else if file.MediaType == request.TextScript {
		file.MediaId = strings.Split(file.Filename, `.`)[0]
		test := file.Filename[6]
		if test == 'O' {
			file.Testament = `OT`
		} else if test == 'N' {
			file.Testament = `NT`
		}
		file.FileExt = filepath.Ext(file.Filename)
	} else if file.MediaType == request.Audio || file.MediaType == request.AudioDrama {
		fN := file.Filename
		if strings.HasSuffix(fN, `VOX.mp3`) || strings.HasSuffix(fN, `VOX.wav`) {
			parts := strings.Split(fN, `_`)
			if len(parts[len(parts)-2]) >= 5 {
				file.ScriptLine = parts[len(parts)-2] // Filled later using db.conn
			} else {
				status = parseVOXAudioFilename(ctx, file)
			}
		} else if (fN[0] == 'A' || fN[0] == 'B') && (fN[1] >= '0' && fN[1] <= '9') {
			status = parseV2AudioFilename(ctx, file)
		} else {
			status = parseV4AudioFilename(ctx, file)
		}
		if status != nil {
			return status
		}
	} else {
		status = log.ErrorNoErr(ctx, 400, `Type must be one of "text_plain", "text_plain_edit", "text_usx", "audio"`)
	}
	return status
}

func parseV2AudioFilename(ctx context.Context, file *generic.InputFile) *log.Status {
	var status *log.Status
	var err error
	file.FileExt = filepath.Ext(file.Filename)
	filename := file.Filename[:len(file.Filename)-len(file.FileExt)]
	ab := filename[0]
	if ab == 'A' {
		file.Testament = `OT`
	} else if ab == 'B' {
		file.Testament = `NT`
	}
	seq := filename[1:4]
	file.BookSeq = strings.Trim(seq, `_`)
	chapter := strings.Trim(filename[5:8], `_`)
	file.Chapter, err = strconv.Atoi(chapter)
	if err != nil {
		return log.Error(ctx, 500, err, "Error converting chapter to int in audio filename:", file.Filename,
			"chapter part:", chapter)
	}
	book := strings.Trim(filename[9:21], `_`)
	file.BookId = books.USFMBookId(ctx, book)
	file.MediaId = filename[21:]
	return status
}

func parseV4AudioFilename(ctx context.Context, file *generic.InputFile) *log.Status {
	var status *log.Status
	var err error
	file.FileExt = filepath.Ext(file.Filename)
	filename := file.Filename[:len(file.Filename)-len(file.FileExt)]
	filename = strings.Replace(filename, `-`, `_`, -1)
	parts := strings.Split(filename, `_`)
	file.MediaId = parts[0]
	if len(parts) > 1 {
		ab := parts[1][0]
		if ab == 'A' {
			file.Testament = `OT`
		} else if ab == 'B' {
			file.Testament = `NT`
		}
		file.BookSeq = parts[1][1:]
	}
	if len(parts) > 2 {
		file.BookId, status = validateBookId(ctx, parts[2])
		if status != nil {
			return status
		}
	}
	if len(parts) > 3 {
		file.Chapter, err = strconv.Atoi(parts[3])
		if err != nil {
			return log.Error(ctx, 500, err, `Error convert chapter to int`, parts[3])
		}
	}
	if len(parts) > 4 {
		file.Verse = parts[4]
	}
	if len(parts) > 5 {
		file.ChapterEnd, err = strconv.Atoi(parts[5])
		if err != nil {
			return log.Error(ctx, 500, err, `Error convert chapterEnd to int`, parts[5])
		}
	}
	if len(parts) > 6 {
		file.VerseEnd = parts[6]
	}
	return status
}

func parseVOXAudioFilename(ctx context.Context, file *generic.InputFile) *log.Status {
	var status *log.Status
	var err error
	parts := strings.Split(file.Filename, `_`)
	if len(parts) != 7 {
		return log.ErrorNoErr(ctx, 500, "A VOX. filename is expected to have 7 parts", parts)
	}
	drama := parts[0]
	langCode := parts[1]
	versionCode := parts[2]
	file.BookSeq = parts[3]
	file.BookId, file.Chapter, err = findAudioBookId(parts)
	if err != nil {
		return log.Error(ctx, 500, err, "Unable to find book code or chapter in ", file.Filename)
	}
	if parts[0][0] == 'N' {
		file.Testament = `NT`
	} else if parts[0][0] == 'O' {
		file.Testament = `OT`
	} else if parts[0][0] == 'P' {
		file.Testament = books.Testament(file.BookId)
	} else {
		return log.ErrorNoErr(ctx, 500, "Unknown media type", parts[0])
	}
	file.MediaId = langCode + versionCode + drama + "DA"
	return status
}

func pruneBooksByRequest(files []generic.InputFile, testament request.Testament) []generic.InputFile {
	var results []generic.InputFile
	for _, f := range files {
		if testament.Has(f.Testament, f.BookId) || f.BookId == `` {
			results = append(results, f)
		}
	}
	return results
}

/*
When this function finds a book code that starts with a numeric character,
it checks the next three chars to see if that looks like a book code also.
This is because 1TI and TIT are both valid book codes.
*/
func findTextBookId(filename string) string {
	dot := strings.Index(filename, ".")
	for i := 0; i <= dot-3; i++ {
		code := filename[i : i+3]
		bookId := IsBookId(code)
		if bookId != "" {
			if bookId[0] >= 'A' || i+4 > dot {
				return bookId
			} else {
				code = filename[i+1 : i+4]
				bookId2 := IsBookId(code)
				if bookId2 != "" {
					return bookId2
				} else {
					return bookId
				}
			}
		}
	}
	return ""
}

/*
This method searches an underscore delimited filename backwards.
When it finds the bookId, it assumes the following one is the chapter
*/
func findAudioBookId(parts []string) (string, int, error) {
	//baseName := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	//parts := strings.Split(baseName, "_")
	for i := len(parts) - 2; i >= 0; i-- {
		code := parts[i]
		bookId := IsBookId(code)
		if bookId != "" {
			chapter, err := strconv.Atoi(parts[i+1])
			return bookId, chapter, err
		}
	}
	return "", 0, errors.New("No valid book code on filename " + strings.Join(parts, "_"))
}

func IsBookId(code string) string { //(string, int, int) {
	corrected, found := corrections[code]
	if found {
		code = corrected
	}
	_, ok := books.BookChapterMap[code]
	if ok {
		return code
	} else {
		return ""
	}
}

var corrections = map[string]string{
	"PSM": "PSA", // Psalms
	"PRV": "PRO", // Proverbs
	"SOS": "SNG", // Song of Solomon
	"EZE": "EZK", // Ezekiel
	"JOE": "JOL", // Joel
	"NAH": "NAM", // Nahum
	"MRC": "MRK", // Mark
	"LUC": "LUK", // Luke
	"JUA": "JHN", // John
	"HEC": "ACT", // Acts
	"EFE": "EPH", // Ephesians
	"FHP": "PHP", // Philippians
	"1TE": "1TH", // 1 Thessalonians
	"2TE": "2TH", // 2 Thessalonians
	"TTO": "TIT", // Titus
	"TTL": "TIT", // Titus
	"TTS": "TIT", // Titus
	"FHM": "PHM", // Philemon
	"JMS": "JAS", // James
	"SNT": "JAS", // James
	"APO": "REV", // Revelation
}

func validateBookId(ctx context.Context, bookId string) (string, *log.Status) {
	corrected, found := corrections[bookId]
	if found {
		bookId = corrected
	}
	_, ok := books.BookChapterMap[bookId]
	if !ok {
		return bookId, log.ErrorNoErr(ctx, 500, "Unrecognised book ID:", bookId)
	}
	return bookId, nil
}
