package winicon

import (
	"encoding/binary"
	"strconv"
	"strings"
	"unicode/utf16"
)

// VersionInfo describes the PE RT_VERSION (VS_VERSION_INFO) strings shown by
// Windows Task Manager and Explorer Properties.
type VersionInfo struct {
	FileDescription  string
	ProductName      string
	CompanyName      string
	FileVersion      string
	ProductVersion   string
	OriginalFilename string
	InternalName     string
}

func (v VersionInfo) empty() bool {
	return v.FileDescription == "" && v.ProductName == "" && v.CompanyName == "" &&
		v.FileVersion == "" && v.ProductVersion == "" && v.OriginalFilename == "" && v.InternalName == ""
}

// buildVersionResource encodes a standard Windows VS_VERSION_INFO resource block.
func buildVersionResource(info VersionInfo) []byte {
	major, minor, patch, build := parseVersionNumbers(info.FileVersion)
	fixed := make([]byte, 52)
	binary.LittleEndian.PutUint32(fixed[0:], 0xFEEF04BD)  // dwSignature
	binary.LittleEndian.PutUint32(fixed[4:], 0x00010000)  // dwStrucVersion
	binary.LittleEndian.PutUint32(fixed[8:], major<<16|minor)
	binary.LittleEndian.PutUint32(fixed[12:], patch<<16|build)
	binary.LittleEndian.PutUint32(fixed[16:], major<<16|minor)
	binary.LittleEndian.PutUint32(fixed[20:], patch<<16|build)
	binary.LittleEndian.PutUint32(fixed[24:], 0x0000003F) // dwFileFlagsMask
	binary.LittleEndian.PutUint32(fixed[28:], 0)          // dwFileFlags
	binary.LittleEndian.PutUint32(fixed[32:], 0x00040004) // VOS_NT_WINDOWS32
	binary.LittleEndian.PutUint32(fixed[36:], 0x00000001) // VFT_APP

	type kv struct{ k, v string }
	pairs := []kv{
		{"CompanyName", info.CompanyName},
		{"FileDescription", info.FileDescription},
		{"FileVersion", info.FileVersion},
		{"InternalName", info.InternalName},
		{"OriginalFilename", info.OriginalFilename},
		{"ProductName", info.ProductName},
		{"ProductVersion", info.ProductVersion},
	}
	var stringEntries [][]byte
	for _, p := range pairs {
		if p.v == "" {
			continue
		}
		stringEntries = append(stringEntries, encodeStringEntry(p.k, p.v))
	}
	// Language 0x0409 (US English) + Codepage 0x04B0 (Unicode UTF-16LE).
	stringTable := encodeVersionNode("040904b0", 1, nil, 0, stringEntries)
	stringFileInfo := encodeVersionNode("StringFileInfo", 1, nil, 0, [][]byte{stringTable})

	trans := make([]byte, 4)
	binary.LittleEndian.PutUint16(trans[0:], 0x0409)
	binary.LittleEndian.PutUint16(trans[2:], 0x04B0)
	varNode := encodeVersionNode("Translation", 0, trans, uint16(len(trans)), nil)
	varFileInfo := encodeVersionNode("VarFileInfo", 1, nil, 0, [][]byte{varNode})

	return encodeVersionNode("VS_VERSION_INFO", 0, fixed, uint16(len(fixed)), [][]byte{stringFileInfo, varFileInfo})
}

func encodeStringEntry(key, val string) []byte {
	words := utf16.Encode([]rune(val + "\x00"))
	raw := make([]byte, len(words)*2)
	for i, w := range words {
		binary.LittleEndian.PutUint16(raw[i*2:], w)
	}
	return encodeVersionNode(key, 1, raw, uint16(len(words)), nil)
}

func encodeVersionNode(key string, wType uint16, value []byte, wValueLen uint16, children [][]byte) []byte {
	keyWords := utf16.Encode([]rune(key + "\x00"))
	buf := make([]byte, 6+len(keyWords)*2)
	binary.LittleEndian.PutUint16(buf[2:], wValueLen)
	binary.LittleEndian.PutUint16(buf[4:], wType)
	for i, w := range keyWords {
		binary.LittleEndian.PutUint16(buf[6+i*2:], w)
	}
	if len(value) > 0 {
		buf = pad4(buf)
		buf = append(buf, value...)
	}
	for _, child := range children {
		buf = pad4(buf)
		buf = append(buf, child...)
	}
	binary.LittleEndian.PutUint16(buf[0:], uint16(len(buf)))
	return buf
}

func pad4(b []byte) []byte {
	if rem := len(b) % 4; rem != 0 {
		b = append(b, make([]byte, 4-rem)...)
	}
	return b
}

func parseVersionNumbers(v string) (major, minor, patch, build uint32) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+ "); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	nums := [4]uint32{}
	for i := 0; i < len(parts) && i < 4; i++ {
		if n, err := strconv.ParseUint(parts[i], 10, 16); err == nil {
			nums[i] = uint32(n)
		}
	}
	return nums[0], nums[1], nums[2], nums[3]
}
