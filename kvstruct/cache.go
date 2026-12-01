// Copyright 2012 The Gorilla Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package kvstruct

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

var invalidPath = errors.New("schema: invalid path")

// newCache returns a new cache.
func newCache(tag string) *cache {
	c := cache{
		m:        make(map[reflect.Type]*structInfo),
		paths:    make(map[pathCacheKey][]pathPart),
		required: make(map[reflect.Type]*requiredInfo),
		regconv:  make(map[reflect.Type]StringConverter),
		tag:      tag,
	}
	return &c
}

// cache caches meta-data about a struct.
type cache struct {
	l        sync.RWMutex
	m        map[reflect.Type]*structInfo
	paths    map[pathCacheKey][]pathPart
	required map[reflect.Type]*requiredInfo
	regconv  map[reflect.Type]StringConverter
	tag      string
}

type pathCacheKey struct {
	typ  reflect.Type
	path string
}

// registerConverter registers a converter function for a custom type.
func (c *cache) registerConverter(value interface{}, converterFunc StringConverter) {
	c.l.Lock()
	c.regconv[reflect.TypeOf(value)] = converterFunc
	c.resetMetadataLocked()
	c.l.Unlock()
}

func (c *cache) resetMetadataLocked() {
	c.m = make(map[reflect.Type]*structInfo)
	c.paths = make(map[pathCacheKey][]pathPart)
	c.required = make(map[reflect.Type]*requiredInfo)
}

func (c *cache) aliasTag() string {
	c.l.RLock()
	tag := c.tag
	c.l.RUnlock()
	return tag
}

// parsePath parses a path in dotted notation verifying that it is a valid
// path to a struct field.
//
// It returns "path parts" which contain indices to fields to be used by
// reflect.Values.FieldByString(). Multiple parts are required for slices of
// structs.
func (c *cache) parsePath(p string, t reflect.Type) ([]pathPart, error) {
	key := pathCacheKey{typ: t, path: p}
	c.l.RLock()
	parts, ok := c.paths[key]
	c.l.RUnlock()
	if ok {
		return parts, nil
	}
	parts, err := c.parsePathUncached(p, t)
	if err != nil {
		return nil, err
	}
	c.l.Lock()
	if existing, ok := c.paths[key]; ok {
		parts = existing
	} else {
		c.paths[key] = parts
	}
	c.l.Unlock()
	return parts, nil
}

func (c *cache) parsePathUncached(p string, t reflect.Type) ([]pathPart, error) {
	var struc *structInfo
	var field *fieldInfo
	var index64 int64
	var err error
	parts := make([]pathPart, 0)
	indexPath := make([]int, 0)
	keys := strings.Split(p, ".")
	for i := 0; i < len(keys); i++ {
		if t.Kind() != reflect.Struct {
			return nil, invalidPath
		}
		if struc = c.get(t); struc == nil {
			return nil, invalidPath
		}
		if field = struc.get(keys[i]); field == nil {
			return nil, invalidPath
		}
		// Valid field. Append its precomputed index path.
		indexPath = append(indexPath, field.index...)
		if field.isSliceOfStructs && (!field.unmarshalerInfo.IsValid || (field.unmarshalerInfo.IsValid && field.unmarshalerInfo.IsSliceElement)) {
			// Parse a special case: slices of structs.
			// i+1 must be the slice index.
			//
			// Now that struct can implements TextUnmarshaler interface,
			// we don't need to force the struct's fields to appear in the path.
			// So checking i+2 is not necessary anymore.
			i++
			if i+1 > len(keys) {
				return nil, invalidPath
			}
			if index64, err = strconv.ParseInt(keys[i], 10, 0); err != nil {
				return nil, invalidPath
			}
			parts = append(parts, pathPart{
				indexPath: indexPath,
				field:     field,
				index:     int(index64),
			})
			indexPath = make([]int, 0)

			// Get the next struct type, dropping ptrs.
			if field.typ.Kind() == reflect.Ptr {
				t = field.typ.Elem()
			} else {
				t = field.typ
			}
			if t.Kind() == reflect.Slice {
				t = t.Elem()
				if t.Kind() == reflect.Ptr {
					t = t.Elem()
				}
			}
		} else if field.typ.Kind() == reflect.Ptr {
			t = field.typ.Elem()
		} else {
			t = field.typ
		}
	}
	// Add the remaining.
	parts = append(parts, pathPart{
		indexPath: indexPath,
		field:     field,
		index:     -1,
	})
	return parts, nil
}

// get returns a cached structInfo, creating it if necessary.
func (c *cache) get(t reflect.Type) *structInfo {
	c.l.RLock()
	info := c.m[t]
	c.l.RUnlock()
	if info == nil {
		info = c.create(t, "", nil)
		c.l.Lock()
		if existing := c.m[t]; existing != nil {
			info = existing
		} else {
			c.m[t] = info
		}
		c.l.Unlock()
	}
	return info
}

