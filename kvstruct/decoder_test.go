package kvstruct

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

type decoderTestRequest struct {
	ID          uint64   `json:"id"`
	UserID      uint64   `json:"userId"`
	Name        string   `json:"name"`
	Active      bool     `json:"active"`
	IDs         []uint64 `json:"ids"`
	PageNo      uint32   `json:"pageNo"`
	PageSize    uint32   `json:"pageSize"`
	Keyword     string   `json:"keyword"`
	Status      int32    `json:"status"`
	Sort        string   `json:"sort"`
	Locale      string   `json:"locale"`
	TraceID     string   `json:"traceId"`
	DeviceID    string   `json:"deviceId"`
	Extra       string   `json:"extra"`
	RoomID      uint64   `json:"roomId"`
	WithDeleted bool     `json:"withDeleted"`
	BeginTime   int64    `json:"beginTime"`
	EndTime     int64    `json:"endTime"`
	OmitEmpty   string   `json:"-"`
}

func TestDecodeScalarsAndSlice(t *testing.T) {
	d := NewDecoder("json")
	var got decoderTestRequest
	err := d.Decode(&got, map[string][]string{
		"id":       {"42"},
		"userId":   {"1001"},
		"name":     {"alice"},
		"active":   {"true"},
		"ids":      {"1", "2", "3"},
		"pageNo":   {"2"},
		"pageSize": {"20"},
		"keyword":  {"hello"},
		"status":   {"1"},
		"sort":     {"desc"},
		"locale":   {"zh-CN"},
		"traceId":  {"trace-1"},
		"deviceId": {"device-1"},
		"extra":    {"x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := decoderTestRequest{
		ID: 42, UserID: 1001, Name: "alice", Active: true,
		IDs: []uint64{1, 2, 3}, PageNo: 2, PageSize: 20, Keyword: "hello",
		Status: 1, Sort: "desc", Locale: "zh-CN", TraceID: "trace-1",
		DeviceID: "device-1", Extra: "x",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Decode() = %#v, want %#v", got, want)
	}
}

func TestDecodeInvalidScalalarKeepsZeroValueBehavior(t *testing.T) {
	type request struct {
		Int    int    `json:"int"`
		Uint   uint64 `json:"uint"`
		Bool   bool   `json:"bool"`
		String string `json:"string"`
	}
	got := request{Int: 9, Uint: 9, Bool: true, String: "old"}
	if err := NewDecoder("json").Decode(&got, map[string][]string{
		"int": {"bad"}, "uint": {"bad"}, "bool": {"bad"}, "string": {"new"},
	}); err != nil {
		t.Fatal(err)
	}
	if got != (request{String: "new"}) {
		t.Fatalf("invalid scalars should become zero values, got %#v", got)
	}
}

func TestDecodeTextUnmarshaler(t *testing.T) {
	type request struct {
		Token textField `json:"token"`
	}
	var got request
	if err := NewDecoder("json").Decode(&got, map[string][]string{"token": {"abc"}}); err != nil {
		t.Fatal(err)
	}
	if got.Token != "txt:abc" {
		t.Fatalf("Token = %q, want %q", got.Token, "txt:abc")
	}
}

func TestDecodeCustomConverter(t *testing.T) {
	type customInt int
	type request struct {
		Value customInt `json:"value"`
	}
	d := NewDecoder("json")
	d.RegisterConverter(customInt(0), func(string) any { return customInt(42) })
	var got request
	if err := d.Decode(&got, map[string][]string{"value": {"ignored"}}); err != nil {
		t.Fatal(err)
	}
	if got.Value != 42 {
		t.Fatalf("Value = %d, want 42", got.Value)
	}
}

func TestDecodeRequired(t *testing.T) {
	type request struct {
		Token string `json:"token,required"`
	}
	d := NewDecoder("json")
	var got request
	err := d.Decode(&got, map[string][]string{})
	var empty EmptyFieldError
	if !errors.As(err, &empty) || empty.Key != "token" {
		t.Fatalf("Decode() error = %v, want EmptyFieldError for token", err)
	}
	if err := d.Decode(&got, map[string][]string{"token": {"ok"}}); err != nil {
		t.Fatal(err)
	}
}

func TestSetAliasTagInvalidatesMetadataCaches(t *testing.T) {
	type request struct {
		Value string `json:"jsonValue" schema:"schemaValue"`
	}
	d := NewDecoder("json")
	d.IgnoreUnknownKeys(true)
	var first request
	if err := d.Decode(&first, map[string][]string{"jsonValue": {"one"}}); err != nil {
		t.Fatal(err)
	}
	if first.Value != "one" {
		t.Fatalf("first.Value = %q, want one", first.Value)
	}
	d.SetAliasTag("schema")
	var second request
	if err := d.Decode(&second, map[string][]string{"schemaValue": {"two"}}); err != nil {
		t.Fatal(err)
	}
	if second.Value != "two" {
		t.Fatalf("second.Value = %q, want two", second.Value)
	}
}

func TestDecodeConcurrent(t *testing.T) {
	d := NewDecoder("json")
	src := map[string][]string{
		"id": {"42"}, "userId": {"1001"}, "name": {"alice"}, "ids": {"1", "2", "3"},
	}
	const goroutines = 16
	const iterations = 100
	errs := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				var got decoderTestRequest
				if err := d.Decode(&got, src); err != nil {
					errs <- err
					return
				}
				if got.ID != 42 || got.UserID != 1001 || got.Name != "alice" || !reflect.DeepEqual(got.IDs, []uint64{1, 2, 3}) {
					errs <- fmt.Errorf("unexpected decoded value: %#v", got)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func BenchmarkDecode(b *testing.B) {
	d := NewDecoder("json")
	src := map[string][]string{
		"id": {"42"}, "userId": {"1001"}, "roomId": {"2002"}, "pageNo": {"2"},
		"pageSize": {"20"}, "keyword": {"hello"}, "status": {"1"}, "sort": {"desc"},
		"withDeleted": {"true"}, "ids": {"1", "2", "3"}, "beginTime": {"1700000000"},
		"endTime": {"1700001000"}, "deviceId": {"device-1"}, "locale": {"zh-CN"},
		"traceId": {"trace-1"}, "extra": {"x"},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var got decoderTestRequest
		if err := d.Decode(&got, src); err != nil {
			b.Fatal(err)
		}
	}
}
