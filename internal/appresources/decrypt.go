package appresources

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	wechatV1Magic  = []byte{0x07, 0x08, 0x56, 0x31, 0x08, 0x07}
	wechatV2Magic  = []byte{0x07, 0x08, 0x56, 0x32, 0x08, 0x07}
	wechatV1AESKey = []byte("cfcd208495d565ef")
)

type wechatDecryptor struct {
	opts      Options
	codesOnce bool
	codes     []uint64
	keys      map[string]*wechatV2Key
}

type wechatV2Key struct {
	code      uint64
	accountID string
	aesKey    []byte
	xorKey    byte
}

func newWechatDecryptor(opts Options) *wechatDecryptor {
	return &wechatDecryptor{opts: opts, keys: make(map[string]*wechatV2Key)}
}

func (d *wechatDecryptor) v2KeyFor(accountID string, sample []byte) (*wechatV2Key, bool) {
	if d == nil || strings.TrimSpace(accountID) == "" || len(sample) < 15 {
		return nil, false
	}
	if key, ok := d.keys[accountID]; ok {
		if _, _, ok := decryptV2Container(sample, key.aesKey, key.xorKey); ok {
			return key, true
		}
	}
	if !d.codesOnce {
		d.codesOnce = true
		d.codes = discoverWeChatKVCommCodes(d.opts)
	}
	if len(d.codes) == 0 {
		return nil, false
	}
	for _, account := range wechatAccountIDVariants(accountID) {
		for _, code := range d.codes {
			sum := md5.Sum([]byte(strconv.FormatUint(code, 10) + account))
			aesKey := []byte(hex.EncodeToString(sum[:])[:16])
			xorKey := byte(code & 0xff)
			if _, _, ok := decryptV2Container(sample, aesKey, xorKey); ok {
				key := &wechatV2Key{code: code, accountID: account, aesKey: aesKey, xorKey: xorKey}
				d.keys[accountID] = key
				return key, true
			}
		}
	}
	return nil, false
}

func wechatAccountIDVariants(accountID string) []string {
	out := []string{accountID}
	if idx := strings.LastIndex(accountID, "_"); idx > 0 && len(accountID)-idx-1 == 4 {
		cleaned := accountID[:idx]
		if cleaned != "" && cleaned != accountID {
			out = append([]string{cleaned}, out...)
		}
	}
	return out
}

var kvStatisticPattern = regexp.MustCompile("^key_(\\d+)_.*\\.statistic$")

func discoverWeChatKVCommCodes(opts Options) []uint64 {
	type codeFile struct {
		code uint64
		mod  time.Time
	}
	var found []codeFile
	seen := make(map[uint64]bool)
	scanDir := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			m := kvStatisticPattern.FindStringSubmatch(entry.Name())
			if len(m) != 2 {
				continue
			}
			code, err := strconv.ParseUint(m[1], 10, 64)
			if err != nil || code == 0 || seen[code] {
				continue
			}
			seen[code] = true
			var mod time.Time
			if info, err := entry.Info(); err == nil {
				mod = info.ModTime()
			}
			found = append(found, codeFile{code: code, mod: mod})
		}
	}
	walkKVComm := func(root string, maxDepth int) {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			return
		}
		rootDepth := strings.Count(filepath.ToSlash(filepath.Clean(root)), "/")
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if !strings.EqualFold(d.Name(), "kvcomm") {
					depth := strings.Count(filepath.ToSlash(filepath.Clean(path)), "/") - rootDepth
					if depth >= maxDepth {
						return fs.SkipDir
					}
					return nil
				}
				scanDir(path)
				return fs.SkipDir
			}
			return nil
		})
	}
	platform := strings.ToLower(strings.TrimSpace(opts.Platform))
	home := strings.TrimSpace(opts.HomeDir)
	switch platform {
	case "darwin":
		if home != "" {
			containerData := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data")
			walkKVComm(filepath.Join(containerData, "Documents", "app_data"), 5)
			walkKVComm(filepath.Join(containerData, "Library", "Application Support", "com.tencent.xinWeChat"), 4)
		}
	case "windows":
		appData := strings.TrimSpace(opts.env("APPDATA"))
		if appData != "" {
			walkKVComm(filepath.Join(appData, "Tencent", "xwechat"), 4)
		}
		if home != "" {
			walkKVComm(filepath.Join(home, "AppData", "Roaming", "Tencent", "xwechat"), 4)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if !found[i].mod.Equal(found[j].mod) {
			return found[i].mod.After(found[j].mod)
		}
		return found[i].code < found[j].code
	})
	codes := make([]uint64, 0, len(found))
	for _, f := range found {
		codes = append(codes, f.code)
	}
	return codes
}

