package structtag

import "testing"

func BenchmarkParseSettingTagToMap(b *testing.B) {
	const tag = "flag:env;short_flag:e;default:dev;usage:environment;env:ENV"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		got := ParseSettingTagToMap(tag, ";", ":")
		if got == nil {
			b.Fatal("nil")
		}
	}
}

type benchSettings struct {
	Flag      string `meta:"flag"`
	ShortFlag string `meta:"short_flag"`
	Default   string `meta:"default"`
	Usage     string `meta:"usage"`
	Env       string `meta:"env"`
}

func BenchmarkParseSettingTagIntoStruct(b *testing.B) {
	const tag = "flag:env;short_flag:e;default:dev;usage:environment;env:ENV"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var s benchSettings
		if err := ParseSettingTagIntoStruct(tag, ";", ":", &s); err != nil {
			b.Fatal(err)
		}
	}
}
