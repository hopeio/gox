/*
 * Copyright 2024 hopeio. All rights reserved.
 * Licensed under the MIT License that can be found in the LICENSE file.
 * @Created by jyb
 */

package structtag

import (
	"reflect"
	"strings"

	kvstruct "github.com/hopeio/gox/kvstruct"
)

/*
SettingTag is a tag for setting

	type example struct {
		db  string `key:"config:db;default:postgres;required"`
	}
*/
type SettingTag string

// ParseSettingTagToMap  parse setting tag, default sep ";" default assignSep ":"
func ParseSettingTagToMap(tag, sep, assignSep string) map[string]string {
	if tag == "" || tag == "-" {
		return nil
	}
	if sep == "" {
		sep = ";"
	}
	if assignSep == "" {
		assignSep = ":"
	}

	var settings map[string]string
	for tag != "" {
		part := tag
		if i := strings.Index(tag, sep); i >= 0 {
			part, tag = tag[:i], tag[i+len(sep):]
		} else {
			tag = ""
		}
		for part != "" && part[len(part)-1] == '\\' && tag != "" {
			next := tag
			if i := strings.Index(tag, sep); i >= 0 {
				tag = tag[i+len(sep):]
				next = next[:i]
			} else {
				tag = ""
			}
			part = part[:len(part)-1] + sep + next
		}

		key, val, hasValue := strings.Cut(part, assignSep)
		key = strings.TrimSpace(strings.ToUpper(key))
		if key == "" {
			continue
		}
		if !hasValue {
			val = "true"
		} else if strings.Contains(val, `\"`) {
			val = strings.ReplaceAll(val, `\"`, `"`)
		}
		if settings == nil {
			settings = make(map[string]string, strings.Count(tag, sep)+2)
		}
		settings[key] = val
	}

	return settings
}

// ParseSettingTagToStruct parses the input.
func ParseSettingTagToStruct[T any](tag, sep, assignSep string) (*T, error) {
	if tag == "-" {
		return nil, nil
	}
	settings := new(T)
	err := ParseSettingTagIntoStruct(tag, sep, assignSep, settings)
	if err != nil {
		return nil, err
	}
	return settings, nil
}

const metaTag = "meta"

// ParseSettingTagIntoStruct parses nested tags; meta lists which fields appear in the tag
// ParseTagSettingInto default sep ;
/*
type tag struct {
	ConfigName   string `meta:"config"`
	DefaultValue string `meta:"default"`
}
type example struct {
	db  string `specifyTagName:"config:db;default:postgres`
}
var tag tag
ParseSettingTagIntoStruct("tagName",";",":",&tag)
*/

// ParseSettingTagIntoStruct parses the input.
func ParseSettingTagIntoStruct(tag, sep, assignSep string, settings any) error {
	if tag == "-" {
		return ErrTagIgnore
	}
	tagSettings := ParseSettingTagToMap(tag, sep, assignSep)
	if tagSettings == nil {
		return ErrTagNotExist
	}
	settingsValue := reflect.ValueOf(settings).Elem()
	settingsType := reflect.TypeOf(settings).Elem()
	for i := 0; i < settingsValue.NumField(); i++ {
		structField := settingsType.Field(i)
		var name string
		if metatag, ok := structField.Tag.Lookup(metaTag); ok {
			name = metatag
		} else {
			name = structField.Name
		}
		if flagtag, ok := tagSettings[strings.ToUpper(name)]; ok {
			err := kvstruct.ParseStringSetReflectValue(settingsValue.Field(i), flagtag, &structField)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
