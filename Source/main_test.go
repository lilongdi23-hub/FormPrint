// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestReviewAndImagePayloads(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for _, image := range []bool{false, true} {
		http.DefaultTransport = transport(func(q *http.Request) (*http.Response, error) {
			if q.URL.String() != "https://api.deepseek.com/chat/completions" || q.Header.Get("Authorization") != "Bearer demo" {
				t.Fatal("wrong API target")
			}
			var data Obj
			if err := json.NewDecoder(q.Body).Decode(&data); err != nil {
				t.Fatal(err)
			}
			user := arr(data["messages"])[1].(Obj)["content"]
			if image {
				items := arr(user)
				if len(items) != 2 || !strings.HasPrefix(items[1].(Obj)["image_url"].(Obj)["url"].(string), "data:image/png;base64,") {
					t.Fatal("bad image")
				}
			} else if user != "text" {
				t.Fatal("review must be plain text")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"ok"}}]}`)), Header: http.Header{}}, nil
		})
		r := Req{Model: "deepseek-flash", Key: "demo", Prompt: "text"}
		if image {
			r.Image = []byte("\x89PNG\r\n\x1a\n")
		}
		if ai(r) != "ok" {
			t.Fatal("no content")
		}
	}
}
func TestInvalidSpeed(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("zero speed accepted")
		}
	}()
	validate(Obj{"outer_wall_speed": []any{"50"}}, Obj{"outer_wall_speed": []any{"0"}})
}
