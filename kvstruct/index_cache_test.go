package kvstruct

import (
	"reflect"
	"testing"
)

func TestDecodeIndexCacheNestedStruct(t *testing.T) {
	type inner struct {
		Value string `json:"value"`
	}
	type outer struct {
		Inner inner `json:"inner"`
	}
	var got outer
	if err := NewDecoder("json").Decode(&got, map[string][]string{"inner.value": {"ok"}}); err != nil {
		t.Fatal(err)
	}
	if got.Inner.Value != "ok" {
		t.Fatalf("got %#v", got)
	}
}

func TestDecodeIndexCacheAnonymousEmbedded(t *testing.T) {
	type Embedded struct {
		ID uint64 `json:"id"`
	}
	type outer struct {
		Embedded
		Name string `json:"name"`
	}
	var got outer
	if err := NewDecoder("json").Decode(&got, map[string][]string{"id": {"7"}, "name": {"n"}}); err != nil {
		t.Fatal(err)
	}
	if got.ID != 7 || got.Name != "n" {
		t.Fatalf("got %#v", got)
	}
}

func TestDecodeIndexCachePointerEmbedded(t *testing.T) {
	type Embedded struct {
		ID uint64 `json:"id"`
	}
	type outer struct {
		*Embedded
		Name string `json:"name"`
	}
	var got outer
	if err := NewDecoder("json").Decode(&got, map[string][]string{"id": {"7"}, "name": {"n"}}); err != nil {
		t.Fatal(err)
	}
	if got.Embedded == nil || got.ID != 7 || got.Name != "n" {
		t.Fatalf("got %#v", got)
	}
}

func TestDecodeIndexCacheSliceOfStructs(t *testing.T) {
	type item struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	type request struct {
		Items []item `json:"items"`
	}
	var got request
	if err := NewDecoder("json").Decode(&got, map[string][]string{
		"items.0.name":  {"first"},
		"items.1.count": {"2"},
	}); err != nil {
		t.Fatal(err)
	}
	want := request{Items: []item{{Name: "first"}, {Count: 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
