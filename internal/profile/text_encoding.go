package profile

import (
	"bytes"
	"errors"
	"runtime"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

type textEncoding int

const (
	utf8Text textEncoding = iota
	gb18030Text
)

func decodeText(data []byte) (string, textEncoding, error) {
	if utf8.Valid(data) {
		if runtime.GOOS == "windows" && isASCII(data) {
			return string(data), gb18030Text, nil
		}
		return string(data), utf8Text, nil
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil {
		return "", gb18030Text, err
	}
	restored, err := encodeText(string(decoded), gb18030Text)
	if err != nil || !bytes.Equal(restored, data) {
		return "", gb18030Text, errors.New("invalid text")
	}
	return string(decoded), gb18030Text, nil
}

func encodeText(text string, encoding textEncoding) ([]byte, error) {
	switch encoding {
	case gb18030Text:
		return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(text))
	default:
		return []byte(text), nil
	}
}

func isASCII(data []byte) bool {
	return !bytes.ContainsFunc(data, func(r rune) bool { return r >= utf8.RuneSelf })
}
