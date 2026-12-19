package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var validCEP = regexp.MustCompile(`^[0-9]{8}$`)
var notFound = errors.New("can not find zipcode")

type Location struct {
	City    string `json:"localidade"`
	State   string `json:"uf"`
	Missing bool   `json:"erro"`
}
type Temperature struct {
	C float64 `json:"temp_C"`
	F float64 `json:"temp_F"`
	K float64 `json:"temp_K"`
}

func convert(c float64) Temperature {
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	return Temperature{round(c), round(c*1.8 + 32), round(c + 273)}
}

type Service struct {
	Client                    *http.Client
	CEPBase, WeatherBase, Key string
}

func (s Service) get(ctx context.Context, endpoint string, target any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, errors.New("invalid upstream request")
	}
	res, err := s.Client.Do(req)
	if err != nil {
		return 0, errors.New("upstream connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return res.StatusCode, errors.New("upstream HTTP error")
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(target)
	return res.StatusCode, err
}
func (s Service) location(ctx context.Context, cep string) (Location, error) {
	var loc Location
	status, err := s.get(ctx, strings.TrimRight(s.CEPBase, "/")+"/"+cep+"/json/", &loc)
	if status == 404 {
		return loc, notFound
	}
	if err != nil {
		return loc, err
	}
	if loc.Missing {
		return loc, notFound
	}
	if loc.City == "" || loc.State == "" {
		return loc, errors.New("incomplete location")
	}
	return loc, nil
}
func (s Service) weather(ctx context.Context, loc Location) (float64, error) {
	u, err := url.Parse(s.WeatherBase)
	if err != nil {
		return 0, err
	}
	q := u.Query()
	q.Set("key", s.Key)
	q.Set("q", loc.City+", "+loc.State+", Brazil")
	q.Set("aqi", "no")
	u.RawQuery = q.Encode()
	var data struct {
		Current struct {
			Temp *float64 `json:"temp_c"`
		} `json:"current"`
	}
	_, err = s.get(ctx, u.String(), &data)
	if err != nil {
		return 0, err
	}
	if data.Current.Temp == nil {
		return 0, errors.New("missing temperature")
	}
	return *data.Current.Temp, nil
}
func (s Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", 405)
		return
	}
	if r.URL.Path == "/healthz" {
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "ok")
		return
	}
	cep := strings.TrimPrefix(r.URL.Path, "/")
	if strings.HasPrefix(cep, "weather/") {
		cep = strings.TrimPrefix(cep, "weather/")
	}
	fail := func(code int, msg string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, msg)
	}
	if !validCEP.MatchString(cep) {
		fail(422, "invalid zipcode")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	upstreamError := func() {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			fail(504, "upstream timeout")
		} else {
			fail(502, "upstream service unavailable")
		}
	}
	loc, err := s.location(ctx, cep)
	if errors.Is(err, notFound) {
		fail(404, "can not find zipcode")
		return
	}
	if err != nil {
		upstreamError()
		return
	}
	c, err := s.weather(ctx, loc)
	if err != nil {
		upstreamError()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(convert(c))
}
func main() {
	key := os.Getenv("WEATHER_API_KEY")
	if key == "" {
		log.Fatal("WEATHER_API_KEY is required")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	s := Service{&http.Client{Timeout: 5 * time.Second}, "https://viacep.com.br/ws", "https://api.weatherapi.com/v1/current.json", key}
	server := &http.Server{Addr: ":" + port, Handler: s, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print(fmt.Sprintf("Listening on :%s", port))
	log.Fatal(server.ListenAndServe())
}
