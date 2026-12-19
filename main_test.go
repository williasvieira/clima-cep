package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestConvert(t *testing.T) {
	for _, x := range []struct {
		c    float64
		want Temperature
	}{{28.5, Temperature{28.5, 83.3, 301.5}}, {0, Temperature{0, 32, 273}}, {-40, Temperature{-40, -40, 233}}} {
		if got := convert(x.c); got != x.want {
			t.Errorf("got %+v want %+v", got, x.want)
		}
	}
}
func TestHTTP(t *testing.T) {
	var calls atomic.Int32
	cep := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/01001000/json/":
			w.Write([]byte(`{"localidade":"São Paulo","uf":"SP"}`))
		case "/99999999/json/":
			w.Write([]byte(`{"erro":true}`))
		default:
			w.WriteHeader(500)
		}
	}))
	defer cep.Close()
	weather := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "São Paulo, SP, Brazil" || r.URL.Query().Get("key") != "test" {
			t.Error("incorrect query")
		}
		w.Write([]byte(`{"current":{"temp_c":28.5}}`))
	}))
	defer weather.Close()
	s := Service{http.DefaultClient, cep.URL, weather.URL, "test"}
	for _, x := range []struct {
		path string
		code int
		body string
	}{{"/123", 422, "invalid zipcode"}, {"/1234567a", 422, "invalid zipcode"}, {"/01001-000", 422, "invalid zipcode"}, {"/99999999", 404, "can not find zipcode"}, {"/11111111", 502, "upstream service unavailable"}, {"/01001000", 200, ""}, {"/weather/01001000", 200, ""}, {"/healthz", 200, "ok"}} {
		t.Run(x.path, func(t *testing.T) {
			r := httptest.NewRecorder()
			s.ServeHTTP(r, httptest.NewRequest("GET", x.path, nil))
			if r.Code != x.code {
				t.Fatalf("status %d", r.Code)
			}
			if x.body != "" && r.Body.String() != x.body {
				t.Fatalf("body %q", r.Body.String())
			}
			if x.code == 200 && x.body == "" {
				var got Temperature
				if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil || got != convert(28.5) {
					t.Fatalf("%+v %v", got, err)
				}
			}
		})
	}
	if calls.Load() != 4 {
		t.Fatalf("upstream calls %d", calls.Load())
	}
	r := httptest.NewRecorder()
	s.ServeHTTP(r, httptest.NewRequest("POST", "/01001000", strings.NewReader("")))
	if r.Code != 405 {
		t.Fatal(r.Code)
	}
}
func TestWeatherFailure(t *testing.T) {
	cep := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"localidade":"Recife","uf":"PE"}`)) }))
	defer cep.Close()
	for _, body := range []string{`{}`, `bad json`} {
		weather := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		s := Service{http.DefaultClient, cep.URL, weather.URL, "test"}
		r := httptest.NewRecorder()
		s.ServeHTTP(r, httptest.NewRequest("GET", "/50000000", nil))
		weather.Close()
		if r.Code != 502 {
			t.Fatal(r.Code)
		}
	}
}
