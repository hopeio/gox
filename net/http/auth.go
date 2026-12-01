/*
 * Copyright 2024 hopeio. All rights reserved.
 * Licensed under the MIT License that can be found in the LICENSE file.
 * @Created by jyb
 */

package http

import (
	"encoding/base64"
	"net/http"
	"strings"

	stringsx "github.com/hopeio/gox/strings"
)

// SetBasicAuth updates or inserts a value.
func SetBasicAuth(header http.Header, username, password string) {
	header.Set(HeaderAuthorization, "Basic "+BasicAuth(username, password))
}

// BasicAuth returns the result.
func BasicAuth(username, password string) string {
	return base64.StdEncoding.EncodeToString(stringsx.ToBytes(username + ":" + password))
}

// GetToken returns the value.
func GetToken(header http.Header) string {
	if token := header.Get(HeaderAuthorization); token != "" {
		return token
	}
	cookie := header.Get(HeaderCookie)
	if i := simpleCookieValue(cookie, HeaderCookieValueToken); i != "" {
		return i
	}
	parsedCookie, err := http.ParseCookie(cookie)
	if err != nil {
		return ""
	}
	for _, v := range parsedCookie {
		if v.Name == HeaderCookieValueToken {
			return v.Value
		}
	}
	return ""
}

// simpleCookieValue handles the common unquoted cookie shape without building
// a []*http.Cookie. Any unusual character falls back to net/http parsing.
func simpleCookieValue(cookie, name string) string {
	for cookie != "" {
		part := cookie
		if i := strings.IndexByte(cookie, ';'); i >= 0 {
			part, cookie = cookie[:i], cookie[i+1:]
		} else {
			cookie = ""
		}
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, ok := strings.Cut(part, "=")
		if !ok || key != name {
			continue
		}
		if value == "" || value[0] == '"' {
			return ""
		}
		return value
	}
	return ""
}
