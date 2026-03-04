package proxy

import (
	"log"
	"net/http"
	"time"
)

// LoggingMiddleware logs all HTTP requests and responses
type LoggingMiddleware struct {
	handler http.Handler
}

func NewLoggingMiddleware(h http.Handler) *LoggingMiddleware {
	return &LoggingMiddleware{handler: h}
}

func (m *LoggingMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	
	// Create response wrapper to capture status code
	wrapped := &responseWriter{ResponseWriter: w, statusCode: 200}
	
	// Log request
	log.Printf("[REQUEST] %s %s %s | Headers: %v", 
		r.Method, 
		r.URL.Path, 
		r.RemoteAddr,
		headerKeys(r.Header))
	
	// Process request
	m.handler.ServeHTTP(wrapped, r)
	
	// Log response
	duration := time.Since(start)
	log.Printf("[RESPONSE] %s %s | Status: %d | Duration: %v | Bytes: %d",
		r.Method,
		r.URL.Path,
		wrapped.statusCode,
		duration,
		wrapped.bytesWritten)
}

type responseWriter struct {
	http.ResponseWriter
	statusCode   int
	bytesWritten int
}

func (w *responseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.bytesWritten += n
	return n, err
}

func headerKeys(h http.Header) []string {
	keys := make([]string, 0, len(h))
	for k := range h {
		// Skip sensitive headers
		if k == "X-Api-Key" || k == "Authorization" {
			keys = append(keys, k+"=***")
		} else {
			keys = append(keys, k)
		}
	}
	return keys
}
