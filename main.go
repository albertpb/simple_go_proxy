package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elazarl/goproxy"
	"github.com/joho/godotenv"
)

type CapturedItem struct {
	Method  string              `json:"method"`
	URL     string              `json:"url"`
	Headers map[string][]string `json:"headers"`
	Body    string
}

var (
	mu sync.Mutex

	targetDomain string
	proxyPort    string
)

func main() {
	_ = godotenv.Load()

	targetDomain = os.Getenv("TARGET_DOMAIN")
	if targetDomain == "" {
		log.Fatal("Missing TARGET_DOMAIN in .env")
	}

	proxyPort = os.Getenv("PROXY_PORT")
	if proxyPort == "" {
		proxyPort = "8080"
	}

	os.MkdirAll("requests", 0755)

	proxy := goproxy.NewProxyHttpServer()
	proxy.Verbose = true

	proxy.OnRequest().HandleConnect(goproxy.AlwaysMitm)

	proxy.OnRequest().DoFunc(func(req *http.Request, ctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
		if req.URL.Host == targetDomain {
			saveRequestToFile(req)
		}
		return req, nil
	})

	log.Printf("Proxy running on %s for target: %s\n", proxyPort, targetDomain)
	log.Fatal(http.ListenAndServe(":"+proxyPort, proxy))
}

func saveRequestToFile(req *http.Request) {
	var bodyBytes []byte
	if req.Body != nil {
		bodyBytes, _ = io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
	}

	item := CapturedItem{
		Method:  req.Method,
		URL:     req.URL.String(),
		Headers: req.Header.Clone(),
		Body:    string(bodyBytes),
	}

	mu.Lock()
	defer mu.Unlock()

	saveAsJsonFile(item)
}

func saveAsJsonFile(item CapturedItem) {
	timestamp := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	safeURL := sanitizeFilename(item.URL)

	filename := fmt.Sprintf(
		"requests/%s_%s_%s.json",
		timestamp,
		item.Method,
		safeURL,
	)

	f, err := os.Create(filename)
	if err != nil {
		log.Println("Failed to create file:", err)
		return
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "   ")
	enc.Encode(item)

	log.Println("Saved:", filename)
}

func sanitizeFilename(s string) string {
	replacer := map[string]string{
		"/": "_",
		"?": "_",
		"&": "_",
		"=": "_",
		":": "_",
		"#": "_",
	}

	for old, new := range replacer {
		s = filepath.Clean(s)
		s = string(bytes.ReplaceAll([]byte(s), []byte(old), []byte(new)))
	}
	return s
}
