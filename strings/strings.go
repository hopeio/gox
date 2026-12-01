/*
 * Copyright 2024 hopeio. All rights reserved.
 * Licensed under the MIT License that can be found in the LICENSE file.
 * @Created by jyb
 */

package strings

import (
	"bytes"
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hopeio/gox/text/encoding/ascii"
)

// FormatLen formats or converts the value.
func FormatLen(s string, length int) string {
	if len(s) < length {
		return s + strings.Repeat(" ", length-len(s))
	}
	return s[:length]
}

// IsQuoted reports whether the condition holds.
func IsQuoted[T ~string | ~[]byte](s T) bool {
	if len(s) < 2 {
		return false
	}
	return (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')
}

// CamelToSnake returns the result.
func CamelToSnake(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] >= utf8.RuneSelf {
			return camelToSnakeUnicode(name)
		}
	}
	return camelToSnakeASCII(name)
}

func camelToSnakeASCII(name string) string {
	var ret strings.Builder
	ret.Grow(len(name))
	multipleUpper := false
	var lastUpper, beforeUpper byte
	for i := 0; i < len(name); i++ {
		c := name[i]
		isUpper := c >= 'A' && c <= 'Z' || lastUpper != 0 && !(c >= 'a' && c <= 'z')
		if lastUpper != 0 {
			firstInRow := !multipleUpper
			lastInRow := !isUpper
			if ret.Len() > 0 && (firstInRow || lastInRow) && beforeUpper != '_' {
				ret.WriteByte('_')
			}
			if lastUpper >= 'A' && lastUpper <= 'Z' {
				lastUpper += 'a' - 'A'
			}
			ret.WriteByte(lastUpper)
		}
		if isUpper {
			multipleUpper = lastUpper != 0
			lastUpper = c
			continue
		}
		ret.WriteByte(c)
		lastUpper = 0
		beforeUpper = c
		multipleUpper = false
	}
	if lastUpper != 0 {
		if lastUpper >= 'A' && lastUpper <= 'Z' {
			lastUpper += 'a' - 'A'
		}
		ret.WriteByte(lastUpper)
	}
	return ret.String()
}

func camelToSnakeUnicode(name string) string {
	var ret bytes.Buffer

	multipleUpper := false
	var lastUpper rune
	var beforeUpper rune

	for _, c := range name {
		// Non-lowercase character after uppercase is considered to be uppercase too.
		isUpper := unicode.IsUpper(c) || (lastUpper != 0 && !unicode.IsLower(c))

		if lastUpper != 0 {
			// Output a delimiter if last character was either the first uppercase character
			// in a row, or the last one in a row (e.g. 'S' in "HTTPServer").
			// Do not output a delimiter at the beginning of the name.

			firstInRow := !multipleUpper
			lastInRow := !isUpper

			if ret.Len() > 0 && (firstInRow || lastInRow) && beforeUpper != '_' {
				ret.WriteByte('_')
			}
			ret.WriteRune(unicode.ToLower(lastUpper))
		}

		// Buffer uppercase char, do not output it yet as a delimiter may be required if the
		// next character is lowercase.
		if isUpper {
			multipleUpper = lastUpper != 0
			lastUpper = c
			continue
		}

		ret.WriteRune(c)
		lastUpper = 0
		beforeUpper = c
		multipleUpper = false
	}

	if lastUpper != 0 {
		ret.WriteRune(unicode.ToLower(lastUpper))
	}
	return string(ret.Bytes())
}

// LowerCaseFirst returns the result.
func LowerCaseFirst(t string) string {
	if t == "" {
		return ""
	}
	b := []byte(t)
	b[0] = LowerCase(b[0])
	return FromBytes(b)
	//return string(LowerCase(t[0])) + t[1:]
}

// LowerCase returns the result.
func LowerCase(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c ^ ' '
	}
	return c
}

// UpperCaseFirst returns the result.
func UpperCaseFirst(t string) string {
	if t == "" {
		return ""
	}
	b := []byte(t)
	b[0] = UpperCase(b[0])
	return FromBytes(b)
	//return string(UpperCase(t[0])) + t[1:]
}

// UpperCase returns the result.
func UpperCase(c byte) byte {
	if 'a' <= c && c <= 'z' {
		return c ^ ' '
	}
	return c
}