// create creates a structInfo with meta-data about a struct.
func (c *cache) create(t reflect.Type, parentAlias string, parentIndex []int) *structInfo {
	info := &structInfo{}
	var anonymousInfos []*structInfo
	for i := 0; i < t.NumField(); i++ {
		index := make([]int, len(parentIndex)+1)
		copy(index, parentIndex)
		index[len(parentIndex)] = i
		if f := c.createField(t.Field(i), parentAlias, index); f != nil {
			info.fields = append(info.fields, f)
			if ft := indirectType(f.typ); ft.Kind() == reflect.Struct && f.isAnonymous {
				anonymousInfos = append(anonymousInfos, c.create(ft, f.canonicalAlias, index))
			}
		}
	}
	for i, a := range anonymousInfos {
		others := []*structInfo{info}
		others = append(others, anonymousInfos[:i]...)
		others = append(others, anonymousInfos[i+1:]...)
		for _, f := range a.fields {
			if !containsAlias(others, f.alias) {
				info.fields = append(info.fields, f)
			}
		}
	}
	return info
}

// createField creates a fieldInfo for the given field.
func (c *cache) createField(field reflect.StructField, parentAlias string, index []int) *fieldInfo {
	alias, options := fieldAlias(field, c.aliasTag())
	if alias == "-" {
		// Ignore this field.
		return nil
	}
	canonicalAlias := alias
	if parentAlias != "" {
		canonicalAlias = parentAlias + "." + alias
	}
	// Check if the type is supported and don't cache it if not.
	// First let's get the basic type.
	isSlice, isStruct := false, false
	ft := field.Type
	m := isTextUnmarshaler(reflect.Zero(ft))
	if ft.Kind() == reflect.Ptr {
		ft = ft.Elem()
	}
	if isSlice = ft.Kind() == reflect.Slice; isSlice {
		ft = ft.Elem()
		if ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
		}
	}
	if ft.Kind() == reflect.Array {
		ft = ft.Elem()
		if ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
		}
	}
	if isStruct = ft.Kind() == reflect.Struct; !isStruct {
		if c.converter(ft) == nil && GetStringConverter(ft) == nil {
			// Type is not supported.
			return nil
		}
	}

	return &fieldInfo{
		typ:              field.Type,
		name:             field.Name,
		index:            index,
		alias:            alias,
		canonicalAlias:   canonicalAlias,
		unmarshalerInfo:  m,
		isSliceOfStructs: isSlice && isStruct,
		isAnonymous:      field.Anonymous,
		isRequired:       options != nil && options.Required,
	}
}

// converter returns the converter for a type.
func (c *cache) converter(t reflect.Type) StringConverter {
	c.l.RLock()
	converter := c.regconv[t]
	c.l.RUnlock()
	return converter
}

// ----------------------------------------------------------------------------

type structInfo struct {
	fields []*fieldInfo
}

// get returns the result.
func (i *structInfo) get(alias string) *fieldInfo {
	for _, field := range i.fields {
		if strings.EqualFold(field.alias, alias) {
			return field
		}
	}
	return nil
}

// containsAlias reports whether the condition holds.
func containsAlias(infos []*structInfo, alias string) bool {
	for _, info := range infos {
		if info.get(alias) != nil {
			return true
		}
	}
	return false
}

type fieldInfo struct {
	typ reflect.Type
	// name is the field name in the struct.
	name string
	// index is the absolute reflect field index path from the cached root type.
	index []int
	alias string
	// canonicalAlias is almost the same as the alias, but is prefixed with
	// an embedded struct field alias in dotted notation if this field is
	// promoted from the struct.
	// For instance, if the alias is "N" and this field is an embedded field
	// in a struct "X", canonicalAlias will be "X.N".
	canonicalAlias string
	// unmarshalerInfo contains information regarding the
	// encoding.TextUnmarshaler implementation of the field type.
	unmarshalerInfo unmarshaler
	// isSliceOfStructs indicates if the field type is a slice of structs.
	isSliceOfStructs bool
	// isAnonymous indicates whether the field is embedded in the struct.
	isAnonymous bool
	isRequired  bool
}

// paths returns the result.
func (f *fieldInfo) paths(prefix string) []string {
	if f.alias == f.canonicalAlias {
		return []string{prefix + f.alias}
	}
	return []string{prefix + f.alias, prefix + f.canonicalAlias}
}

type pathPart struct {
	field     *fieldInfo
	indexPath []int // reflect field index path to the current value.
	index     int   // struct index in slices of structs.
}

// ----------------------------------------------------------------------------

// indirectType returns the result.
func indirectType(typ reflect.Type) reflect.Type {
	if typ.Kind() == reflect.Ptr {
		return typ.Elem()
	}
	return typ
}

// fieldAlias parses a field Key to get a field alias.
func fieldAlias(field reflect.StructField, tagName string) (alias string, options *Options) {
	if tag := field.Tag.Get(tagName); tag != "" {
		alias, options = ParseTag(tag)
	}
	if alias == "" {
		alias = field.Name
	}
	return alias, options
}
