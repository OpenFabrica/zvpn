package profile

import (
	"bytes"
	"errors"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

type textEncoding int

const (
	utf8Text textEncoding = iota
	gb18030Text
)

func decodeText(data []byte) (string, textEncoding, error) {
	isUTF8 := utf8.Valid(data)
	if isUTF8 && (runtime.GOOS != "windows" || hasUTF8Evidence(string(data))) {
		return string(data), utf8Text, nil
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err == nil {
		restored, err := encodeText(string(decoded), gb18030Text)
		if err == nil && bytes.Equal(restored, data) {
			return string(decoded), gb18030Text, nil
		}
	}
	if isUTF8 {
		return string(data), utf8Text, nil
	}
	return "", gb18030Text, errors.New("invalid text")
}

func encodeText(text string, encoding textEncoding) ([]byte, error) {
	switch encoding {
	case gb18030Text:
		return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(text))
	default:
		return []byte(text), nil
	}
}

func hasUTF8Evidence(text string) bool {
	return strings.HasPrefix(text, "\ufeff") || strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}