// TODO
func ReplaceRunes(s string, olds []rune, new rune) string {
	if len(olds) == 0 || (len(olds) == 1 && olds[0] == new) {
		return s // avoid allocation
	}

	panic("TODO")
}

// RemoveRunes removes or resets state.
func RemoveRunes(s string, old ...rune) string {
	if len(old) == 0 {
		return s // avoid allocation
	}

	// Apply replacements to buffer.
	t := make([]byte, len(s))
	w := 0
	start := 0
	needCopy := false
	last := false
	for i, r := range s {
		if slices.Contains(old, r) {
			if needCopy {
				w += copy(t[w:], s[start:i])
				needCopy = false
			}
			last = true
			continue
		}
		needCopy = true
		if last {
			start = i
			last = false
		}
	}
	if needCopy {
		w += copy(t[w:], s[start:])
	}
	return FromBytes(t[0:w])
}

// And now lots of helper functions.

// SnakeToCamel returns the result.
func SnakeToCamel[T ~string](s T) string {
	if s == "" {
		return ""
	}
	t := make([]byte, 0, 32)
	i := 0
	if s[0] == '_' {
		// Need a capital letter; drop the '_'.
		t = append(t, 'X')
		i++
	}
	// Invariant: if the next letter is lower case, it must be converted
	// to upper case.
	// That is, we process a word at a time, where words are marked by _ or
	// upper case letter. Digits are treated as words.
	for ; i < len(s); i++ {
		c := s[i]
		if c == '_' && i+1 < len(s) && ascii.IsLower(s[i+1]) {
			continue // Caller the underscore in s.
		}
		if ascii.IsDigit(c) {
			t = append(t, c)
			continue
		}
		// Assume we have a letter now - if not, it's a bogus identifier.
		// The next word is a sequence of characters that must start upper case.
		if ascii.IsLower(c) {
			c ^= ' ' // Make it a capital letter.
		}
		t = append(t, c) // Guaranteed not lower case.
		// Accept lower case sequence that follows.
		for i+1 < len(s) && ascii.IsLower(s[i+1]) {
			i++
			t = append(t, s[i])
		}
	}
	return string(t)
}

// CamelCaseSlice returns the result.
func CamelCaseSlice(elem []string) string { return SnakeToCamel(strings.Join(elem, "_")) }

type NumLetterSlice[T any] ['z' - '0' + 1]T

// Set updates or inserts a value.
func (n *NumLetterSlice[T]) Set(b byte, v T) {
	n[b-'0'] = v
}

// ReplaceBytes returns the result.
func ReplaceBytes(s string, olds []byte, new byte) string {
	if len(olds) == 0 || (len(olds) == 1 && olds[0] == new) {
		return s // avoid allocation
	}
	tmpl := make([]bool, 255)

	for _, b := range olds {
		tmpl[b] = true
	}

	// Apply replacements to buffer.
	t := make([]byte, len(s))
	copy(t, s)

	for i, r := range s {
		if r < 256 && tmpl[r] {
			t[i] = new
		}

	}

	return string(t)
}

// ReplaceBytesEmpty returns the result.
func ReplaceBytesEmpty(s string, old ...byte) string {
	if len(old) == 0 {
		return s // avoid allocation
	}
	tmpl := make([]bool, 255)

	for _, b := range old {
		tmpl[b] = true
	}

	// Apply replacements to buffer.
	t := make([]byte, len(s))
	w := 0
	start := 0
	needCopy := false
	last := false
	for i, r := range s {
		if r < 256 && tmpl[r] {
			if needCopy {
				w += copy(t[w:], s[start:i])
				needCopy = false
			}
			last = true
			continue
		}
		needCopy = true
		if last {
			start = i
			last = false
		}
	}
	if needCopy {
		w += copy(t[w:], s[start:])
	}
	return string(t[0:w])
}

// Rand returns the result.
func Rand(length int) string {
	randId := make([]byte, length)
	for i := range randId {
		n := rand.Intn(62)
		if n > 9 {
			if n > 35 {
				randId[i] = byte(n - 36 + 'a')
			} else {
				randId[i] = byte(n - 10 + 'a')
			}

		} else {
			randId[i] = byte(n + '0')
		}
	}
	return FromBytes(randId)
}