func (st *scanStats) addDatImage(path, name string, info fs.FileInfo) {
	if info == nil || info.IsDir() {
		return
	}
	if contentPath, displayName, ext, mode, ok := findCachedDecoded(st.opts, path, info.Size(), info.ModTime()); ok {
		st.addDecodedItem(path, displayName, ext, info, contentPath, mode == "thumb")
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		st.recordErr(err)
		st.addItem(path, name, strings.ToLower(filepath.Ext(name)), KindImage, info, true)
		return
	}
	payload, format, ok := decryptWeChatDat(data, st.accountID, st.dec)
	if !ok {
		st.addItem(path, name, strings.ToLower(filepath.Ext(name)), KindImage, info, true)
		return
	}
	decoded := payload
	displayFormat := format
	mode := "full"
	if format == "wxgf" {
		// For WXGF (HEVC-backed) originals, prefer WeChat's sibling HD image,
		// then fall back to the generated thumbnail. Both are normal JPEG/PNG.
		extBase := strings.TrimSuffix(path, filepath.Ext(path))
		decoded = nil
		mode = ""
		for _, cand := range []struct {
			suffix string
			mode   string
		}{{"_h.dat", "hd"}, {"_t.dat", "thumb"}} {
			sib := extBase + cand.suffix
			sibInfo, statErr := os.Stat(sib)
			if statErr != nil || !sibInfo.Mode().IsRegular() {
				continue
			}
			sibData, readErr := os.ReadFile(sib)
			if readErr != nil {
				continue
			}
			sibPayload, sibFormat, sibOK := decryptWeChatDat(sibData, st.accountID, st.dec)
			if !sibOK || sibFormat == "" || sibFormat == "wxgf" || !isViewableImageFormat(sibFormat) {
				continue
			}
			decoded = sibPayload
			displayFormat = sibFormat
			mode = cand.mode
			break
		}
		if decoded == nil {
			st.addItem(path, name, strings.ToLower(filepath.Ext(name)), KindImage, info, true)
			return
		}
	}
	if !isViewableImageFormat(displayFormat) || len(decoded) == 0 {
		st.addItem(path, name, strings.ToLower(filepath.Ext(name)), KindImage, info, true)
		return
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	displayName := stem + "." + displayFormat
	contentPath, err := writeCachedDecoded(st.opts, path, displayName, displayFormat, mode, info.Size(), info.ModTime(), decoded)
	if err != nil {
		st.recordErr(err)
		st.addItem(path, name, strings.ToLower(filepath.Ext(name)), KindImage, info, true)
		return
	}
	st.addDecodedItem(path, displayName, displayFormat, info, contentPath, mode == "thumb")
}

func (st *scanStats) addDecodedItem(path, displayName, ext string, info fs.FileInfo, contentPath string, thumbnailOnly bool) {
	if info == nil || info.IsDir() {
		return
	}
	st.items = append(st.items, Item{
		AppID:         AppWeChat,
		Path:          path,
		Name:          displayName,
		Ext:           strings.TrimPrefix(strings.ToLower(ext), "."),
		Kind:          KindImage,
		Size:          info.Size(),
		ModTime:       info.ModTime(),
		Encrypted:     false,
		Decoded:       true,
		ContentPath:   contentPath,
		ThumbnailOnly: thumbnailOnly,
		AccountID:     st.accountID,
	})
}

func isViewableImageFormat(format string) bool {
	switch format {
	case "jpg", "png", "gif", "webp", "bmp", "tif":
		return true
	default:
		return false
	}
}

func detectPayloadFormat(payload []byte) string {
	switch {
	case bytes.HasPrefix(payload, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case bytes.HasPrefix(payload, []byte{0x89, 0x50, 0x4E, 0x47}):
		return "png"
	case bytes.HasPrefix(payload, []byte("GIF8")):
		return "gif"
	case len(payload) >= 12 && bytes.HasPrefix(payload, []byte("RIFF")) && bytes.Equal(payload[8:12], []byte("WEBP")):
		return "webp"
	case bytes.HasPrefix(payload, []byte("BM")):
		return "bmp"
	case bytes.HasPrefix(payload, []byte{0x49, 0x49, 0x2A, 0x00}) || bytes.HasPrefix(payload, []byte{0x4D, 0x4D, 0x00, 0x2A}):
		return "tif"
	case bytes.HasPrefix(payload, []byte("wxgf")):
		return "wxgf"
	default:
		return ""
	}
}

func validateDecryptedPayload(payload []byte, format string) bool {
	if len(payload) < 4 {
		return false
	}
	switch format {
	case "jpg":
		tailStart := len(payload) - 96
		if tailStart < 0 {
			tailStart = 0
		}
		return bytes.Contains(payload[tailStart:], []byte{0xFF, 0xD9})
	case "png":
		tailStart := len(payload) - 32
		if tailStart < 0 {
			tailStart = 0
		}
		return bytes.Contains(payload[tailStart:], []byte("IEND"))
	case "gif":
		return payload[len(payload)-1] == 0x3B
	case "webp":
		return len(payload) >= 12 && bytes.HasPrefix(payload, []byte("RIFF")) && bytes.Equal(payload[8:12], []byte("WEBP"))
	case "bmp":
		return len(payload) >= 26 && bytes.HasPrefix(payload, []byte("BM"))
	case "tif":
		return len(payload) >= 8
	case "wxgf":
		if len(payload) < 16 {
			return false
		}
		headerLen := int(payload[4])
		return headerLen > 0 && headerLen < len(payload) && bytes.Contains(payload[headerLen:], []byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01})
	default:
		return false
	}
}

func alignedAESLength(plainSize int) int {
	if plainSize <= 0 {
		return 0
	}
	if plainSize%16 == 0 {
		return plainSize + 16
	}
	return plainSize + (16 - plainSize%16)
}

func decryptPKCS7(data []byte) []byte {
	if len(data) == 0 || len(data)%16 != 0 {
		return data
	}
	n := int(data[len(data)-1])
	if n < 1 || n > 16 || n > len(data) {
		return data
	}
	for i := len(data) - n; i < len(data); i++ {
		if int(data[i]) != n {
			return data
		}
	}
	return data[:len(data)-n]
}

func aesECBDecrypt(key, data []byte) ([]byte, bool) {
	if len(key) != 16 || len(data) == 0 || len(data)%16 != 0 {
		return nil, false
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false
	}
	out := make([]byte, len(data))
	for i := 0; i < len(data); i += 16 {
		block.Decrypt(out[i:i+16], data[i:i+16])
	}
	return out, true
}

func decryptWeChatDat(data []byte, accountID string, dec *wechatDecryptor) ([]byte, string, bool) {
	if len(data) < 15 {
		return nil, "", false
	}
	if bytes.HasPrefix(data, wechatV2Magic) {
		key, ok := dec.v2KeyFor(accountID, data)
		if !ok {
			return nil, "", false
		}
		return decryptV2Container(data, key.aesKey, key.xorKey)
	}
	if bytes.HasPrefix(data, wechatV1Magic) {
		return decryptV1Container(data)
	}
	return decryptLegacyXOR(data)
}

func decryptV2Container(data, aesKey []byte, xorKey byte) ([]byte, string, bool) {
	if len(data) < 31 || !bytes.HasPrefix(data, wechatV2Magic) {
		return nil, "", false
	}
	aesPlainSize := int(uint32LE(data[6:10]))
	xorSize := int(uint32LE(data[10:14]))
	if aesPlainSize <= 0 || xorSize < 0 || xorSize > len(data)-15 {
		return nil, "", false
	}
	rawEnd := len(data) - xorSize
	primary := alignedAESLength(aesPlainSize)
	candidates := []int{primary}
	if alt := rawEnd - 15; alt > 0 && alt%16 == 0 && alt != primary {
		candidates = append(candidates, alt)
	}
	for _, cipherLen := range candidates {
		if cipherLen <= 0 || cipherLen%16 != 0 || 15+cipherLen > rawEnd {
			continue
		}
		plainBlock, ok := aesECBDecrypt(aesKey, data[15:15+cipherLen])
		if !ok {
			continue
		}
		prefix := decryptPKCS7(plainBlock)
		payload := make([]byte, 0, len(prefix)+(rawEnd-15-cipherLen)+xorSize)
		payload = append(payload, prefix...)
		payload = append(payload, data[15+cipherLen:rawEnd]...)
		for i := rawEnd; i < len(data); i++ {
			payload = append(payload, data[i]^xorKey)
		}
		format := detectPayloadFormat(payload)
		if format != "" && validateDecryptedPayload(payload, format) {
			return payload, format, true
		}
	}
	return nil, "", false
}

func decryptV1Container(data []byte) ([]byte, string, bool) {
	if len(data) < 31 || !bytes.HasPrefix(data, wechatV1Magic) {
		return nil, "", false
	}
	aesPlainSize := int(uint32LE(data[6:10]))
	xorSize := int(uint32LE(data[10:14]))
	if aesPlainSize <= 0 || xorSize < 0 || xorSize > len(data)-15 {
		return nil, "", false
	}
	rawEnd := len(data) - xorSize
	primary := alignedAESLength(aesPlainSize)
	candidates := []int{primary}
	if alt := rawEnd - 15; alt > 0 && alt%16 == 0 && alt != primary {
		candidates = append(candidates, alt)
	}
	for _, cipherLen := range candidates {
		if cipherLen <= 0 || cipherLen%16 != 0 || 15+cipherLen > rawEnd {
			continue
		}
		plainBlock, ok := aesECBDecrypt(wechatV1AESKey, data[15:15+cipherLen])
		if !ok {
			continue
		}
		prefix := decryptPKCS7(plainBlock)
		sample := append(append([]byte{}, prefix...), data[15+cipherLen:rawEnd]...)
		format := detectPayloadFormat(sample)
		if format == "" {
			continue
		}
		tailCipher := data[rawEnd:]
		if len(tailCipher) == 0 {
			if validateDecryptedPayload(sample, format) {
				return sample, format, true
			}
			continue
		}
		keys := inferTailXORKeys(tailCipher, format)
		for _, key := range keys {
			payload := make([]byte, 0, len(sample)+len(tailCipher))
			payload = append(payload, sample...)
			for _, b := range tailCipher {
				payload = append(payload, b^key)
			}
			if validateDecryptedPayload(payload, format) {
				return payload, format, true
			}
		}
	}
	return nil, "", false
}

func inferTailXORKeys(tail []byte, format string) []byte {
	if len(tail) == 0 {
		return []byte{0}
	}
	switch format {
	case "jpg":
		k := tail[len(tail)-1] ^ 0xD9
		out := []byte{k}
		if len(tail) >= 2 && tail[len(tail)-2]^0xFF == k {
			out = append([]byte{k}, out...)
		}
		return out
	case "png":
		return []byte{tail[len(tail)-1] ^ 0x82}
	case "gif":
		return []byte{tail[len(tail)-1] ^ 0x3B}
	default:
		return nil
	}
}

func decryptLegacyXOR(data []byte) ([]byte, string, bool) {
	if len(data) < 8 {
		return nil, "", false
	}
	magics := [][]byte{
		{0xFF, 0xD8, 0xFF},
		{0x89, 0x50, 0x4E, 0x47},
		[]byte("GIF8"),
		[]byte("RIFF"),
		{0x49, 0x49, 0x2A, 0x00},
		{0x4D, 0x4D, 0x00, 0x2A},
	}
	for _, magic := range magics {
		if len(data) < len(magic) {
			continue
		}
		key := data[0] ^ magic[0]
		match := true
		for i := 1; i < len(magic); i++ {
			if data[i]^key != magic[i] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		out := make([]byte, len(data))
		for i, b := range data {
			out[i] = b ^ key
		}
		format := detectPayloadFormat(out)
		if format != "" && isViewableImageFormat(format) || format == "wxgf" {
			if validateDecryptedPayload(out, format) {
				return out, format, true
			}
		}
	}
	return nil, "", false
}

func uint32LE(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func wechatCacheRoot(opts Options) string {
	if strings.TrimSpace(opts.CacheDir) != "" {
		return opts.CacheDir
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "sonar", "wechat-resources")
	}
	return filepath.Join(os.TempDir(), "sonar-wechat-resources")
}

func wechatCacheHash(sourcePath string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(sourcePath)))
	return hex.EncodeToString(sum[:8])
}

