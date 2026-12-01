package http

import (
	"net/http"
	"testing"
)

func BenchmarkGetTokenEmpty(b *testing.B) {
	h := http.Header{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = GetToken(h)
	}
}

func BenchmarkGetTokenCookie(b *testing.B) {
	h := http.Header{"Cookie": {"foo=bar; token=abc123; baz=qux"}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = GetToken(h)
	}
}

func BenchmarkParseContentRange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := ParseContentRange("bytes 0-1048575/10485760"); err != nil {
			b.Fatal(err)
		}
	}
}
