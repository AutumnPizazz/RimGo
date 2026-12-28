package rimworld

import (
	"strconv"
	"strings"
	"unicode/utf16"
)

// legacyNoDescription 是 RimWorld 在缺失 description 时用于旧式 ID 的默认描述。
const legacyNoDescription = "No description provided."

// LegacyPackageID 按 RimWorld 旧规则生成缺失 packageId 的模组 ID。
// author、name 需要原始文本；description 为 nil 表示缺失（按默认描述处理），
// 指向空串表示存在但为空（后缀取 none）。author 或 name 为空白时返回 ok=false。
func LegacyPackageID(author, name string, description *string) (string, bool) {
	if strings.TrimSpace(author) == "" || strings.TrimSpace(name) == "" {
		return "", false
	}
	desc := legacyNoDescription
	if description != nil {
		desc = *description
	}
	suffix := "none"
	if desc != "" {
		var hash uint32 = 23
		for _, unit := range utf16.Encode([]rune(desc)) {
			hash = hash*31 + uint32(unit)
		}
		signed := int64(int32(hash))
		if signed < 0 {
			signed = -signed
		}
		digits := strconv.FormatInt(signed, 10)
		if len(digits) > 3 {
			digits = digits[:3]
		}
		suffix = digits
	}
	parts := make([]string, 0, 2)
	for _, part := range []string{author + suffix, name} {
		var b strings.Builder
		for _, unit := range utf16.Encode([]rune(part)) {
			code := int(unit)
			if code >= 128 || !isASCIIAlnum(code) {
				code = code%25 + 65
			}
			b.WriteRune(rune(code))
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, "."), true
}

func isASCIIAlnum(code int) bool {
	return (code >= 'a' && code <= 'z') || (code >= 'A' && code <= 'Z') || (code >= '0' && code <= '9')
}