func wechatCacheVersionPrefix(size int64, mod time.Time) string {
	return fmt.Sprintf("%d_%d_", size, mod.UnixNano())
}

func findCachedDecodedWithMode(opts Options, sourcePath string, size int64, mod time.Time, wantMode string) (contentPath, displayName, ext, mode string, ok bool) {
	hashDir := filepath.Join(wechatCacheRoot(opts), wechatCacheHash(sourcePath))
	entries, err := os.ReadDir(hashDir)
	if err != nil {
		return "", "", "", "", false
	}
	prefix := wechatCacheVersionPrefix(size, mod)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		modeName := strings.TrimPrefix(entry.Name(), prefix)
		if wantMode != "" && modeName != wantMode {
			continue
		}
		switch modeName {
		case "full", "hd", "thumb":
		default:
			continue
		}
		dir := filepath.Join(hashDir, entry.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			p := filepath.Join(dir, f.Name())
			if info, err := os.Stat(p); err != nil || info.Size() == 0 {
				continue
			}
			return p, f.Name(), strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name())), "."), modeName, true
		}
	}
	return "", "", "", "", false
}

func findCachedDecoded(opts Options, sourcePath string, size int64, mod time.Time) (contentPath, displayName, ext, mode string, ok bool) {
	return findCachedDecodedWithMode(opts, sourcePath, size, mod, "")
}

func writeCachedDecoded(opts Options, sourcePath, displayName, ext, mode string, size int64, mod time.Time, data []byte) (string, error) {
	if displayName == "" || strings.ContainsAny(displayName, "/\\") {
		return "", fmt.Errorf("invalid decoded resource name")
	}
	hashDir := filepath.Join(wechatCacheRoot(opts), wechatCacheHash(sourcePath))
	if err := os.MkdirAll(hashDir, 0o700); err != nil {
		return "", err
	}
	versionDir := filepath.Join(hashDir, wechatCacheVersionPrefix(size, mod)+mode)
	if err := os.MkdirAll(versionDir, 0o700); err != nil {
		return "", err
	}
	target := filepath.Join(versionDir, displayName)
	if info, err := os.Stat(target); err == nil && info.Size() == int64(len(data)) && info.Size() > 0 {
		return target, nil
	}
	tmp, err := os.CreateTemp(versionDir, ".tmp-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	_ = os.Chtimes(target, mod, mod)
	return target, nil
}
