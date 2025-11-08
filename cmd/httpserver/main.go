package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/manuelam2003/httpfromtcp/internal/request"
	"github.com/manuelam2003/httpfromtcp/internal/response"
	"github.com/manuelam2003/httpfromtcp/internal/server"
)

const port = 42069
const proxyHost = "https://httpbin.org"

const (
	html400 = "<html><head><title>400 Bad Request</title></head><body><h1>Bad Request</h1><p>Your request honestly kinda sucked.</p></body></html>"
	html500 = "<html><head><title>500 Internal Server Error</title></head><body><h1>Internal Server Error</h1><p>Okay, you know what? This one is on me.</p></body></html>"
	html200 = "<html><head><title>200 OK</title></head><body><h1>Success!</h1><p>Your request was an absolute banger.</p></body></html>"
)

func videoHandler(req *request.Request, w *response.Writer) {
	videoBytes, err := os.ReadFile("assets/vim.mp4")
	if err != nil {
		log.Printf("Error reading video file: %v", err)
		w.StatusCode = response.StatusInternalServerError
		w.Headers.Set("Content-Type", "text/plain")
		w.Write([]byte("Error: Could not read video file."))
		return
	}

	w.StatusCode = response.StatusOK
	w.Headers.Set("Content-Type", "video/mp4")

	if _, err := w.Write(videoBytes); err != nil {
		log.Printf("Error writing video body: %v", err)
	}
}

func proxyHandler(req *request.Request, w *response.Writer) {
	targetPath := strings.TrimPrefix(req.RequestLine.RequestTarget, "/httpbin")
	targetURL := proxyHost + targetPath

	log.Printf("Proxying request to: %s", targetURL)

	resp, err := http.Get(targetURL)
	if err != nil {
		log.Printf("Proxy error: %v", err)
		w.StatusCode = response.StatusInternalServerError
		w.Headers.Set("Content-Type", "text/plain")
		w.Write([]byte("Error proxying request.\n"))
		return
	}
	defer resp.Body.Close()

	w.StatusCode = response.StatusCode(resp.StatusCode)

	w.Headers.Set("Transfer-Encoding", "chunked")
	w.Headers.Set("Content-Type", resp.Header.Get("Content-Type"))

	if err := w.WriteStatusLine(w.StatusCode); err != nil {
		log.Printf("Error writing status line: %v", err)
		return
	}

	if err := w.WriteHeaders(w.Headers); err != nil {
		log.Printf("Error writing headers: %v", err)
		return
	}

	buf := make([]byte, 1024)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := w.WriteChunkedBody(buf[:n]); writeErr != nil {
				log.Printf("Client write error during proxy stream: %v", writeErr)
				return
			}
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("Error reading from proxy target: %v", err)
			break
		}
	}

	w.WriteChunkedBodyDone()
}

func myHandler(req *request.Request, w *response.Writer) {
	target := req.RequestLine.RequestTarget

	if target == "/video" {
		videoHandler(req, w)
		return
	}

	if strings.HasPrefix(target, "/httpbin") {
		proxyHandler(req, w)
		return
	}

	w.Headers.Set("Content-Type", "text/html")

	if req.RequestLine.RequestTarget == "/yourproblem" {
		w.StatusCode = response.StatusBadRequest
		w.Write([]byte(html400))
		return
	}

	if req.RequestLine.RequestTarget == "/myproblem" {
		w.StatusCode = response.StatusInternalServerError
		w.Write([]byte(html500))
		return
	}

	w.StatusCode = response.StatusOK
	w.Write([]byte(html200))
}

func main() {
	server, err := server.Serve(port, myHandler)
	if err != nil {
		log.Fatalf("Error starting server: %v", err)
	}
	defer server.Close()
	log.Println("Server started on port", port)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	log.Println("Server gracefully stopped")
}