// ReverseCutPart returns the result.
func ReverseCutPart(s, key string) string {
	keyLen := len(key)
	sEndIndex := len(s) - 1
	if sEndIndex < keyLen {
		return s
	}
	for end := sEndIndex; end > 0; end-- {
		begin := end - keyLen
		if begin >= 0 && s[begin:end] == key {
			return s[end:]
		}
	}
	return s
}

// CutPart returns the result.
func CutPart(s, sep string) string {
	sepLen := len(sep)
	sEndIndex := len(s) - 1
	for begin := 0; begin < sEndIndex; begin++ {
		end := begin + sepLen
		if begin <= sEndIndex && s[begin:end] == sep {
			return s[:begin]
		}
	}
	return s
}

// CutPartContain returns the result.
func CutPartContain(s, sep string) string {
	sepLen := len(sep)
	sEndIndex := len(s) - 1
	for begin := 0; begin < sEndIndex; begin++ {
		end := begin + sepLen
		if begin <= sEndIndex && s[begin:end] == sep {
			return s[:begin] + sep
		}
	}
	return s
}

// Cut performs the operation.
func Cut(s, sep string) (string, string, bool) {
	if i := strings.Index(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// ReverseCut performs the operation.
func ReverseCut(s, sep string) (string, string, bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// BracketsIntervals performs the operation.
func BracketsIntervals(s string, tokenBegin, tokenEnd rune) (string, bool) {
	var level int // current nesting level
	begin := -1   // index of the opening delimiter
	for i, r := range s {
		if r == tokenBegin {
			if begin == -1 {
				begin = i // first opening delimiter; record its index
			}
			level++ // increase nesting level
		} else if r == tokenEnd {
			level-- // closing delimiter; decrease nesting level
			if level == 0 {
				// level back to zero means a matched span was found; return it
				return s[begin : i+1], true
			}
		}
	}
	// if no matched span is found, return empty string and false
	return "", false
}

// Split splits the camelcase word and returns a list of words. It also
// supports digits. Both lower camel case and upper camel case are supported.
// For more info please check: http://en.wikipedia.org/wiki/CamelCase
//
// Examples
//
//	"" =>                     [""]
//	"lowercase" =>            ["lowercase"]
//	"Class" =>                ["Class"]
//	"MyClass" =>              ["My", "Class"]
//	"MyC" =>                  ["My", "C"]
//	"HTML" =>                 ["HTML"]
//	"PDFLoader" =>            ["PDF", "Loader"]
//	"AString" =>              ["A", "Chinese"]
//	"SimpleXMLParser" =>      ["Simple", "XML", "Parser"]
//	"vimRPCPlugin" =>         ["vim", "RPC", "Plugin"]
//	"GL11Version" =>          ["GL", "11", "Version"]
//	"99Bottles" =>            ["99", "Bottles"]
//	"May5" =>                 ["May", "5"]
//	"BFG9000" =>              ["BFG", "9000"]
//	"BöseÜberraschung" =>     ["Böse", "Überraschung"]
//	"Two  spaces" =>          ["Two", "  ", "spaces"]
//	"BadUTF8\xe2\xe2\xa1" =>  ["BadUTF8\xe2\xe2\xa1"]
//
// Splitting rules
//
//  1. If string is not valid UTF-8, return it without splitting as
//     single item array.
//  2. Assign all unicode characters into one of 4 sets: lower case
//     letters, upper case letters, numbers, and all other characters.
//  3. Iterate through characters of string, introducing splits
//     between adjacent characters that belong to different sets.
//  4. Iterate through array of split strings, and if a given string
//     is upper case:
//     if subsequent string is lower case:
//     move last character of upper case string to beginning of
//     lower case string
func SplitCamelCase(src string) (entries []string) {
	// don't split invalid utf8
	if !utf8.ValidString(src) {
		return []string{src}
	}
	entries = []string{}
	var runes [][]rune
	lastClass := 0
	class := 0
	// split into fields based on class of unicode character
	for _, r := range src {
		switch true {
		case unicode.IsLower(r):
			class = 1
		case unicode.IsUpper(r):
			class = 2
		case unicode.IsDigit(r):
			class = 3
		default:
			class = 4
		}
		if class == lastClass {
			runes[len(runes)-1] = append(runes[len(runes)-1], r)
		} else {
			runes = append(runes, []rune{r})
		}
		lastClass = class
	}
	// handle upper case -> lower case sequences, e.g.
	// "PDFL", "oader" -> "PDF", "Loader"
	for i := range len(runes) - 1 {
		if unicode.IsUpper(runes[i][0]) && unicode.IsLower(runes[i+1][0]) {
			runes[i+1] = append([]rune{runes[i][len(runes[i])-1]}, runes[i+1]...)
			runes[i] = runes[i][:len(runes[i])-1]
		}
	}
	// construct []string from results
	for _, s := range runes {
		if len(s) > 0 {
			entries = append(entries, string(s))
		}
	}
	return
}

// CamelCase camel-cases a protobuf name for use as a Go identifier.
//
// If there is an interior underscore followed by a lower case letter,
// drop the underscore and convert the letter to upper case.
func CamelCase(s string) string {
	// Invariant: if the next letter is lower case, it must be converted
	// to upper case.
	// That is, we process a word at a time, where words are marked by _ or
	// upper case letter. Digits are treated as words.
	var b []byte
	for i := range len(s) {
		c := s[i]
		switch {
		case c == '.' && i+1 < len(s) && ascii.IsLower(s[i+1]):
			// Skip over '.' in ".{{lowercase}}".
		case c == '.':
			b = append(b, '_') // convert '.' to '_'
		case c == '_' && (i == 0 || s[i-1] == '.'):
			// Convert initial '_' to ensure we start with a capital letter.
			// Do the same for '_' after '.' to match historic behavior.
			b = append(b, 'X') // convert '_' to 'X'
		case c == '_' && i+1 < len(s) && ascii.IsLower(s[i+1]):
			// Skip over '_' in "_{{lowercase}}".
		case ascii.IsDigit(c):
			b = append(b, c)
		default:
			// Assume we have a letter now - if not, it's a bogus identifier.
			// The next word is a sequence of characters that must start upper case.
			if ascii.IsLower(c) {
				c ^= ' ' // convert lowercase to uppercase
			}
			b = append(b, c)

			// Accept lower case sequence that follows.
			for ; i+1 < len(s) && ascii.IsLower(s[i+1]); i++ {
				b = append(b, s[i+1])
			}
		}
	}
	return string(b)
}

// HasPrefixes reports whether the condition holds.
func HasPrefixes(s string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if len(s) >= len(prefix) && s[0:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

// IsNumber reports whether the condition holds.
func IsNumber(str string) bool {
	if str == "" {
		return false
	}
	// Trim any whitespace
	str = strings.Trim(str, " \\t\\n\\r\\v\\f")
	if str[0] == '-' || str[0] == '+' {
		if len(str) == 1 {
			return false
		}
		str = str[1:]
	}
	// hex
	if len(str) > 2 && str[0] == '0' && (str[1] == 'x' || str[1] == 'X') {
		for _, h := range str[2:] {
			if !((h >= '0' && h <= '9') || (h >= 'a' && h <= 'f') || (h >= 'A' && h <= 'F')) {
				return false
			}
		}
		return true
	}
	// 0-9,Point,Scientific
	p, s, l := 0, 0, len(str)
	for i, v := range str {
		if v == '.' { // Point
			if p > 0 || s > 0 || i+1 == l {
				return false
			}
			p = i
		} else if v == 'e' || v == 'E' { // Scientific
			if i == 0 || s > 0 || i+1 == l {
				return false
			}
			s = i
		} else if v < '0' || v > '9' {
			return false
		}
	}
	return true
}

// DJB33 returns the result.
func DJB33(seed uint32, k string) uint32 {
	var (
		l = uint32(len(k))
		d = 5381 + seed + l
		i = uint32(0)
	)
	if l >= 4 {
		for i < l-4 {
			d = (d * 33) ^ uint32(k[i])
			d = (d * 33) ^ uint32(k[i+1])
			d = (d * 33) ^ uint32(k[i+2])
			d = (d * 33) ^ uint32(k[i+3])
			i += 4
		}
	}
	switch l - i {
	case 1:
	case 2:
		d = (d * 33) ^ uint32(k[i])
	case 3:
		d = (d * 33) ^ uint32(k[i])
		d = (d * 33) ^ uint32(k[i+1])
	case 4:
		d = (d * 33) ^ uint32(k[i])
		d = (d * 33) ^ uint32(k[i+1])
		d = (d * 33) ^ uint32(k[i+2])
	}
	return d ^ (d >> 16)
}

// RemoveSymbol removes or resets state.
func RemoveSymbol(s string) string {
	return CommonRuneHandler(s, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsNumber(r))
	})
}

var emojiReg = regexp.MustCompile(`[\x{1F600}-\x{1F64F}\x{1F300}-\x{1F5FF}\x{1F680}-\x{1F6FF}\x{2600}-\x{26FF}\x{2700}-\x{27BF}]`)

// RemoveEmoji removes or resets state.
func RemoveEmoji(s string) string {
	return emojiReg.ReplaceAllString(s, "")
}

// RetainHanAndASCIIGt32 returns the result.
func RetainHanAndASCIIGt32(s string) string {
	return CommonRuneHandler(s, func(r rune) bool {
		return !(unicode.Is(unicode.Han, r) || (r > 32 && r < 127))
	})
}

// RetainHanAndASCII returns the result.
func RetainHanAndASCII(s string) string {
	return CommonRuneHandler(s, func(r rune) bool {
		return !(unicode.Is(unicode.Han, r) || (r < 127))
	})
}

// CommonRuneHandler returns the result.
func CommonRuneHandler(s string, rm func(r rune) bool) string {
	if len(s) == 0 {
		return s // avoid allocation
	}

	// Apply replacements to buffer.
	t := make([]byte, len(s))
	w := 0
	start := 0
	needCopy := false
	last := false
	for i, r := range s {
		if rm(r) {
			if needCopy {
				w += copy(t[w:], s[start:i])
				needCopy = false
			}
			last = true
			continue
		}
		needCopy = true
		if last {
			start = i
			last = false
		}
	}
	if needCopy {
		w += copy(t[w:], s[start:])
	}
	return FromBytes(t[0:w])
}

// CommonRuneReplace returns the result.
func CommonRuneReplace(s string, f func(r rune) rune) string {
	if len(s) == 0 {
		return s // avoid allocation
	}
	var builder strings.Builder
	for _, r := range s {
		if r = f(r); r != 0 {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// IsEmpty reports whether the condition holds.
func IsEmpty(str string) bool {
	return len(strings.TrimSpace(str)) == 0
}

// JoinIndexFunc returns the result.
func JoinIndexFunc[S ~[]T, T any](s S, toString func(i int) string, sep string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return toString(0)
	}
	n := len(sep) * (len(s) - 1)
	for i := range len(s) {
		n += len(toString(i))
	}

	var b strings.Builder
	b.Grow(n)
	b.WriteString(toString(0))
	for i := range s[1:] {
		b.WriteString(sep)
		b.WriteString(toString(i))
	}
	return b.String()
}

// JoinValueFunc returns the result.
func JoinValueFunc[S ~[]T, T any](s S, toString func(v T) string, sep string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return toString(s[0])
	}
	strs := make([]string, len(s))
	n := len(sep) * (len(s) - 1)
	for i := range len(s) {
		strs[i] = toString(s[i])
		n += len(strs[i])
	}

	var b strings.Builder
	b.Grow(n)
	b.WriteString(strs[0])
	for i := range strs[1:] {
		b.WriteString(sep)
		b.WriteString(strs[i])
	}
	return b.String()
}

// JoinFunc returns the result.
func JoinFunc[S ~[]T, T any](s S, toString func(idx int, v T) string, sep string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return toString(0, s[0])
	}
	strs := make([]string, len(s))
	n := len(sep) * (len(s) - 1)
	for i := range len(s) {
		strs[i] = toString(0, s[i])
		n += len(strs[i])
	}

	var b strings.Builder
	b.Grow(n)
	b.WriteString(strs[0])
	for i := range strs[1:] {
		b.WriteString(sep)
		b.WriteString(strs[i])
	}
	return b.String()
}

// Join returns the result.
func Join[S ~[]T, T fmt.Stringer](s S, sep string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return s[0].String()
	}
	strs := make([]string, len(s))
	n := len(sep) * (len(s) - 1)
	for i := range len(s) {
		strs[i] = s[i].String()
		n += len(strs[i])
	}

	var b strings.Builder
	b.Grow(n)
	b.WriteString(strs[0])
	for i := range strs[1:] {
		b.WriteString(sep)
		b.WriteString(strs[i])
	}
	return b.String()
}
